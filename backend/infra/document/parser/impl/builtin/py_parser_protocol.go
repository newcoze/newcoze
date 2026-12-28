/*
 * Copyright 2025 coze-dev Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package builtin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/document/parser"
	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/infra/document/ocr"
	contract "github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	contentTypeText  = "text"
	contentTypeImage = "image"
	contentTypeTable = "table"
)

type pyParseRequest struct {
	ExtractImages bool  `json:"extract_images"`
	ExtractTables bool  `json:"extract_tables"`
	FilterPages   []int `json:"filter_pages"`
}

type pyParseResult struct {
	Error   string            `json:"error"`
	Content []*pyParseContent `json:"content"`
}

type pyParseContent struct {
	Type    string     `json:"type"`
	Content string     `json:"content"`
	Table   [][]string `json:"table"`
	Page    int        `json:"page"`
}

// ParseByPython 解析 PDF/DOCX：文本块走 ChunkCustom，图片走 parseImageItem 原子块，表格走 buildTableBlocks Markdown 表块。
// 内嵌表表头/数据起始行固定为 0/1（不读 CSV/XLSX 的 HeaderLine/DataStartLine）。
func ParseByPython(config *contract.Config, st storage.Storage, ocrCli ocr.OCR, model modelbuilder.BaseChatModel, pyPath, scriptPath string) ParseFn {
	return func(ctx context.Context, reader io.Reader, opts ...parser.Option) (docs []*schema.Document, err error) {
		cfg, err := normalizeBuiltinConfig(config)
		if err != nil {
			return nil, err
		}
		pr, pw, err := os.Pipe()
		if err != nil {
			return nil, fmt.Errorf("[ParseByPython] create rpipe failed, %w", err)
		}
		r, w, err := os.Pipe()
		if err != nil {
			return nil, fmt.Errorf("[ParseByPython] create pipe failed: %w", err)
		}
		options := parser.GetCommonOptions(&parser.Options{ExtraMeta: map[string]any{}}, opts...)

		reqb, err := json.Marshal(pyParseRequest{
			ExtractImages: cfg.ParsingStrategy.ExtractImage,
			ExtractTables: cfg.ParsingStrategy.ExtractTable,
			FilterPages:   cfg.ParsingStrategy.FilterPages,
		})
		if err != nil {
			return nil, fmt.Errorf("[ParseByPython] create parse request failed, %w", err)
		}
		if _, err = pw.Write(reqb); err != nil {
			return nil, fmt.Errorf("[ParseByPython] write parse request bytes failed, %w", err)
		}
		if err = pw.Close(); err != nil {
			return nil, fmt.Errorf("[ParseByPython] close write request pipe failed, %w", err)
		}

		parseCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		cmd := exec.CommandContext(parseCtx, pyPath, scriptPath)
		cmd.Env = coderunner.SafeSubprocessEnv()
		cmd.Stdin = reader
		cmd.Stdout = os.Stdout
		cmd.ExtraFiles = []*os.File{w, pr}
		if err = cmd.Start(); err != nil {
			return nil, fmt.Errorf("[ParseByPython] failed to start Python script: %w", err)
		}
		if err = w.Close(); err != nil {
			return nil, fmt.Errorf("[ParseByPython] failed to close write pipe: %w", err)
		}

		result := &pyParseResult{}
		decErr := json.NewDecoder(r).Decode(result)
		_ = r.Close()
		waitErr := cmd.Wait()
		if decErr != nil {
			return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", fmt.Sprintf("decode python result failed: %v", decErr)))
		}
		if waitErr != nil {
			return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", fmt.Sprintf("python process failed: %v", waitErr)))
		}
		if result.Error != "" {
			return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "python parse error: "+result.Error))
		}

		docs = make([]*schema.Document, 0)
		imgCount := 0
		for _, item := range result.Content {
			if item == nil {
				continue
			}
			switch item.Type {
			case contentTypeText:
				partDocs, err := ChunkCustom(ctx, item.Content, cfg, opts...)
				if err != nil {
					return nil, fmt.Errorf("[ParseByPython] chunk text failed, %w", err)
				}
				docs = append(docs, partDocs...)
			case contentTypeImage:
				if !cfg.ParsingStrategy.ExtractImage {
					continue
				}
				imgCount++
				if imgCount > MaxImagesPerDocument {
					return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "document images exceed 2000 limit"))
				}
				imgDoc, err := parseImageItem(ctx, cfg, st, ocrCli, model, item.Content, options.ExtraMeta)
				if err != nil {
					return nil, err
				}
				if imgDoc != nil {
					docs = append(docs, imgDoc)
				}
			case contentTypeTable:
				if !cfg.ParsingStrategy.ExtractTable {
					continue
				}
				rows := item.Table
				if len(rows) > MaxTableRowsPerDoc {
					return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "table rows exceed 50000 limit"))
				}
				// 内嵌表固定第 1 行为表头、第 2 行起为数据，不复用 CSV/XLSX 的 HeaderLine/DataStartLine。
				const hLine, dStart = 0, 1
				if len(rows) < 2 {
					continue
				}
				maxBlock := int(cfg.ChunkingStrategy.ChunkSize)
				for _, blk := range buildTableBlocks(rows[hLine], rows[dStart:], maxBlock, "") {
					meta := map[string]any{
						"block_type":      "table",
						"is_atomic_block": true,
						"context_text":    blk.Content,
						"plain_text":      blk.PlainText,
					}
					if item.Page > 0 {
						meta["page_start"] = item.Page
					}
					for k, v := range options.ExtraMeta {
						meta[k] = v
					}
					docs = append(docs, &schema.Document{Content: blk.Content, MetaData: meta})
				}
			default:
				return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", fmt.Sprintf("invalid python content type: %s", item.Type)))
			}
		}
		return docs, nil
	}
}

// parseImageItem 把 PDF/DOCX 中一张 base64 图片转成原子切片 Document（<img data-tos-key> + caption/OCR 文本）。
// 存储态 Content 绝不包含预签名 URL，保证 content_hash / manifest_hash 稳定。
// VLM caption 仅在 model != nil 时执行，远端失败降级 warn 继续；OCR 仅在 ImageOCR=true 时执行，ocrCli==nil 报 105000030，远端失败降级 warn 继续。
func parseImageItem(ctx context.Context, config *contract.Config, st storage.Storage, ocrCli ocr.OCR, model modelbuilder.BaseChatModel, b64Content string, extraMeta map[string]any) (*schema.Document, error) {
	rawImg, err := base64.StdEncoding.DecodeString(b64Content)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", fmt.Sprintf("decode image failed: %v", err)))
	}
	mime := http.DetectContentType(rawImg)
	imgExt := "png"
	switch mime {
	case "image/jpeg":
		imgExt = "jpg"
	case "image/webp":
		imgExt = "webp"
	default:
		mime = "image/png"
		imgExt = "png"
	}
	imageOCR := false
	if config.ParsingStrategy != nil {
		imageOCR = config.ParsingStrategy.ImageOCR
	}
	// 确定性配置错误在写对象存储之前拦截，避免留下孤儿图片对象。
	if imageOCR && ocrCli == nil {
		return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "image_ocr enabled but ocr client is nil"))
	}
	imgTag, err := PutImageObject(ctx, st, imgExt, GetCreatorIDFromExtraMeta(extraMeta), rawImg)
	if err != nil {
		return nil, errorx.New(errno.ErrKnowledgePutObjectFailCode, errorx.KV("msg", err.Error()))
	}
	caption := ""
	if model != nil {
		capText, cerr := generateImageCaption(ctx, model, rawImg)
		if cerr != nil {
			logs.CtxWarnf(ctx, "[parseImageItem] image caption failed, degrade to text without caption: %v", cerr)
		} else {
			caption = capText
		}
	}
	ocrText := ""
	if imageOCR {
		texts, oerr := ocrCli.FromBase64(ctx, b64Content)
		if oerr != nil {
			logs.CtxWarnf(ctx, "[parseImageItem] image ocr failed, degrade to caption-only image slice: %v", oerr)
		} else {
			ocrText = strings.Join(texts, "\n")
		}
	}
	textPart := strings.TrimSpace(caption + "\n" + ocrText)
	contentStr := imgTag
	ctxStr := textPart
	if textPart != "" {
		contentStr = imgTag + "\n" + textPart
	} else {
		ctxStr = "[image]"
	}
	meta := map[string]any{}
	for k, v := range extraMeta {
		meta[k] = v
	}
	meta["block_type"] = "image"
	meta["is_atomic_block"] = true
	meta["context_text"] = ctxStr
	return &schema.Document{Content: contentStr, MetaData: meta}, nil
}

// generateImageCaption 调 VLM 对原始图片字节生成一句中文简短描述（MIME 通过 http.DetectContentType 探测，签名保持 3 参不变）。
func generateImageCaption(ctx context.Context, model modelbuilder.BaseChatModel, rawImg []byte) (string, error) {
	mime := http.DetectContentType(rawImg)
	b64 := base64.StdEncoding.EncodeToString(rawImg)
	dataURI := "data:" + mime + ";base64," + b64
	input := &schema.Message{
		Role: schema.User,
		MultiContent: []schema.ChatMessagePart{
			{Type: schema.ChatMessagePartTypeText, Text: "简短描述下这张图片"},
			{Type: schema.ChatMessagePartTypeImageURL, ImageURL: &schema.ChatMessageImageURL{URL: dataURI, MIMEType: mime}},
		},
	}
	output, err := model.Generate(ctx, []*schema.Message{input})
	if err != nil {
		return "", err
	}
	if output == nil {
		return "", fmt.Errorf("empty caption response")
	}
	return strings.TrimSpace(output.Content), nil
}
