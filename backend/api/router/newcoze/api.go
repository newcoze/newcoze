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
	"github.com/cloudwego/hertz/pkg/app/server"

	newcoze "github.com/newcoze/newcoze/backend/api/handler/newcoze"
	"github.com/newcoze/newcoze/backend/api/middleware"
)

// Register attaches all HTTP routes using explicit, fail-closed route-group auth middleware.
// - Public: login, public config (docs_url, default_locale), OAuth callbacks.
// - /api/admin/*: SessionAuthMW + AdminAuthMW (DB-verified is_admin = true).
// - /api/*: SessionAuthMW + I18nMW (refreshes locale from live user session).
// - /v1/* and /open_api/*: OpenapiAuthMW (active, unexpired space-bound API key).
func Register(r *server.Hertz) {
	root := r.Group("/")

	// ---------------- Public Endpoints (No Auth) ----------------
	publicAPI := root.Group("/api")
	{
		publicAPI.GET("/config/public", newcoze.GetPublicConfig)
		publicAPI.POST("/passport/web/email/login/", newcoze.PassportWebEmailLoginPost)
		publicAPI.GET("/oauth/authorization_code", newcoze.OauthAuthorizationCode)
		publicAPI.GET("/plugin_oauth/:plugin_id/authorization_code", newcoze.PluginOauthAuthorizationCode)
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
			admin.POST("/api_keys/:id/status", newcoze.AdminSetAPIKeyStatus)
			admin.DELETE("/api_keys/:id", newcoze.AdminDeleteAPIKey)

			// System & Storage Config
			cfg := admin.Group("/config")
			{
				cfg.GET("/basic/get", newcoze.GetBasicConfiguration)
				cfg.POST("/basic/save", newcoze.SaveBasicConfiguration)
				cfg.GET("/knowledge/get", newcoze.GetKnowledgeConfig)
				cfg.POST("/knowledge/save", newcoze.UpdateKnowledgeConfig)
				cfg.GET("/model/list", newcoze.GetModelList)
				cfg.POST("/model/create", newcoze.CreateModel)
				cfg.PUT("/model/:id", newcoze.AdminUpdateModel)
				cfg.POST("/model/delete", newcoze.DeleteModel)
				cfg.GET("/storage", newcoze.AdminGetStorageConfig)
				cfg.POST("/storage", newcoze.AdminSaveStorageConfig)
				cfg.POST("/storage/test", newcoze.AdminTestStorageConfig)
				cfg.GET("/system", newcoze.AdminGetSystemSettings)
				cfg.POST("/system", newcoze.AdminSaveSystemSettings)
			}
		}

		// Passport / User Profile
		authAPI.POST("/passport/account/info/v2/", newcoze.PassportAccountInfoV2)
		authAPI.POST("/permission_api/newcoze_web_app/impersonate_newcoze_user", newcoze.ImpersonateNewcozeUser)
		authAPI.GET("/passport/web/logout/", newcoze.PassportWebLogoutGet)
		authAPI.GET("/passport/web/email/password/reset/", newcoze.PassportWebEmailPasswordResetGet)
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
		authAPI.POST("/bot/get_type_list", newcoze.GetTypeList) // model list helper kept for workflow model dropdown
		authAPI.POST("/bot/upload_file", newcoze.BotUploadFile)

		// Conversation history for Chatflow debugging
		conv := authAPI.Group("/conversation")
		{
			conv.POST("/break_message", newcoze.BreakMessage)
			conv.POST("/clear_message", newcoze.ClearConversationHistory)
			conv.POST("/create_section", newcoze.ClearConversationCtx)
			conv.POST("/delete_message", newcoze.DeleteMessage)
			conv.POST("/get_message_list", newcoze.GetMessageList)
		}

		// Knowledge Base
		knowledge := authAPI.Group("/knowledge")
		{
			knowledge.POST("/create", newcoze.CreateDataset)
			knowledge.POST("/delete", newcoze.DeleteDataset)
			knowledge.POST("/detail", newcoze.DatasetDetail)
			knowledge.POST("/list", newcoze.ListDataset)
			knowledge.POST("/update", newcoze.UpdateDataset)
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
			photo := knowledge.Group("/photo")
			{
				photo.POST("/caption", newcoze.UpdatePhotoCaption)
				photo.POST("/detail", newcoze.PhotoDetail)
				photo.POST("/extract_caption", newcoze.ExtractPhotoCaption)
				photo.POST("/list", newcoze.ListPhoto)
			}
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
			knowledge.POST("/table_schema/get", newcoze.GetTableSchema)
			knowledge.POST("/table_schema/validate", newcoze.ValidateTableSchema)
		}

		// Explore / Marketplace (Plugins & Workflow/Chatflow templates only; NO favorites)
		product := authAPI.Group("/marketplace/product")
		{
			product.GET("/call_info", newcoze.PublicGetProductCallInfo)
			product.GET("/detail", newcoze.PublicGetProductDetail)
			product.POST("/duplicate", newcoze.PublicDuplicateProduct)
			product.GET("/list", newcoze.PublicGetProductList)
			product.GET("/search", newcoze.PublicSearchProduct)
			product.GET("/search/suggest", newcoze.PublicSearchSuggest)
			product.GET("/category/list", newcoze.PublicGetProductCategoryList)
		}

		// Memory / Database / Variables (Workflow-scoped, no bot bindings)
		memory := authAPI.Group("/memory")
		{
			memory.GET("/doc_table_info", newcoze.GetDocumentTableInfo)
			memory.GET("/sys_variable_conf", newcoze.GetSysVariableConf)
			memory.GET("/table_mode_config", newcoze.GetModeConfig)
			db := memory.Group("/database")
			{
				db.POST("/add", newcoze.AddDatabase)
				db.POST("/delete", newcoze.DeleteDatabase)
				db.POST("/get_by_id", newcoze.GetDatabaseByID)
				db.POST("/get_connector_name", newcoze.GetConnectorName)
				db.POST("/get_online_database_id", newcoze.GetOnlineDatabaseId)
				db.POST("/get_template", newcoze.GetDatabaseTemplate)
				db.POST("/list", newcoze.ListDatabase)
				db.POST("/list_records", newcoze.ListDatabaseRecords)
				db.POST("/update", newcoze.UpdateDatabase)
				db.POST("/update_records", newcoze.UpdateDatabaseRecords)
			}
			memory.POST("/table_file/get_progress", newcoze.DatabaseFileProgressData)
			memory.POST("/table_file/submit", newcoze.SubmitDatabaseInsertTask)
			memory.POST("/table_schema/get", newcoze.GetDatabaseTableSchema)
			memory.POST("/table_schema/validate", newcoze.ValidateDatabaseTableSchema)
		}

		// Playground API (Spaces, Prompts, User basic info, File URLs)
		pg := authAPI.Group("/playground_api")
		{
			pg.POST("/delete_prompt_resource", newcoze.DeletePromptResource)
			pg.POST("/get_file_list", newcoze.GetFileUrls)
			pg.POST("/get_imagex_url", newcoze.GetImagexShortUrl)
			pg.POST("/get_official_prompt_list", newcoze.GetOfficialPromptResourceList)
			pg.GET("/get_prompt_resource_info", newcoze.GetPromptResourceInfo)
			pg.POST("/mget_user_info", newcoze.MGetUserBasicInfo)
			pg.POST("/report_user_behavior", newcoze.ReportUserBehavior)
			pg.POST("/upsert_prompt_resource", newcoze.UpsertPromptResource)
			pg.POST("/space/list", newcoze.GetSpaceListV2)
		}

		// Plugin OAuth & Develop APIs
		authAPI.POST("/plugin/get_oauth_schema", newcoze.GetOAuthSchema)
		authAPI.POST("/plugin/oauth/confirm", newcoze.PluginOauthConfirm)
		authAPI.GET("/plugin/oauth/get_oauth_info", newcoze.PluginOauthInfo)

		pluginAPI := authAPI.Group("/plugin_api")
		{
			pluginAPI.POST("/batch_create_api", newcoze.BatchCreateAPI)
			pluginAPI.POST("/check_and_lock_plugin_edit", newcoze.CheckAndLockPluginEdit)
			pluginAPI.POST("/convert_to_openapi", newcoze.Convert2OpenAPI)
			pluginAPI.POST("/create_api", newcoze.CreateAPI)
			pluginAPI.POST("/debug_api", newcoze.DebugAPI)
			pluginAPI.POST("/del_plugin", newcoze.DelPlugin)
			pluginAPI.POST("/delete_api", newcoze.DeleteAPI)
			pluginAPI.POST("/get_dev_plugin_list", newcoze.GetDevPluginList)
			pluginAPI.POST("/get_oauth_schema", newcoze.GetOAuthSchemaAPI)
			pluginAPI.POST("/get_oauth_status", newcoze.GetOAuthStatus)
			pluginAPI.POST("/get_playground_plugin_list", newcoze.GetPlaygroundPluginList)
			pluginAPI.POST("/get_plugin_apis", newcoze.GetPluginAPIs)
			pluginAPI.POST("/get_plugin_info", newcoze.GetPluginInfo)
			pluginAPI.POST("/get_plugin_next_version", newcoze.GetPluginNextVersion)
			pluginAPI.POST("/get_queried_oauth_plugins", newcoze.GetQueriedOAuthPluginList)
			pluginAPI.POST("/get_updated_apis", newcoze.GetUpdatedAPIs)
			pluginAPI.POST("/get_user_authority", newcoze.GetUserAuthority)
			pluginAPI.POST("/publish_plugin", newcoze.PublishPlugin)
			pluginAPI.POST("/register", newcoze.RegisterPlugin)
			pluginAPI.POST("/register_plugin_meta", newcoze.RegisterPluginMeta)
			pluginAPI.POST("/revoke_auth_token", newcoze.RevokeAuthToken)
			pluginAPI.POST("/unlock_plugin_edit", newcoze.UnlockPluginEdit)
			pluginAPI.POST("/update", newcoze.UpdatePlugin)
			pluginAPI.POST("/update_api", newcoze.UpdateAPI)
			pluginAPI.POST("/update_plugin_meta", newcoze.UpdatePluginMeta)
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
			wf.POST("/list_publish_workflow", newcoze.ListPublishWorkflow)
			wf.POST("/list_spans", newcoze.ListRootSpans)
			wf.POST("/llm_fc_setting_detail", newcoze.GetLLMNodeFCSettingDetail)
			wf.POST("/llm_fc_setting_merged", newcoze.GetLLMNodeFCSettingsMerged)
			wf.POST("/nodeDebug", newcoze.WorkflowNodeDebugV2)
			wf.POST("/node_panel_search", newcoze.NodePanelSearch)
			wf.POST("/node_template_list", newcoze.NodeTemplateList)
			wf.POST("/node_type", newcoze.QueryWorkflowNodeTypes)
			wf.POST("/publish", newcoze.PublishWorkflow)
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
			wf.POST("/chat_flow_role/create", newcoze.CreateChatFlowRole)
			wf.POST("/chat_flow_role/delete", newcoze.DeleteChatFlowRole)
			wf.GET("/chat_flow_role/get", newcoze.GetChatFlowRole)
			wf.POST("/project_conversation/create", newcoze.CreateProjectConversationDef)
			wf.POST("/project_conversation/delete", newcoze.DeleteProjectConversationDef)
			wf.GET("/project_conversation/list", newcoze.ListProjectConversationDef)
			wf.POST("/project_conversation/update", newcoze.UpdateProjectConversationDef)
			wf.POST("/upload/auth_token", newcoze.GetWorkflowUploadAuthToken)
		}
	}

	// ---------------- Space-Bound OpenAPI (Authorization: Bearer ncz_...) ----------------
	openAPI := root.Group("/open_api", middleware.OpenapiAuthMW())
	{
		openAPI.POST("/knowledge/document/create", newcoze.CreateDocumentOpenAPI)
		openAPI.POST("/knowledge/document/list", newcoze.ListDocumentOpenAPI)
		openAPI.POST("/knowledge/document/update", newcoze.UpdateDocumentOpenAPI)
	}

	v1 := root.Group("/v1", middleware.OpenapiAuthMW())
	{
		// Workflows & Chatflows
		v1.GET("/workflow/get_run_history", newcoze.OpenAPIGetWorkflowRunHistory)
		v1.POST("/workflow/run", newcoze.OpenAPIRunFlow)
		v1.POST("/workflow/stream_resume", newcoze.OpenAPIStreamResumeFlow)
		v1.POST("/workflow/stream_run", newcoze.OpenAPIStreamRunFlow)
		v1.POST("/workflow/conversation/create", newcoze.OpenAPICreateConversation)
		v1.POST("/workflows/chat", newcoze.OpenAPIChatFlowRun)
		v1.GET("/workflows/:workflow_id", newcoze.OpenAPIGetWorkflowInfo)

		// Conversations (Chatflow-scoped, no bot_id/user_id)
		v1.GET("/conversations", newcoze.ListConversationsApi)
		v1.DELETE("/conversations/:conversation_id", newcoze.DeleteConversationApi)
		v1.PUT("/conversations/:conversation_id", newcoze.UpdateConversationApi)
		v1.POST("/conversations/:conversation_id/clear", newcoze.ClearConversationApi)
		v1.POST("/conversation/create", newcoze.CreateConversation)
		v1.GET("/conversation/retrieve", newcoze.RetrieveConversationApi)
		v1.POST("/conversation/message/list", newcoze.GetApiMessageList)

		// Knowledge Datasets
		v1.GET("/datasets", newcoze.ListDatasetOpenAPI)
		v1.POST("/datasets", newcoze.CreateDatasetOpenAPI)
		v1.PUT("/datasets/:dataset_id", newcoze.UpdateDatasetOpenAPI)
		v1.DELETE("/datasets/:dataset_id", newcoze.DeleteDatasetOpenAPI)
		v1.GET("/datasets/:dataset_id/images", newcoze.ListPhotoDocumentOpenAPI)
		v1.POST("/datasets/:dataset_id/process", newcoze.GetDocumentProgressOpenAPI)

		// Files
		v1.POST("/files/upload", newcoze.UploadFileOpen)
	}
}
