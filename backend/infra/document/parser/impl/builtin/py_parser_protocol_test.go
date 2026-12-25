/*
 * Copyright 2026 newcoze Authors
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
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	contract "github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type memImageStorage struct {
	storage.Storage
	putErr error
	keys   []string
}

func (m *memImageStorage) PutObject(_ context.Context, objectKey string, _ []byte, _ ...storage.PutOptFn) error {
	if m.putErr != nil {
		return m.putErr
	}
	m.keys = append(m.keys, objectKey)
	return nil
}

func TestParseImageItemErrorsAndDegrade(t *testing.T) {
	ctx := context.Background()
	// 1x1 PNG
	pngBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	require.NoError(t, err)
	b64 := base64.StdEncoding.EncodeToString(pngBytes)

	// base64 非法 -> 105000030
	_, err = parseImageItem(ctx, &contract.Config{}, &memImageStorage{}, nil, nil, "%%%not-base64", nil)
	var se errorx.StatusError
	require.ErrorAs(t, err, &se)
	require.EqualValues(t, errno.ErrKnowledgeParserParseFailCode, se.Code())

	// PutObject 失败 -> 105000021（可重试外部存储错误）
	_, err = parseImageItem(ctx, &contract.Config{}, &memImageStorage{putErr: errors.New("oss down")}, nil, nil, b64, nil)
	require.ErrorAs(t, err, &se)
	require.EqualValues(t, errno.ErrKnowledgePutObjectFailCode, se.Code())

	// 开启 OCR 但客户端 nil -> 105000030，且不应写入对象存储
	st := &memImageStorage{}
	_, err = parseImageItem(ctx, &contract.Config{ParsingStrategy: &contract.ParsingStrategy{ImageOCR: true}}, st, nil, nil, b64, nil)
	require.ErrorAs(t, err, &se)
	require.EqualValues(t, errno.ErrKnowledgeParserParseFailCode, se.Code())
	require.Len(t, st.keys, 0)

	// 正常：无 VLM 模型时只存图 + 标签，Content 含 data-tos-key 且无预签名 query
	imgDoc, err := parseImageItem(ctx, &contract.Config{}, st, nil, nil, b64, map[string]any{"knowledge_id": int64(99)})
	require.NoError(t, err)
	require.Len(t, st.keys, 1)
	require.True(t, strings.HasPrefix(st.keys[0], "BIZ_KNOWLEDGE/"))
	require.Contains(t, imgDoc.Content, `data-tos-key="`)
	require.NotContains(t, imgDoc.Content, "X-Amz-")
	require.Equal(t, "image", imgDoc.MetaData["block_type"])
	require.Equal(t, "[image]", imgDoc.MetaData["context_text"])
}
