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

package repo

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	workflowAPI "github.com/newcoze/newcoze/backend/api/model/workflow"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/config"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	userentity "github.com/newcoze/newcoze/backend/domain/user/entity"
	"github.com/newcoze/newcoze/backend/infra/cache"
	cachepostgres "github.com/newcoze/newcoze/backend/infra/cache/impl/postgres"
	cacheredis "github.com/newcoze/newcoze/backend/infra/cache/impl/redis"
	"github.com/newcoze/newcoze/backend/infra/checkpoint"
	ormPostgres "github.com/newcoze/newcoze/backend/infra/orm/impl/postgres"
	mockStorage "github.com/newcoze/newcoze/backend/internal/mock/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/types/consts"
)

type seqIDGen struct {
	cur atomic.Int64
}

func (g *seqIDGen) GenID(_ context.Context) (int64, error) {
	return g.cur.Add(1), nil
}

func (g *seqIDGen) GenMultiIDs(_ context.Context, counts int) ([]int64, error) {
	out := make([]int64, counts)
	for i := range counts {
		out[i] = g.cur.Add(1)
	}
	return out, nil
}

func openIntegrationPGAndCache(t *testing.T) (*gorm.DB, cache.Cmdable) {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" && os.Getenv("POSTGRES_HOST") == "" {
		t.Skip("set POSTGRES_* or PG_TEST_DSN to run PostgreSQL/Redis integration tests")
	}
	db, err := ormPostgres.New()
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if os.Getenv("REDIS_ADDR") != "" {
		return db, cacheredis.New()
	}
	return db, cachepostgres.New(db)
}

func TestRepositoryLifecycleWithPGAndRedis(t *testing.T) {
	db, cacheCli := openIntegrationPGAndCache(t)
	ctx := context.Background()

	base := time.Now().UnixNano()
	idGen := &seqIDGen{}
	idGen.cur.Store(base + 100000)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockTOS := mockStorage.NewMockStorage(ctrl)
	mockTOS.EXPECT().GetObjectUrl(gomock.Any(), gomock.Any(), gomock.Any()).Return("", nil).AnyTimes()

	cpStore := checkpoint.NewRedisStore(cacheCli)
	wfRepo, err := NewRepository(idGen, db, cacheCli, mockTOS, cpStore, nil, &config.WorkflowConfig{})
	require.NoError(t, err)
	repoImpl := wfRepo.(*RepositoryImpl)

	spaceID := base + 1
	appID := base + 2
	userID := base + 3
	connID := int64(1024)

	// 1. CreateMeta + GetMeta + UpdateMeta
	wfID, err := repoImpl.CreateMeta(ctx, &vo.Meta{
		SpaceID:     spaceID,
		CreatorID:   userID,
		AuthorID:    userID,
		AppID:       ptr.Of(appID),
		Name:        "it-wf-1",
		Desc:        "initial desc",
		ContentType: workflowAPI.WorkFlowType_User,
		Mode:        workflowAPI.WorkflowMode_Workflow,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM "workflow_version" WHERE "workflow_id" = ?`, wfID)
		db.Exec(`DELETE FROM "workflow_snapshot" WHERE "workflow_id" = ?`, wfID)
		db.Exec(`DELETE FROM "workflow_reference" WHERE "referring_id" = ? OR "referred_id" = ?`, wfID, wfID)
		db.Exec(`DELETE FROM "connector_workflow_version" WHERE "workflow_id" = ?`, wfID)
		db.Exec(`DELETE FROM "chat_flow_role_config" WHERE "workflow_id" = ?`, wfID)
		db.Exec(`DELETE FROM "workflow_draft" WHERE "id" = ?`, wfID)
		db.Exec(`DELETE FROM "workflow_meta" WHERE "id" = ?`, wfID)
	})

	meta, err := repoImpl.GetMeta(ctx, wfID)
	require.NoError(t, err)
	assert.Equal(t, "it-wf-1", meta.Name)
	assert.Equal(t, spaceID, meta.SpaceID)

	newDesc := "updated desc"
	require.NoError(t, repoImpl.UpdateMeta(ctx, wfID, &vo.MetaUpdate{
		Desc: &newDesc,
	}))
	meta, err = repoImpl.GetMeta(ctx, wfID)
	require.NoError(t, err)
	assert.Equal(t, "updated desc", meta.Desc)

	// 2. Draft CRUD + Snapshot + DraftV2
	commitID := fmt.Sprintf("commit-%d", base)
	require.NoError(t, repoImpl.CreateOrUpdateDraft(ctx, wfID, &vo.DraftInfo{
		Canvas:          `{"nodes":[],"edges":[]}`,
		InputParamsStr:  "[]",
		OutputParamsStr: "[]",
		CommitID:        commitID,
	}))
	require.NoError(t, repoImpl.UpdateWorkflowDraftTestRunSuccess(ctx, wfID))
	require.NoError(t, repoImpl.CreateSnapshotIfNeeded(ctx, wfID, commitID))
	// Idempotent second call
	require.NoError(t, repoImpl.CreateSnapshotIfNeeded(ctx, wfID, commitID))

	draftInfo, err := repoImpl.DraftV2(ctx, wfID, commitID)
	require.NoError(t, err)
	assert.Equal(t, commitID, draftInfo.CommitID)
	assert.True(t, draftInfo.TestRunSuccess)

	// 3. Version + Connector version + GetEntity
	ver := "v1.0.0"
	require.NoError(t, repoImpl.CreateVersion(ctx, wfID, &vo.VersionInfo{
		VersionMeta: &vo.VersionMeta{
			Version:            ver,
			VersionDescription: "first release",
			VersionCreatorID:   userID,
		},
		CanvasInfo: vo.CanvasInfo{
			Canvas:          `{"nodes":[],"edges":[]}`,
			InputParamsStr:  "[]",
			OutputParamsStr: "[]",
		},
		CommitID: commitID,
	}, nil))

	vInfo, existed, err := repoImpl.GetVersion(ctx, wfID, ver)
	require.NoError(t, err)
	assert.True(t, existed)
	assert.Equal(t, ver, vInfo.Version)

	latest, err := repoImpl.GetLatestVersion(ctx, wfID)
	require.NoError(t, err)
	assert.Equal(t, ver, latest.Version)

	require.NoError(t, repoImpl.BatchCreateConnectorWorkflowVersion(ctx, appID, connID, []int64{wfID}, ver))
	isConnVer, err := repoImpl.IsApplicationConnectorWorkflowVersion(ctx, connID, wfID, ver)
	require.NoError(t, err)
	assert.True(t, isConnVer)
	versions, err := repoImpl.GetVersionListByConnectorAndWorkflowID(ctx, connID, wfID, 10)
	require.NoError(t, err)
	assert.Contains(t, versions, ver)

	entDraft, err := repoImpl.GetEntity(ctx, &vo.GetPolicy{ID: wfID, QType: workflowModel.FromDraft})
	require.NoError(t, err)
	assert.Equal(t, wfID, entDraft.ID)

	entVer, err := repoImpl.GetEntity(ctx, &vo.GetPolicy{ID: wfID, QType: workflowModel.FromSpecificVersion, Version: ver})
	require.NoError(t, err)
	assert.Equal(t, ver, entVer.Version)

	// 4. MGet queries
	drafts, total, err := repoImpl.MGetDrafts(ctx, &vo.MGetPolicy{MetaQuery: vo.MetaQuery{
		SpaceID:         ptr.Of(spaceID),
		Page:            &vo.Page{Page: 0, Size: 10},
		NeedTotalNumber: true,
	}})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, drafts, 1)

	latestList, totalLatest, err := repoImpl.MGetLatestVersion(ctx, &vo.MGetPolicy{MetaQuery: vo.MetaQuery{
		SpaceID:         ptr.Of(spaceID),
		Page:            &vo.Page{Page: 0, Size: 10},
		NeedTotalNumber: true,
	}})
	require.NoError(t, err)
	assert.Equal(t, int64(1), totalLatest)
	assert.Len(t, latestList, 1)

	metas, totalMetas, err := repoImpl.MGetMetas(ctx, &vo.MetaQuery{IDs: []int64{wfID}, NeedTotalNumber: true})
	require.NoError(t, err)
	assert.Equal(t, int64(1), totalMetas)
	assert.Contains(t, metas, wfID)

	appWFs, _, err := repoImpl.GetDraftWorkflowsByAppID(ctx, appID)
	require.NoError(t, err)
	assert.Contains(t, appWFs, wfID)

	refs, err := repoImpl.MGetReferences(ctx, &vo.MGetReferencePolicy{ReferredIDs: []int64{wfID}})
	require.NoError(t, err)
	assert.Empty(t, refs)

	// 5. ChatFlowRoleConfig CRUD
	roleID, err := repoImpl.CreateChatFlowRoleConfig(ctx, &entity.ChatFlowRole{
		WorkflowID:  wfID,
		ConnectorID: connID,
		Name:        "role-1",
		Description: "desc-1",
		Version:     ver,
		CreatorID:   userID,
	})
	require.NoError(t, err)
	role, err, exists := repoImpl.GetChatFlowRoleConfig(ctx, wfID, ver)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, "role-1", role.Name)

	newRoleName := "role-2"
	require.NoError(t, repoImpl.UpdateChatFlowRoleConfig(ctx, wfID, &vo.ChatFlowRoleUpdate{
		Name: &newRoleName,
	}))
	require.NoError(t, repoImpl.DeleteChatFlowRoleConfig(ctx, roleID, wfID))

	// 6. CopyWorkflow + Delete / MDelete
	copyCtx := ctxcache.Init(ctx)
	ctxcache.Store(copyCtx, consts.SessionDataKeyInCtx, &userentity.Session{UserID: userID})
	copiedWF, err := repoImpl.CopyWorkflow(copyCtx, wfID, vo.CopyWorkflowPolicy{
		TargetSpaceID: &spaceID,
		TargetAppID:   &appID,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM "workflow_draft" WHERE "id" = ?`, copiedWF.ID)
		db.Exec(`DELETE FROM "workflow_meta" WHERE "id" = ?`, copiedWF.ID)
	})
	require.NoError(t, repoImpl.Delete(ctx, copiedWF.ID))

	// 7. Conversation template & static conversation CRUD
	tmplID, err := repoImpl.CreateDraftConversationTemplate(ctx, &vo.CreateConversationTemplateMeta{
		AppID:   appID,
		SpaceID: spaceID,
		Name:    "Default",
		UserID:  userID,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM "app_static_conversation_draft" WHERE "template_id" = ?`, tmplID)
		db.Exec(`DELETE FROM "app_static_conversation_online" WHERE "template_id" = ?`, tmplID)
		db.Exec(`DELETE FROM "app_conversation_template_draft" WHERE "template_id" = ?`, tmplID)
		db.Exec(`DELETE FROM "app_conversation_template_online" WHERE "template_id" = ?`, tmplID)
	})

	tmpl, existed, err := repoImpl.GetConversationTemplate(ctx, vo.Draft, vo.GetConversationTemplatePolicy{AppID: ptr.Of(appID), Name: ptr.Of("Default")})
	require.NoError(t, err)
	assert.True(t, existed)
	assert.Equal(t, tmplID, tmpl.TemplateID)

	require.NoError(t, repoImpl.UpdateDraftConversationTemplateName(ctx, tmplID, "Renamed"))
	listed, err := repoImpl.ListConversationTemplate(ctx, vo.Draft, &vo.ListConversationTemplatePolicy{AppID: appID})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "Renamed", listed[0].Name)

	require.NoError(t, repoImpl.BatchCreateOnlineConversationTemplate(ctx, listed, ver))
	convID, secID, existed, err := repoImpl.GetOrCreateStaticConversation(ctx, vo.Draft, func(_ context.Context, _, _, _ int64) (*conventity.Conversation, error) {
		return &conventity.Conversation{ID: base + 9001, SectionID: base + 9002}, nil
	}, &vo.CreateStaticConversation{BizID: appID, TemplateID: tmplID, ConnectorID: connID, UserID: userID})
	require.NoError(t, err)
	assert.False(t, existed)
	assert.Equal(t, base+9001, convID)
	assert.Equal(t, base+9002, secID)

	foundName, ok, err := repoImpl.GetStaticConversationByID(ctx, vo.Draft, appID, connID, convID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "Renamed", foundName)

	require.NoError(t, repoImpl.UpdateStaticConversation(ctx, vo.Draft, tmplID, connID, userID, base+9003))
	staticConv, ok, err := repoImpl.GetStaticConversationByTemplateID(ctx, vo.Draft, userID, connID, tmplID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, base+9003, staticConv.ConversationID)

	_, err = repoImpl.DeleteDraftConversationTemplate(ctx, tmplID)
	require.NoError(t, err)

	// 8. ExecuteHistoryStore lifecycle against real PG + Redis
	wfExecID := base + 50001
	nodeExecID := base + 50002
	t.Cleanup(func() {
		db.Exec(`DELETE FROM "node_execution" WHERE "execute_id" = ?`, wfExecID)
		db.Exec(`DELETE FROM "workflow_execution" WHERE "id" = ?`, wfExecID)
	})
	require.NoError(t, repoImpl.CreateWorkflowExecution(ctx, &entity.WorkflowExecution{
		ID:         wfExecID,
		WorkflowID: wfID,
		SpaceID:    spaceID,
		Status:     entity.WorkflowRunning,
		Input:      ptr.Of(`{}`),
		ExecuteConfig: workflowModel.ExecuteConfig{
			WorkflowMode: workflowAPI.WorkflowMode_Workflow,
		},
	}))
	gotExec, ok, err := repoImpl.GetWorkflowExecution(ctx, wfExecID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, entity.WorkflowRunning, gotExec.Status)

	locked, curStatus, err := repoImpl.TryLockWorkflowExecution(ctx, wfExecID, 0)
	require.NoError(t, err)
	assert.False(t, locked)
	assert.Equal(t, entity.WorkflowRunning, curStatus)

	require.NoError(t, repoImpl.CreateNodeExecution(ctx, &entity.NodeExecution{
		ID:        nodeExecID,
		ExecuteID: wfExecID,
		NodeID:    "n1",
		NodeName:  "Node 1",
		NodeType:  entity.NodeTypeOutputEmitter,
		Status:    entity.NodeRunning,
	}))
	streamOut := "partial-stream"
	require.NoError(t, repoImpl.UpdateNodeExecutionStreaming(ctx, &entity.NodeExecution{
		ID:     nodeExecID,
		Output: &streamOut,
	}))
	ne, ok, err := repoImpl.GetNodeExecution(ctx, wfExecID, "n1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, entity.NodeRunning, ne.Status)

	nesStreaming, err := repoImpl.GetNodeExecutionsByWfExeID(ctx, wfExecID)
	require.NoError(t, err)
	require.Len(t, nesStreaming, 1)
	require.NotNil(t, nesStreaming[0].Output)
	assert.Equal(t, streamOut, *nesStreaming[0].Output)

	require.NoError(t, repoImpl.CancelAllRunningNodes(ctx, wfExecID))
	nes, err := repoImpl.GetNodeExecutionsByWfExeID(ctx, wfExecID)
	require.NoError(t, err)
	require.Len(t, nes, 1)
	assert.Equal(t, entity.NodeFailed, nes[0].Status)

	require.NoError(t, repoImpl.SetTestRunLatestExeID(ctx, wfID, userID, wfExecID))
	latestExeID, err := repoImpl.GetTestRunLatestExeID(ctx, wfID, userID)
	require.NoError(t, err)
	assert.Equal(t, wfExecID, latestExeID)

	require.NoError(t, repoImpl.SetNodeDebugLatestExeID(ctx, wfID, "n1", userID, wfExecID))
	latestDebugID, err := repoImpl.GetNodeDebugLatestExeID(ctx, wfID, "n1", userID)
	require.NoError(t, err)
	assert.Equal(t, wfExecID, latestDebugID)

	// 9. CancelSignalStore, InterruptEventStore & CheckpointStore against real cache/Redis
	require.NoError(t, repoImpl.SetWorkflowCancelFlag(ctx, wfExecID))
	canceled, err := repoImpl.GetWorkflowCancelFlag(ctx, wfExecID)
	require.NoError(t, err)
	assert.True(t, canceled)

	ev := &entity.InterruptEvent{ID: base + 60001, NodeKey: "n1", InterruptData: "ask"}
	require.NoError(t, repoImpl.SaveInterruptEvents(ctx, wfExecID, []*entity.InterruptEvent{ev}))
	first, ok, err := repoImpl.GetFirstInterruptEvent(ctx, wfExecID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, ev.ID, first.ID)
	_, _, err = repoImpl.PopFirstInterruptEvent(ctx, wfExecID)
	require.NoError(t, err)

	cpKey := fmt.Sprintf("it-cp-%d", base)
	require.NoError(t, cpStore.Set(ctx, cpKey, []byte("checkpoint-bytes")))
	cpBytes, ok, err := cpStore.Get(ctx, cpKey)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []byte("checkpoint-bytes"), cpBytes)
	_ = cacheCli.Del(ctx, cpKey).Err()
}
