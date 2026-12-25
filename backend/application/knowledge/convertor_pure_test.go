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

package knowledge

import (
	"testing"

	dataset "github.com/newcoze/newcoze/backend/api/model/data/knowledge"
	model "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/stretchr/testify/require"
)

func TestConvertorMappingsClean(t *testing.T) {
	require.Equal(t, dataset.DocumentStatus_Enable, convertDocumentStatus2Model(entity.DocumentStatusEnable))
	require.Equal(t, dataset.DocumentStatus_Resegment, convertDocumentStatus2Model(entity.DocumentStatusChunking))
	require.Equal(t, dataset.DocumentStatus_Failed, convertDocumentStatus2Model(entity.DocumentStatusFailed))
	require.Equal(t, dataset.DocumentStatus_Processing, convertDocumentStatus2Model(entity.DocumentStatusUploading))

	ps := convertParsingStrategy2Entity(&dataset.ParsingStrategy{
		ParsingType: dataset.ParsingTypePtr(dataset.ParsingType_FastParsing),
	})
	require.NotNil(t, ps)
	require.True(t, ps.ExtractTable)
	require.False(t, ps.ExtractImage)
	ps2 := convertParsingStrategy2Entity(&dataset.ParsingStrategy{
		TableExtraction: ptr.Of(false),
		ParsingType:     dataset.ParsingTypePtr(dataset.ParsingType_AccurateParsing),
	})
	require.False(t, ps2.ExtractTable)

	cs := convertChunkingStrategy2Entity(&dataset.ChunkStrategy{ChunkType: dataset.ChunkType_DefaultChunk})
	require.EqualValues(t, 800, cs.ChunkSize)
	require.Equal(t, "\n", cs.Separator)

	ct := "正文"
	sl := convertSlice2Model(&entity.Slice{
		Sequence: 3, CharCount: 5, ContextContent: "ctx", ContentHash: "hash", EmbeddingReady: true,
		RawContent: []*model.SliceContent{{Type: model.SliceContentTypeText, Text: &ct}},
	})
	require.Equal(t, "ctx", sl.ContextContent)
	require.Equal(t, "hash", sl.ContentHash)
	require.True(t, sl.EmbeddingReady)
	require.Equal(t, "正文", sl.Content)
}
