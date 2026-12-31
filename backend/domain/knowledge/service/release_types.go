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

package service

type GateMetricsView struct {
	HitRate float64 `json:"hit_rate"`
	MRR     float64 `json:"mrr"`
	Recall  float64 `json:"recall"`
}

type GateThresholdsView struct {
	MaxHitRateDrop float64 `json:"max_hit_rate_drop"`
	MaxMrrDrop     float64 `json:"max_mrr_drop"`
}

type GateResultView struct {
	Status            string              `json:"status"`
	Mode              string              `json:"mode"`
	TopK              int32               `json:"top_k"`
	CasesTotal        int32               `json:"cases_total"`
	BaselineReleaseID int64               `json:"baseline_release_id"`
	Candidate         *GateMetricsView    `json:"candidate,omitempty"`
	Baseline          *GateMetricsView    `json:"baseline,omitempty"`
	HitDrop           float64             `json:"hit_drop"`
	MrrDrop           float64             `json:"mrr_drop"`
	Thresholds        *GateThresholdsView `json:"thresholds,omitempty"`
	ForceReason       string              `json:"force_reason,omitempty"`
	EvaluatedAt       int64               `json:"evaluated_at"`
	Reason            string              `json:"reason,omitempty"`
	EffectiveTopK     int32               `json:"effective_top_k,omitempty"`
	IrrelevantCases   int32               `json:"irrelevant_cases,omitempty"`
}

type ReleaseView struct {
	ReleaseID          int64
	DatasetID          int64
	Version            string
	Status             int32
	Stage              int32
	ManifestHash       string
	DocCount           int32
	SliceCount         int32
	SourceDraftRev     int64
	BaselineReleaseID  int64
	EmbeddingProfileID int64
	EmbeddingDim       int32
	DataCopied         bool
	IndexesReady       bool
	GateResult         *GateResultView
	ForceGate          bool
	ForceReason        string
	LastError          string
	CreatorID          int64
	CreatedAt          int64
	PublishedAt        int64
	RevokedAt          int64
	RevokedReason      string
	PurgedAt           int64
	IsLatest           bool
	InUseCount         int64
}

type CreateReleaseDomainRequest struct {
	KnowledgeID int64
	Version     string
	ForceGate   bool
	ForceReason string
	CreatorID   int64
}

type CreateReleaseDomainResponse struct {
	ReleaseID int64
	Version   string
	Status    int32
}

type DiffSummaryView struct {
	AddedCount      int32
	ModifiedCount   int32
	DeletedCount    int32
	DocAddedCount   int32
	DocDeletedCount int32
}

type SliceDiffView struct {
	SliceID      int64
	DocumentID   int64
	DocumentName string
	ChangeType   int32
	OldContent   string
	NewContent   string
}

type DiffReleaseDomainRequest struct {
	KnowledgeID     int64
	BaseReleaseID   int64
	TargetReleaseID int64
	ChangeType      int32
	Page            int32
	Size            int32
}

type DiffReleaseDomainResponse struct {
	Summary DiffSummaryView
	Changes []*SliceDiffView
	Total   int64
}

type ListReleaseSlicesDomainRequest struct {
	KnowledgeID int64
	ReleaseID   int64
	DocumentID  int64
	Keyword     string
	Page        int32
	Size        int32
}

type ReleaseSliceView struct {
	SliceID        int64
	DocumentID     int64
	DocumentName   string
	Content        string
	ContextContent string
	CharCount      int64
	BlockType      string
}

type ListDependentsDomainRequest struct {
	KnowledgeID int64
	ReleaseID   int64
	Page        int32
	Size        int32
}

type DependentView struct {
	WorkflowID      int64
	WorkflowVersion string
	WorkflowName    string
	ResourceVersion string
	ReleaseID       int64
	ManifestHash    string
}

type EmbeddingProfileRefSummary struct {
	KnowledgeCount       int64 `json:"knowledge_count"`
	ActiveReleaseCount   int64 `json:"active_release_count"`
	BuildingReleaseCount int64 `json:"building_release_count"`
	RevokedReleaseCount  int64 `json:"revoked_release_count"`
}

func (s EmbeddingProfileRefSummary) Total() int64 {
	return s.KnowledgeCount + s.ActiveReleaseCount + s.BuildingReleaseCount + s.RevokedReleaseCount
}

type EmbeddingProfileAdminView struct {
	ProfileID            int64                   `json:"profile_id,string"`
	Name                 string                  `json:"name"`
	Provider             string                  `json:"provider"`
	Model                string                  `json:"model"`
	Dim                  int32                   `json:"dim"`
	Config               *EmbeddingProfileConfig `json:"config"`
	APIKeyMasked         string                  `json:"api_key_masked"`
	HasAPIKey            bool                    `json:"has_api_key"`
	IsDefault            bool                    `json:"is_default"`
	CreatedAt            int64                   `json:"created_at"`
	UpdatedAt            int64                   `json:"updated_at"`
	KnowledgeCount       int64                   `json:"knowledge_count"`
	ActiveReleaseCount   int64                   `json:"active_release_count"`
	BuildingReleaseCount int64                   `json:"building_release_count"`
	RevokedReleaseCount  int64                   `json:"revoked_release_count"`
}

type CreateEmbeddingProfileRequest struct {
	Name      string
	Provider  string
	Model     string
	Dim       int32
	Config    *EmbeddingProfileConfig
	APIKey    string
	IsDefault bool
	SkipTest  bool
	CreatorID int64
}

type UpdateEmbeddingProfileRequest struct {
	ProfileID   int64
	Name        string
	Provider    string
	Model       string
	Dim         int32
	Config      *EmbeddingProfileConfig
	APIKey      string
	ClearAPIKey bool
	IsDefault   bool
	Force       bool
}

type DeleteEmbeddingProfileRequest struct {
	ProfileID     int64
	Force         bool
	NextDefaultID int64
}

type TestEmbeddingProfileRequest struct {
	ProfileID int64
	Provider  string
	Model     string
	Dim       int32
	Config    *EmbeddingProfileConfig
	APIKey    string
}

type TestEmbeddingProfileResult struct {
	OK        bool   `json:"ok"`
	ActualDim int32  `json:"actual_dim"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type EmbeddingProfileRefRelease struct {
	ReleaseID  int64  `json:"release_id,string"`
	Version    string `json:"version"`
	Status     int32  `json:"status"`
	IsLatest   bool   `json:"is_latest"`
	InUseCount int64  `json:"in_use_count"`
}

type EmbeddingProfileRefKnowledge struct {
	SpaceID          int64                        `json:"space_id,string"`
	SpaceName        string                       `json:"space_name"`
	KnowledgeID      int64                        `json:"knowledge_id,string"`
	KnowledgeName    string                       `json:"knowledge_name"`
	DraftBound       bool                         `json:"draft_bound"`
	Releases         []EmbeddingProfileRefRelease `json:"releases"`
	WorkflowDepCount int64                        `json:"workflow_dep_count"`
}

type EmbeddingProfileReferencesResult struct {
	Summary EmbeddingProfileRefSummary     `json:"summary"`
	Items   []EmbeddingProfileRefKnowledge `json:"items"`
}

// EmbeddingProfileConflictError is returned when an edit or delete impacts existing
// references (or removes the last/default profile) and Force was not explicitly confirmed.
type EmbeddingProfileConflictError struct {
	Reason        string                     `json:"reason"`
	Message       string                     `json:"message"`
	Summary       EmbeddingProfileRefSummary `json:"summary"`
	IsDefault     bool                       `json:"is_default"`
	IsLastProfile bool                       `json:"is_last_profile"`
}

func (e *EmbeddingProfileConflictError) Error() string {
	return e.Message
}

type EvalCaseView struct {
	CaseID              int64
	KnowledgeID         int64
	Query               string
	ExpectedDocumentIDs []string
	Enabled             bool
	UpdatedAt           int64
}

type EvalCaseDomainInput struct {
	KnowledgeID         int64
	Query               string
	ExpectedDocumentIDs []string
	Enabled             *bool
	CreatorID           int64
}

type UpdateEvalCaseDomainInput struct {
	CaseID              int64
	Query               *string
	ExpectedDocumentIDs *[]string
	Enabled             *bool
}
