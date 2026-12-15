package handler

import (
	"mime/multipart"
	"net/http"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/utils"
	"github.com/gin-gonic/gin"
)

func (h *KnowledgeHandler) VoiceTranscript(c *gin.Context) {
	kb, id, tenant, _, err := h.validateKnowledgeBaseWriteAccessWithKBID(c, c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	if kb.IsTemporary || kb.VNoteRootID != "" || (kb.Type != "" && kb.Type != "document") {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	ctx := types.WithExecutionTenant(c.Request.Context(), tenant)
	record := c.Param("record")
	var file *multipart.FileHeader
	var captions, expected string
	retry := false
	if c.Request.Method == http.MethodPost {
		maxSize := utils.GetMaxFileSizeMB() * 1024 * 1024
		limitUploadBody(c, maxSize+(8<<20))
		record = c.PostForm("record")
		retry = c.PostForm("retry") == "true"
		if !retry {
			file, err = c.FormFile("file")
			if isRequestBodyTooLarge(err) || (file != nil && file.Size > maxSize) {
				c.AbortWithStatus(http.StatusRequestEntityTooLarge)
				return
			}
			if err != nil || file == nil {
				c.AbortWithStatus(http.StatusBadRequest)
				return
			}
			captions = c.PostForm("captions")
			expected = c.PostForm("expected")
		}
	}
	k, action, err := h.kgService.VoiceTranscript(ctx, id, record, file, captions, expected, retry)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Header("Cache-Control", "no-store")
	result := gin.H{"action": action}
	if k != nil {
		result["id"] = k.ID
		result["version"] = k.GetMetadata()["voice_version"]
		result["status"] = k.ParseStatus
		result["ready"] = k.EnableStatus == "enabled" && (k.ParseStatus == types.ParseStatusCompleted || k.ParseStatus == types.ParseStatusFinalizing)
	}
	c.JSON(http.StatusOK, result)
}
