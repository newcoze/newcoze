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

package consts

import "time"

const (
	FileUploadComponentTypeImagex  = "imagex"
	FileUploadComponentTypeStorage = "storage"

	HostKeyInCtx          = "HOST_KEY_IN_CTX"
	RequestSchemeKeyInCtx = "REQUEST_SCHEME_IN_CTX"

	RMQTopicApp              = "newcoze_search_app"
	RMQTopicResource         = "newcoze_search_resource"
	RMQTopicKnowledge        = "newcoze_knowledge"
	RMQConsumeGroupResource  = "cg_search_resource"
	RMQConsumeGroupApp       = "cg_search_app"
	RMQConsumeGroupKnowledge = "cg_knowledge"

	NewcozeConnectorID   = int64(10000010)
	WebSDKConnectorID = int64(999)
	APIConnectorID    = int64(1024)

	SessionDataKeyInCtx = "session_data_key_in_ctx"
	OpenapiAuthKeyInCtx = "openapi_auth_key_in_ctx"

	UseSSL      = "USE_SSL"
	TLSCertFile = "TLS_CERT_FILE"
	TLSKeyFile  = "TLS_KEY_FILE"
)

const (
	CtxLogIDKey = "log-id"
)

const (
	SessionMaxAgeSecond    = 30 * 24 * 60 * 60
	DefaultSessionDuration = SessionMaxAgeSecond * time.Second
)

const (
	DefaultUserIcon     = "default_icon/user_default_icon.png"
	DefaultAgentIcon    = "default_icon/default_agent_icon.png"
	DefaultPluginIcon   = "default_icon/plugin_default_icon.png"
	DefaultDatabaseIcon = "default_icon/default_database_icon.png"
	DefaultDatasetIcon  = "default_icon/default_dataset_icon.png"
	DefaultPromptIcon   = "default_icon/default_prompt_icon.png"
	DefaultWorkflowIcon = "default_icon/default_workflow_icon.png"
	DefaultTeamIcon     = "default_icon/team_default_icon.png"
)

const (
	TemplateSpaceID = int64(999999) // special space id for template
)

const (
	ApplyUploadActionURI = "/api/common/upload/apply_upload_action"
	UploadURI            = "/api/common/upload"
)

const (
	BaseConfigNameSpace  = "kv_config_ns"
	KnowledgeConfigSpace = "kv_knowledge_ns"
	ModelConfigSpace     = "kv_model_ns"
)
