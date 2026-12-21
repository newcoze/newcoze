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

package qa

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	schema2 "github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/internal/testutil"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
)

type stubQAState struct {
	Intermediate map[vo.NodeKey]map[string]any
	Resume       map[vo.NodeKey]string
}

type memQACPStore struct {
	data map[string][]byte
}

func (m *memQACPStore) Get(_ context.Context, id string) ([]byte, bool, error) {
	v, ok := m.data[id]
	return v, ok, nil
}

func (m *memQACPStore) Set(_ context.Context, id string, b []byte) error {
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	m.data[id] = b
	return nil
}

func init() {
	schema.RegisterName[*stubQAState]("_test_stub_qa_state")
	schema.RegisterName[*entity.InterruptEvent]("_test_qa_interrupt_event")
}

func (s *stubQAState) GetIntermediateResult(k vo.NodeKey) map[string]any { return s.Intermediate[k] }
func (s *stubQAState) SetIntermediateResult(k vo.NodeKey, r map[string]any) {
	if s.Intermediate == nil {
		s.Intermediate = map[vo.NodeKey]map[string]any{}
	}
	s.Intermediate[k] = r
}
func (s *stubQAState) GetAndClearResumeData(k vo.NodeKey) (string, bool) {
	v, ok := s.Resume[k]
	if ok {
		delete(s.Resume, k)
	}
	return v, ok
}

func TestQA_HelpersAdaptBranchAndPorts(t *testing.T) {
	ctx := context.Background()

	assert.Equal(t, "A", intToAlphabet(0))
	assert.Equal(t, "Z", intToAlphabet(25))
	assert.Equal(t, "", intToAlphabet(26))

	idx, ok := AlphabetToInt("b")
	assert.True(t, ok)
	assert.Equal(t, int64(1), idx)
	_, ok = AlphabetToInt("AB")
	assert.False(t, ok)
	_, ok = AlphabetToInt("1")
	assert.False(t, ok)

	at, err := convertAnswerType(vo.QAAnswerTypeOption)
	require.NoError(t, err)
	assert.Equal(t, AnswerByChoices, at)
	at, err = convertAnswerType(vo.QAAnswerTypeText)
	require.NoError(t, err)
	assert.Equal(t, AnswerDirectly, at)
	_, err = convertAnswerType("bad")
	assert.Error(t, err)

	ct, err := convertChoiceType(vo.QAOptionTypeStatic)
	require.NoError(t, err)
	assert.Equal(t, FixedChoices, ct)
	ct, err = convertChoiceType(vo.QAOptionTypeDynamic)
	require.NoError(t, err)
	assert.Equal(t, DynamicChoices, ct)
	_, err = convertChoiceType("bad")
	assert.Error(t, err)

	cfg := &Config{}
	assert.True(t, cfg.RequireCheckpoint())
	n := &vo.Node{
		ID: "qa1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "QA"},
			Inputs: &vo.Inputs{
				QA: &vo.QA{
					Question:   "pick one {{x}}",
					AnswerType: vo.QAAnswerTypeOption,
					OptionType: vo.QAOptionTypeStatic,
					Options: []struct {
						Name string `json:"name"`
					}{{Name: "opt1"}, {Name: "opt2"}},
				},
			},
		},
	}
	ns, err := cfg.Adapt(ctx, n)
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeQuestionAnswer, ns.Type)
	assert.Equal(t, []string{"opt1", "opt2"}, cfg.FixedChoices)
	assert.Equal(t, []string{"branch_0", "branch_1", schema2.PortDefault}, cfg.ExpectPorts(ctx, n))

	// Dynamic ports
	nDyn := &vo.Node{Data: &vo.Data{Inputs: &vo.Inputs{QA: &vo.QA{AnswerType: vo.QAAnswerTypeOption, OptionType: vo.QAOptionTypeDynamic}}}}
	assert.Equal(t, []string{"branch_0", schema2.PortDefault}, cfg.ExpectPorts(ctx, nDyn))

	// BuildBranch
	branchFn, has := cfg.BuildBranch(ctx)
	assert.True(t, has)
	gotIdx, isDef, err := branchFn(ctx, map[string]any{OptionIDKey: "B"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), gotIdx)
	assert.False(t, isDef)

	gotIdx, isDef, err = branchFn(ctx, map[string]any{OptionIDKey: "other"})
	require.NoError(t, err)
	assert.Equal(t, int64(-1), gotIdx)
	assert.True(t, isDef)

	_, has = (&Config{AnswerType: AnswerDirectly}).BuildBranch(ctx)
	assert.False(t, has)

	// Build validations
	_, err = (&Config{AnswerType: "bad"}).Build(ctx, ns)
	assert.Error(t, err)
	_, err = (&Config{AnswerType: AnswerByChoices, ChoiceType: FixedChoices}).Build(ctx, ns)
	assert.Error(t, err)
	_, err = (&Config{AnswerType: AnswerDirectly, ExtractFromAnswer: true}).Build(ctx, ns)
	assert.Error(t, err)

	// AppendInterruptData
	initial := `{"messages":[{"type":"question","content_type":"text","content":"hi","id":"qa1_0"}]}`
	appended, err := AppendInterruptData(initial, "my answer")
	require.NoError(t, err)
	var parsed map[string][]*message
	require.NoError(t, sonic.UnmarshalString(appended, &parsed))
	require.Len(t, parsed["messages"], 2)
	assert.Equal(t, "qa1_1", parsed["messages"][1].ID)
	assert.Equal(t, "my answer", parsed["messages"][1].Content)
}

func TestQA_InvokeDirectChoicesAndExtract(t *testing.T) {
	ctx := context.Background()

	runQA := func(q *QuestionAnswer, st *stubQAState, in map[string]any) (map[string]any, error) {
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) *stubQAState { return st }),
		)
		require.NoError(t, g.AddLambdaNode("qa1", compose.InvokableLambda(q.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "qa1"))
		require.NoError(t, g.AddEdge("qa1", compose.END))
		r, err := g.Compile(ctx, compose.WithCheckPointStore(&memQACPStore{}))
		require.NoError(t, err)
		return r.Invoke(ctx, in, compose.WithCheckPointID("qa-cp"))
	}

	mockey.PatchConvey("QA direct ask, resume, choices exact and intent, and extract", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
		mockRepo.EXPECT().GenID(gomock.Any()).Return(int64(900), nil).AnyTimes()

		meta := *entity.NodeMetaByNodeType(entity.NodeTypeQuestionAnswer)

		// Direct answer ask -> interrupt -> resume
		qDirect := &QuestionAnswer{nodeKey: "qa1", nodeMeta: meta, questionTpl: "Name {{who}}?", answerType: AnswerDirectly}
		st := &stubQAState{}
		_, err := runQA(qDirect, st, map[string]any{"who": "user"})
		info, ok := compose.ExtractInterruptInfo(err)
		require.True(t, ok)
		assert.Equal(t, int64(900), info.RerunNodesExtra["qa1"].(*entity.InterruptEvent).ID)

		st.Resume = map[vo.NodeKey]string{"qa1": "Alice"}
		out, err := runQA(qDirect, st, map[string]any{"who": "user"})
		require.NoError(t, err)
		assert.Equal(t, "Alice", out[UserResponseKey])

		cbOut, err := qDirect.ToCallbackOutput(ctx, out)
		require.NoError(t, err)
		require.NotNil(t, cbOut.RawOutput)
		assert.Contains(t, *cbOut.RawOutput, "Alice")

		// Fixed choices exact match and LLM intent detect
		qChoice := &QuestionAnswer{
			nodeKey:      "qa1",
			nodeMeta:     meta,
			questionTpl:  "Pick",
			answerType:   AnswerByChoices,
			choiceType:   FixedChoices,
			fixedChoices: []string{"Red", "Blue"},
			model: &testutil.UTChatModel{
				InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
					return &schema.Message{Content: "1"}, nil
				},
			},
		}
		stChoice := &stubQAState{}
		_, err = runQA(qChoice, stChoice, map[string]any{})
		_, ok = compose.ExtractInterruptInfo(err)
		assert.True(t, ok)

		stChoice.Resume = map[vo.NodeKey]string{"qa1": "Blue"}
		outChoice, err := runQA(qChoice, stChoice, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, "B", outChoice[OptionIDKey])
		assert.Equal(t, "Blue", outChoice[OptionContentKey])

		// Intent detect on fuzzy answer
		stFuzzy := &stubQAState{
			Intermediate: map[vo.NodeKey]map[string]any{
				"qa1": {
					QuestionsKey: []map[string]any{{QuestionKey: "Pick", ChoicesKey: []string{"Red", "Blue"}}},
					AnswersKey:   []string{},
				},
			},
			Resume: map[vo.NodeKey]string{"qa1": "sky color"},
		}
		outFuzzy, err := runQA(qChoice, stFuzzy, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, "B", outFuzzy[OptionIDKey])

		// Dynamic choices empty error
		qDyn := &QuestionAnswer{nodeKey: "qa1", nodeMeta: meta, questionTpl: "Dyn", answerType: AnswerByChoices, choiceType: DynamicChoices}
		_, err = runQA(qDyn, &stubQAState{}, map[string]any{DynamicChoicesKey: []any{}})
		assert.Error(t, err)

		// Extract from answer via LLM
		qExtract := &QuestionAnswer{
			nodeKey:               "qa1",
			nodeMeta:              meta,
			questionTpl:           "Age?",
			answerType:            AnswerDirectly,
			needExtractFromAnswer: true,
			maxAnswerCount:        2,
			outputFields:          map[string]*vo.TypeInfo{"age": {Type: vo.DataTypeInteger, Required: true}},
			model: &testutil.UTChatModel{
				InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
					return &schema.Message{Content: `{"fields":{"age":"25"}}`}, nil
				},
			},
		}
		stExt := &stubQAState{
			Intermediate: map[vo.NodeKey]map[string]any{
				"qa1": {
					QuestionsKey: []map[string]any{{QuestionKey: "Age?"}},
					AnswersKey:   []string{},
				},
			},
			Resume: map[vo.NodeKey]string{"qa1": "I am 25"},
		}
		outExt, err := runQA(qExtract, stExt, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, int64(25), outExt["age"])
		assert.Equal(t, "I am 25", outExt[UserResponseKey])

		// Build with mocked modelbuilder
		mockey.Mock(modelbuilder.BuildModelByID).Return(&testutil.UTChatModel{}, nil, nil).Build()
		built, err := (&Config{
			AnswerType:        AnswerDirectly,
			ExtractFromAnswer: true,
			LLMParams:         &vo.LLMParams{ModelType: 1},
		}).Build(ctx, &schema2.NodeSchema{
			Key:         "qa1",
			OutputTypes: map[string]*vo.TypeInfo{"age": {Type: vo.DataTypeInteger}},
		})
		require.NoError(t, err)
		assert.NotNil(t, built.(*QuestionAnswer))
	})
}
