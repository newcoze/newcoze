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

package newcoze

import (
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"

	newcoze "github.com/newcoze/newcoze/backend/api/handler/newcoze"
	"github.com/newcoze/newcoze/backend/api/middleware"
)

// Register attaches all HTTP routes using explicit, fail-closed route-group auth middleware.
// - Public: login, public config (docs_url, default_locale), OAuth callbacks.
// - /api/admin/*: SessionAuthMW + AdminAuthMW (DB-verified is_admin = true).
// - /api/*: SessionAuthMW + I18nMW (refreshes locale from live user session).
// - /v1/*: OpenapiAuthMW (active, unexpired space-bound API key).
func Register(r *server.Hertz) {
	root := r.Group("/")

	// ---------------- Public Endpoints (No Auth) ----------------
	publicAPI := root.Group("/api")
	{
		publicAPI.GET("/config/public", newcoze.GetPublicConfig)
		publicAPI.POST("/passport/web/email/login/", middleware.LoginRateLimitMW(20, time.Minute), newcoze.PassportWebEmailLoginPost)
		// HMAC-signed internal read-only blob download endpoint for stateless newcoze-sandbox nodes.
		publicAPI.GET("/internal/sandbox/blob/:sha256", newcoze.ServeSandboxBlob)
	}

	// ---------------- Authenticated Web API (Session Cookie) ----------------
	authAPI := root.Group("/api", middleware.SessionAuthMW(), middleware.I18nMW())
	{
		// Admin API (live DB is_admin=true check)
		admin := authAPI.Group("/admin", middleware.AdminAuthMW())
		{
			// Users
			admin.GET("/users", newcoze.AdminListUsers)
			admin.POST("/users", newcoze.AdminCreateUser)
			admin.PUT("/users/:id", newcoze.AdminUpdateUser)
			admin.POST("/users/:id/reset_password", newcoze.AdminResetUserPassword)
			admin.POST("/users/:id/status", newcoze.AdminSetUserStatus)

			// Spaces & Members
			admin.GET("/spaces", newcoze.AdminListSpaces)
			admin.POST("/spaces", newcoze.AdminCreateSpace)
			admin.PUT("/spaces/:id", newcoze.AdminUpdateSpace)
			admin.DELETE("/spaces/:id", newcoze.AdminDeleteSpace)
			admin.GET("/spaces/:id/members", newcoze.AdminListSpaceMembers)
			admin.PUT("/spaces/:id/members", newcoze.AdminReplaceSpaceMembers)

			// Space-bound API Keys
			admin.GET("/api_keys", newcoze.AdminListAPIKeys)
			admin.POST("/api_keys", newcoze.AdminCreateAPIKey)
			admin.POST("/api_keys/:id/spaces", newcoze.AdminUpdateAPIKeySpaces)
			admin.POST("/api_keys/:id/status", newcoze.AdminSetAPIKeyStatus)
			admin.DELETE("/api_keys/:id", newcoze.AdminDeleteAPIKey)

			// Native MCP Server status & in-process self-check
			admin.GET("/mcp_server/status", newcoze.AdminGetMCPServerStatus)
			admin.POST("/mcp_server/test", newcoze.AdminTestMCPServer)

			// System & Storage Config
			cfg := admin.Group("/config")
			{
				cfg.GET("/basic/get", newcoze.GetBasicConfiguration)
				cfg.POST("/basic/save", newcoze.SaveBasicConfiguration)
				cfg.GET("/knowledge/get", newcoze.GetKnowledgeConfig)
				cfg.POST("/knowledge/save", newcoze.UpdateKnowledgeConfig)
				cfg.GET("/embedding_profiles", newcoze.AdminListEmbeddingProfiles)
				cfg.POST("/embedding_profiles", newcoze.AdminCreateEmbeddingProfile)
				cfg.POST("/embedding_profiles/test", newcoze.AdminTestEmbeddingProfile)
				cfg.PUT("/embedding_profiles/:id", newcoze.AdminUpdateEmbeddingProfile)
				cfg.POST("/embedding_profiles/:id/set_default", newcoze.AdminSetDefaultEmbeddingProfile)
				cfg.DELETE("/embedding_profiles/:id", newcoze.AdminDeleteEmbeddingProfile)
				cfg.GET("/embedding_profiles/:id/references", newcoze.AdminGetEmbeddingProfileReferences)
				cfg.GET("/rerank", newcoze.AdminGetRerankConfig)
				cfg.POST("/rerank", newcoze.AdminSaveRerankConfig)
				cfg.POST("/rerank/test", newcoze.AdminTestRerankConfig)
				cfg.GET("/model/list", newcoze.GetModelList)
				cfg.POST("/model/create", newcoze.CreateModel)
				cfg.PUT("/model/:id", newcoze.AdminUpdateModel)
				cfg.POST("/model/delete", newcoze.DeleteModel)
				cfg.GET("/model_group/list", newcoze.AdminListModelGroups)
				cfg.POST("/model_group/create", newcoze.AdminCreateModelGroup)
				cfg.PUT("/model_group/:id", newcoze.AdminUpdateModelGroup)
				cfg.POST("/model_group/delete", newcoze.AdminDeleteModelGroup)
				cfg.GET("/storage", newcoze.AdminGetStorageConfig)
				cfg.GET("/sandbox", newcoze.AdminGetSandboxConfig)
				cfg.POST("/sandbox", newcoze.AdminSaveSandboxConfig)
				cfg.POST("/sandbox/test", newcoze.AdminTestSandboxConfig)
				cfg.POST("/storage", newcoze.AdminSaveStorageConfig)
				cfg.POST("/storage/test", newcoze.AdminTestStorageConfig)
				cfg.GET("/system", newcoze.AdminGetSystemSettings)
				cfg.POST("/system", newcoze.AdminSaveSystemSettings)
				cfg.GET("/security", newcoze.AdminGetSecuritySettings)
				cfg.POST("/security", newcoze.AdminSaveSecuritySettings)
			}
		}

		// Passport / User Profile
		authAPI.POST("/passport/account/info/v2/", newcoze.PassportAccountInfoV2)
		authAPI.POST("/permission_api/newcoze_web_app/impersonate_newcoze_user", newcoze.ImpersonateNewcozeUser)
		authAPI.POST("/passport/web/logout/", newcoze.PassportWebLogoutGet)
		authAPI.POST("/passport/web/email/password/reset/", newcoze.PassportWebEmailPasswordResetGet)
		authAPI.POST("/user/update_profile", newcoze.UserUpdateProfile)
		authAPI.POST("/user/update_profile_check", newcoze.UpdateUserProfileCheck)
		authAPI.POST("/web/user/update/upload_avatar/", newcoze.UserUpdateAvatar)

		// Direct PostgreSQL Resource Lists & Space-Shared Stars
		authAPI.POST("/resources/list", newcoze.ListSpaceResources)
		authAPI.POST("/resource/star", newcoze.StarResource)

		// User-defined resource groups (max 10 per space, one group per resource)
		authAPI.POST("/resource/groups", newcoze.ListResourceGroups)
		authAPI.POST("/resource/group/create", newcoze.CreateResourceGroup)
		authAPI.POST("/resource/group/update", newcoze.UpdateResourceGroup)
		authAPI.POST("/resource/group/delete", newcoze.DeleteResourceGroup)
		authAPI.POST("/resource/group/assign", newcoze.AssignResourceGroup)

		// Common Upload & Helpers
		upload := authAPI.Group("/common/upload")
		{
			upload.GET("/apply_upload_action", newcoze.ApplyUploadAction)
			upload.POST("/apply_upload_action", newcoze.ApplyUploadAction)
			upload.POST("/*tos_uri", newcoze.CommonUpload)
		}
		authAPI.POST("/developer/get_icon", newcoze.GetIcon)
		authAPI.POST("/playground/upload/auth_token", newcoze.GetUploadAuthToken)
		authAPI.POST("/model/get_type_list", newcoze.GetTypeList)
		authAPI.POST("/common/upload_file", newcoze.BotUploadFile)

		// Knowledge Base
		knowledge := authAPI.Group("/knowledge")
		{
			knowledge.POST("/create", newcoze.CreateDataset)
			knowledge.POST("/delete", newcoze.DeleteDataset)
			knowledge.POST("/detail", newcoze.DatasetDetail)
			knowledge.POST("/list", newcoze.ListDataset)
			knowledge.POST("/update", newcoze.UpdateDataset)
			ext := knowledge.Group("/external")
			{
				ext.POST("/create", newcoze.CreateExternalKnowledge)
				ext.POST("/detail", newcoze.GetExternalKnowledgeDetail)
				ext.POST("/update", newcoze.UpdateExternalKnowledge)
				ext.POST("/test", newcoze.TestExternalKnowledge)
			}
			doc := knowledge.Group("/document")
			{
				doc.POST("/create", newcoze.CreateDocument)
				doc.POST("/delete", newcoze.DeleteDocument)
				doc.POST("/list", newcoze.ListDocument)
				doc.POST("/resegment", newcoze.Resegment)
				doc.POST("/update", newcoze.UpdateDocument)
				doc.POST("/progress/get", newcoze.GetDocumentProgress)
			}
			knowledge.POST("/icon/get", newcoze.GetIconForDataset)
			knowledge.POST("/release/create", newcoze.CreateRelease)
			knowledge.POST("/release/retry", newcoze.RetryRelease)
			knowledge.POST("/release/force_pass", newcoze.ForcePassRelease)
			knowledge.POST("/release/cancel", newcoze.CancelRelease)
			knowledge.POST("/release/list", newcoze.ListRelease)
			knowledge.POST("/release/detail", newcoze.GetReleaseDetail)
			knowledge.POST("/release/revoke", newcoze.RevokeRelease)
			knowledge.POST("/release/purge", newcoze.PurgeRelease)
			knowledge.POST("/release/set_latest", newcoze.SetLatestRelease)
			knowledge.POST("/release/diff", newcoze.DiffRelease)
			knowledge.POST("/release/slices", newcoze.ListReleaseSlices)
			knowledge.POST("/release/dependents", newcoze.ListKnowledgeDependents)
			knowledge.POST("/retrieve/test", newcoze.TestRetrieve)
			knowledge.POST("/eval_case/list", newcoze.ListEvalCases)
			knowledge.POST("/eval_case/create", newcoze.CreateEvalCase)
			knowledge.POST("/eval_case/update", newcoze.UpdateEvalCase)
			knowledge.POST("/eval_case/delete", newcoze.DeleteEvalCase)
			review := knowledge.Group("/review")
			{
				review.POST("/create", newcoze.CreateDocumentReview)
				review.POST("/mget", newcoze.MGetDocumentReview)
				review.POST("/save", newcoze.SaveDocumentReview)
			}
			slice := knowledge.Group("/slice")
			{
				slice.POST("/create", newcoze.CreateSlice)
				slice.POST("/delete", newcoze.DeleteSlice)
				slice.POST("/list", newcoze.ListSlice)
				slice.POST("/update", newcoze.UpdateSlice)
			}
		}

		// Memory / Datasource / Variables (Workflow-scoped)
		memory := authAPI.Group("/memory")
		{
			memory.GET("/sys_variable_conf", newcoze.GetSysVariableConf)
			ds := memory.Group("/datasource")
			{
				ds.POST("/connection/create", newcoze.DatasourceCreateConnection)
				ds.POST("/connection/update", newcoze.DatasourceUpdateConnection)
				ds.POST("/connection/delete", newcoze.DatasourceDeleteConnection)
				ds.POST("/connection/get", newcoze.DatasourceGetConnection)
				ds.POST("/connection/list", newcoze.DatasourceListConnections)
				ds.POST("/connection/test", newcoze.DatasourceTestConnection)
				ds.POST("/connection/references", newcoze.DatasourceConnectionReferences)
				ds.POST("/table/browse", newcoze.DatasourceBrowseTables)
				ds.POST("/table/select", newcoze.DatasourceSelectTables)
				ds.POST("/table/unselect", newcoze.DatasourceUnselectTable)
				ds.POST("/table/list", newcoze.DatasourceListTables)
				ds.POST("/table/describe", newcoze.DatasourceDescribeTable)
				ds.POST("/table/mget", newcoze.DatasourceMGetTables)
			}
		}

		// Playground API (Spaces, User basic info, File URLs)
		pg := authAPI.Group("/playground_api")
		{
			pg.POST("/get_file_list", newcoze.GetFileUrls)
			pg.POST("/get_imagex_url", newcoze.GetImagexShortUrl)
			pg.POST("/mget_user_info", newcoze.MGetUserBasicInfo)
			pg.POST("/space/list", newcoze.GetSpaceListV2)
		}

		// Remote MCP Server & Tool APIs
		mcpAPI := authAPI.Group("/mcp")
		{
			mcpAPI.POST("/server/create", newcoze.CreateMCPServer)
			mcpAPI.POST("/server/update", newcoze.UpdateMCPServer)
			mcpAPI.POST("/server/delete", newcoze.DeleteMCPServer)
			mcpAPI.POST("/server/detail", newcoze.GetMCPServerDetail)
			mcpAPI.POST("/server/list", newcoze.ListMCPServersWithTools)
			mcpAPI.POST("/server/test", newcoze.TestMCPServer)
			mcpAPI.POST("/server/sync", newcoze.SyncMCPServerTools)
			mcpAPI.POST("/server/toggle", newcoze.ToggleMCPServer)
			mcpAPI.POST("/tool/toggle", newcoze.ToggleMCPTool)
			mcpAPI.POST("/tool/debug", newcoze.DebugMCPTool)
		}

		// Agent Skills Management APIs
		skillAPI := authAPI.Group("/skill")
		{
			skillAPI.POST("/create", newcoze.CreateSkill)
			skillAPI.POST("/import", newcoze.ImportSkill)
			skillAPI.GET("/export", newcoze.ExportSkill)
			skillAPI.POST("/list", newcoze.ListSkills)
			skillAPI.POST("/detail", newcoze.GetSkillDetail)
			skillAPI.POST("/update", newcoze.UpdateSkill)
			skillAPI.POST("/delete", newcoze.DeleteSkill)
			skillAPI.POST("/file/list", newcoze.ListSkillFiles)
			skillAPI.POST("/file/get", newcoze.GetSkillFile)
			skillAPI.POST("/file/upsert", newcoze.UpsertSkillFile)
			skillAPI.POST("/file/delete", newcoze.DeleteSkillFile)
			skillAPI.POST("/file/rename", newcoze.RenameSkillFile)
			skillAPI.POST("/publish", newcoze.PublishSkill)
			skillAPI.POST("/unpublish", newcoze.UnpublishSkill)
			skillAPI.POST("/versions", newcoze.ListSkillVersions)
			skillAPI.POST("/version/restore", newcoze.RestoreSkillVersion)
		}

		// Workspace Read-Only FileBox Management APIs
		fileboxAPI := authAPI.Group("/filebox")
		{
			fileboxAPI.POST("/create", newcoze.CreateFileBox)
			fileboxAPI.POST("/list", newcoze.ListFileBoxes)
			fileboxAPI.POST("/detail", newcoze.GetFileBoxDetail)
			fileboxAPI.POST("/update", newcoze.UpdateFileBox)
			fileboxAPI.POST("/delete", newcoze.DeleteFileBox)
			fileboxAPI.POST("/files/upload", newcoze.UploadFileBoxFiles)
			fileboxAPI.POST("/files/import_zip", newcoze.ImportFileBoxZip)
			fileboxAPI.POST("/files/upsert_text", newcoze.UpsertFileBoxText)
			fileboxAPI.POST("/files/content", newcoze.GetFileBoxFileContent)
			fileboxAPI.GET("/files/download", newcoze.DownloadFileBoxFile)
			fileboxAPI.POST("/files/rename", newcoze.RenameFileBoxFile)
			fileboxAPI.POST("/files/delete", newcoze.DeleteFileBoxFile)
		}

		// Workflow & Chatflow APIs
		wf := authAPI.Group("/workflow_api")
		{
			wf.GET("/apiDetail", newcoze.GetApiDetail)
			wf.POST("/batch_delete", newcoze.BatchDeleteWorkflow)
			wf.POST("/cancel", newcoze.CancelWorkFlow)
			wf.POST("/canvas", newcoze.GetCanvasInfo)
			wf.POST("/copy", newcoze.CopyWorkflow)
			wf.POST("/copy_wk_template", newcoze.CopyWkTemplateApi)
			wf.POST("/create", newcoze.CreateWorkflow)
			wf.POST("/delete", newcoze.DeleteWorkflow)
			wf.POST("/delete_strategy", newcoze.GetDeleteStrategy)
			wf.POST("/example_workflow_list", newcoze.GetExampleWorkFlowList)
			wf.GET("/get_node_execute_history", newcoze.GetNodeExecuteHistory)
			wf.GET("/get_process", newcoze.GetWorkFlowProcess)
			wf.POST("/get_trace", newcoze.GetTraceSDK)
			wf.POST("/history_schema", newcoze.GetHistorySchema)
			wf.POST("/list_spans", newcoze.ListRootSpans)
			wf.POST("/llm_fc_setting_detail", newcoze.GetLLMNodeFCSettingDetail)
			wf.POST("/llm_fc_setting_merged", newcoze.GetLLMNodeFCSettingsMerged)
			wf.POST("/nodeDebug", newcoze.WorkflowNodeDebugV2)
			wf.POST("/node_panel_search", newcoze.NodePanelSearch)
			wf.POST("/node_template_list", newcoze.NodeTemplateList)
			wf.POST("/node_type", newcoze.QueryWorkflowNodeTypes)
			wf.POST("/publish", newcoze.PublishWorkflow)
			wf.POST("/version_list", newcoze.ListWorkflowVersions)
			wf.POST("/version_references", newcoze.GetWorkflowVersionReferences)
			wf.POST("/version_unpublish", newcoze.UnpublishWorkflowVersion)
			wf.POST("/released_workflows", newcoze.GetReleasedWorkflows)
			wf.POST("/save", newcoze.SaveWorkflow)
			wf.POST("/sign_image_url", newcoze.SignImageURL)
			wf.POST("/test_resume", newcoze.WorkFlowTestResume)
			wf.POST("/test_run", newcoze.WorkFlowTestRun)
			wf.POST("/update_meta", newcoze.UpdateWorkflowMeta)
			wf.POST("/validate_tree", newcoze.ValidateTree)
			wf.POST("/workflow_detail", newcoze.GetWorkflowDetail)
			wf.POST("/workflow_detail_info", newcoze.GetWorkflowDetailInfo)
			wf.POST("/workflow_list", newcoze.GetWorkFlowList)
			wf.POST("/workflow_references", newcoze.GetWorkflowReferences)
			wf.POST("/upload/auth_token", newcoze.GetWorkflowUploadAuthToken)
		}
	}

	// ---------------- Native MCP Server (Streamable HTTP, Authorization: Bearer sk-...) ----------------
	root.POST("/mcp", middleware.RejectWebImpersonationTokenMW(), middleware.OpenapiAuthMW(), newcoze.HandleMCPServer)
	root.GET("/mcp", middleware.RejectWebImpersonationTokenMW(), middleware.OpenapiAuthMW(), newcoze.HandleMCPServerGet)
	root.DELETE("/mcp", middleware.RejectWebImpersonationTokenMW(), middleware.OpenapiAuthMW(), newcoze.HandleMCPServerDelete)

	// ---------------- Space-Bound OpenAPI v1 (Authorization: Bearer sk-...) ----------------
	v1 := root.Group("/v1", middleware.OpenapiAuthMW())
	{
		// Workflows & Chatflows (9 endpoints)
		v1.GET("/workflows", middleware.RequireOpenAPIScope("workflows:read"), newcoze.OpenAPIListWorkflows)
		v1.GET("/workflows/:workflow_id", middleware.RequireOpenAPIScope("workflows:read"), newcoze.OpenAPIGetWorkflowInfo)
		v1.POST("/workflows/run", middleware.RequireOpenAPIScope("workflows:run"), newcoze.OpenAPIRunFlow)
		v1.POST("/workflows/stream_run", middleware.RequireOpenAPIScope("workflows:run"), newcoze.OpenAPIStreamRunFlow)
		v1.POST("/workflows/resume", middleware.RequireOpenAPIScope("workflows:run"), newcoze.OpenAPIResumeFlow)
		v1.POST("/workflows/stream_resume", middleware.RequireOpenAPIScope("workflows:run"), newcoze.OpenAPIStreamResumeFlow)
		v1.GET("/workflows/:workflow_id/run_histories/:execute_id", middleware.RequireOpenAPIScope("workflows:read"), newcoze.OpenAPIGetWorkflowRunHistory)
		v1.POST("/workflows/chat", middleware.RequireOpenAPIScope("workflows:run"), newcoze.OpenAPIChatFlowRun)
		v1.POST("/workflows/chat/clear", middleware.RequireOpenAPIScope("workflows:run"), newcoze.OpenAPIClearChatFlowContext)

		// Knowledge Datasets (3 endpoints)
		v1.GET("/datasets", middleware.RequireOpenAPIScope("datasets:read"), newcoze.ListDatasetOpenAPI)
		v1.POST("/datasets/retrieval", middleware.RequireOpenAPIScope("datasets:retrieve"), newcoze.RetrieveDatasetOpenAPI)
		v1.GET("/datasets/:dataset_id/versions", middleware.RequireOpenAPIScope("datasets:read"), newcoze.ListDatasetVersionsOpenAPI)
	}
}
