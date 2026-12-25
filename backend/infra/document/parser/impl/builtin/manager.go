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
	"github.com/newcoze/newcoze/backend/bizpkg/fileutil"
	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	"github.com/newcoze/newcoze/backend/infra/document/ocr"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func NewManager(storage storage.Storage, ocr ocr.OCR, imageAnnotationModel modelbuilder.BaseChatModel) parser.Manager {
	return &manager{
		storage: storage,
		ocr:     ocr,
		model:   imageAnnotationModel,
	}
}

type manager struct {
	ocr     ocr.OCR
	storage storage.Storage
	model   modelbuilder.BaseChatModel
}

// normalizeBuiltinConfig 返回配置浅拷贝，补齐默认分段与解析策略，避免 DefaultChunk 的 ChunkSize=0 导致 ChunkCustom 报错。
// Overlap 单位是百分比（见 chunk_custom.go getOverlap），合法范围 0..99。支持 ChunkTypeDefault(0) 与 ChunkTypeCustom(1)。
func normalizeBuiltinConfig(config *parser.Config) (*parser.Config, error) {
	cp := *config
	ps := parser.ParsingStrategy{ExtractTable: true, ExtractImage: false, ImageOCR: false, HeaderLine: 0, DataStartLine: 1}
	if config.ParsingStrategy != nil {
		ps = *config.ParsingStrategy
	}
	if ps.HeaderLine < 0 || ps.DataStartLine < 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "header_line and data_start_line must be >= 0"))
	}
	if ps.HeaderLine == 0 && ps.DataStartLine == 0 {
		ps.DataStartLine = 1
	}
	if ps.HeaderLine >= ps.DataStartLine {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "header_line must be less than data_start_line"))
	}
	cp.ParsingStrategy = &ps

	cs := parser.ChunkingStrategy{ChunkType: parser.ChunkTypeDefault, ChunkSize: 800, Separator: "\n", Overlap: 0}
	if config.ChunkingStrategy != nil {
		cs = *config.ChunkingStrategy
		if cs.ChunkSize <= 0 {
			cs.ChunkSize = 800
		}
		if cs.Separator == "" {
			cs.Separator = "\n"
		}
	}
	if cs.ChunkType != parser.ChunkTypeDefault && cs.ChunkType != parser.ChunkTypeCustom {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "unsupported chunk_type; only default(0) or custom(1) is supported"))
	}
	if cs.Overlap < 0 || cs.Overlap >= 100 || cs.Overlap >= cs.ChunkSize {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "overlap must be percentage in 0..99"))
	}
	cp.ChunkingStrategy = &cs
	return &cp, nil
}

func (m *manager) GetParser(config *parser.Config) (parser.Parser, error) {
	cfg, err := normalizeBuiltinConfig(config)
	if err != nil {
		return nil, err
	}
	// 注意：ParseText / ParseMarkdown / ParseByPython 闭包捕获传入的 config 指针，
	// 因此这里把归一化后的值写回调用方传入的 config，保证后续 Parse 使用同一份归一化配置。
	*config = *cfg
	var pFn ParseFn

	switch config.FileExtension {
	case parser.FileExtensionPDF:
		pFn = ParseByPython(config, m.storage, m.ocr, m.model, fileutil.GetPython3Path(), fileutil.GetPythonFilePath("parse_pdf.py"))
	case parser.FileExtensionTXT:
		pFn = ParseText(config)
	case parser.FileExtensionMarkdown:
		pFn = ParseMarkdown(config, m.storage, m.ocr)
	case parser.FileExtensionDocx:
		pFn = ParseByPython(config, m.storage, m.ocr, m.model, fileutil.GetPython3Path(), fileutil.GetPythonFilePath("parse_docx.py"))
	case parser.FileExtensionCSV:
		pFn = ParseCSV(config)
	case parser.FileExtensionXLSX:
		pFn = ParseXLSX(config)
	default:
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "unsupported file extension: "+string(config.FileExtension)))
	}

	return &Parser{ParseFn: pFn}, nil
}

func (m *manager) IsAutoAnnotationSupported() bool {
	return m.model != nil
}
