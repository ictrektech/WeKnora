package handler

import (
	"net/http"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

func NewModelHandlerWithUsage(s interfaces.ModelService, d interfaces.UserModelDesensitizationRepository, store *repository.ModelUsageStore) *ModelHandler {
	h := NewModelHandler(s, d)
	h.usage = store
	return h
}

func (h *ModelHandler) usageSource(c *gin.Context) *types.Model {
	ctx := c.Request.Context()
	if !types.TenantRoleFromContext(ctx).HasPermission(types.TenantRoleAdmin) {
		c.Error(errors.NewForbiddenError("Workspace administrator required"))
		return nil
	}
	m, err := h.usage.Source(ctx, c.Param("id"))
	if err == nil && m == nil {
		c.Error(errors.NewNotFoundError("Model not found"))
		return nil
	}
	if err != nil {
		usageError(c, err)
		return nil
	}
	if !m.IsBuiltin && !canMutateModel(ctx, m) {
		c.Error(errors.NewForbiddenError("Cannot manage this model"))
		return nil
	}
	return m
}

func usageError(c *gin.Context, err error) {
	if appErr, ok := errors.IsAppError(err); ok {
		c.Error(appErr)
		return
	}
	logger.ErrorWithFields(c.Request.Context(), err, nil)
	c.Error(errors.NewInternalServerError("Model reference operation failed"))
}

func (h *ModelHandler) ModelUsages(c *gin.Context) {
	m := h.usageSource(c)
	if m == nil {
		return
	}
	d, err := h.usage.List(c.Request.Context(), m.ID)
	if err != nil {
		usageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": d})
}

func (h *ModelHandler) ReplaceModelUsages(c *gin.Context) {
	m := h.usageSource(c)
	if m == nil {
		return
	}
	var req repository.ModelReplacement
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewBadRequestError("Invalid replacement request"))
		return
	}
	if err := h.usage.Replace(c.Request.Context(), m.ID, req); err != nil {
		usageError(c, err)
		return
	}
	if req.DeleteSource {
		h.service.CancelModelDownload(c.Request.Context(), m.ID)
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
