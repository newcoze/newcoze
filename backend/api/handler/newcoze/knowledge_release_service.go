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
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	dataset "github.com/newcoze/newcoze/backend/api/model/data/knowledge"
	application "github.com/newcoze/newcoze/backend/application/knowledge"
)

// CreateRelease .
func CreateRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.CreateReleaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.CreateRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// RetryRelease .
func RetryRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.ReleaseIDRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.RetryRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// ForcePassRelease .
func ForcePassRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.ForcePassReleaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.ForcePassRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// CancelRelease .
func CancelRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.ReleaseIDRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.CancelRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// ListRelease .
func ListRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.ListReleaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.ListRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// GetReleaseDetail .
func GetReleaseDetail(ctx context.Context, c *app.RequestContext) {
	var req dataset.ReleaseIDRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.GetReleaseDetail(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// RevokeRelease .
func RevokeRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.RevokeReleaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.RevokeRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// PurgeRelease .
func PurgeRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.PurgeReleaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.PurgeRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// SetLatestRelease .
func SetLatestRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.ReleaseIDRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.SetLatestRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// DiffRelease .
func DiffRelease(ctx context.Context, c *app.RequestContext) {
	var req dataset.DiffReleaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.DiffRelease(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// ListReleaseSlices .
func ListReleaseSlices(ctx context.Context, c *app.RequestContext) {
	var req dataset.ListReleaseSlicesRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.ListReleaseSlices(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// ListKnowledgeDependents .
func ListKnowledgeDependents(ctx context.Context, c *app.RequestContext) {
	var req dataset.ListDependentsRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.ListKnowledgeDependents(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// TestRetrieve .
func TestRetrieve(ctx context.Context, c *app.RequestContext) {
	var req dataset.RetrieveTestRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.TestRetrieve(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// ListEmbeddingProfiles .
func ListEmbeddingProfiles(ctx context.Context, c *app.RequestContext) {
	var req dataset.ListEmbeddingProfilesRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.ListEmbeddingProfiles(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// SaveEmbeddingProfile .
func SaveEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	var req dataset.SaveEmbeddingProfileRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.SaveEmbeddingProfile(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// SwitchKnowledgeEmbeddingProfile .
func SwitchKnowledgeEmbeddingProfile(ctx context.Context, c *app.RequestContext) {
	var req dataset.SwitchEmbeddingProfileRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.SwitchKnowledgeEmbeddingProfile(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// ListEvalCases .
func ListEvalCases(ctx context.Context, c *app.RequestContext) {
	var req dataset.ListEvalCasesRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.ListEvalCases(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// CreateEvalCase .
func CreateEvalCase(ctx context.Context, c *app.RequestContext) {
	var req dataset.CreateEvalCaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.CreateEvalCase(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// UpdateEvalCase .
func UpdateEvalCase(ctx context.Context, c *app.RequestContext) {
	var req dataset.UpdateEvalCaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.UpdateEvalCase(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}

// DeleteEvalCase .
func DeleteEvalCase(ctx context.Context, c *app.RequestContext) {
	var req dataset.DeleteEvalCaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		c.String(consts.StatusBadRequest, err.Error())
		return
	}
	resp, err := application.KnowledgeSVC.DeleteEvalCase(ctx, &req)
	if err != nil {
		internalServerErrorResponse(ctx, c, err)
		return
	}
	c.JSON(consts.StatusOK, resp)
}
