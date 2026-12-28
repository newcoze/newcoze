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

package vo

// ResourceRefType mirrors crossdomain/workflow.ResourceRefType to avoid import cycles.
const (
	ResourceRefDatasourceConn  int16 = 1
	ResourceRefDatasourceTable int16 = 2
	ResourceRefKnowledge       int16 = 3
	ResourceRefMCPServer       int16 = 4
	ResourceRefMCPTool         int16 = 5
	ResourceRefModel           int16 = 6
	ResourceRefSubWorkflow     int16 = 7
	ResourceRefSkill           int16 = 8
	ResourceRefFileBox         int16 = 9
)

const (
	ResourceRefStageDraft     int16 = 1
	ResourceRefStagePublished int16 = 2
)

// ReferencingWorkflow describes a workflow referencing a resource across draft/published stages.
type ReferencingWorkflow struct {
	WorkflowID   int64    `json:"workflow_id,string"`
	WorkflowName string   `json:"workflow_name"`
	SpaceID      int64    `json:"space_id,string"`
	Stages       []string `json:"stages"` // ["draft"], ["published"], or ["draft", "published"]
}
