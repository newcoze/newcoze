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

type EmbeddingProfileView struct {
	ProfileID    int64
	Provider     string
	Model        string
	Dim          int32
	ConfigJSON   string
	APIKeyMasked string
	HasAPIKey    bool
	IsDefault    bool
	CreatedAt    int64
}

type SaveEmbeddingProfileDomainRequest struct {
	Provider   string
	Model      string
	Dim        int32
	ConfigJSON string
	APIKey     string
	IsDefault  bool
	CreatorID  int64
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
