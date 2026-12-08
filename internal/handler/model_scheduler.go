package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Tencent/WeKnora/internal/schedulergateway"
	"github.com/gin-gonic/gin"
)

// ListSchedulerModels exposes only model IDs, never the app binding credential.
// The current Scheduler supports /v1/models for ordinary model selectors.
func (h *ModelHandler) ListSchedulerModels(c *gin.Context) {
	if schedulergateway.Backend() != "scheduler" {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": []string{}, "enabled": false})
		return
	}
	baseURL := schedulergateway.CatalogGateway()
	client := schedulergateway.Client("", baseURL, "", &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "Invalid V-Scheduler gateway URL"})
		return
	}
	response, err := client.Do(request)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "V-Scheduler model discovery unavailable; check the gateway binding"})
		return
	}
	defer response.Body.Close()
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&catalog) != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": "V-Scheduler model discovery failed"})
		return
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, model := range catalog.Data {
		if model.ID != "" && !seen[model.ID] {
			ids = append(ids, model.ID)
			seen[model.ID] = true
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": ids, "enabled": true, "base_url": baseURL})
}

// SyncSchedulerModels reconciles built-in V-Scheduler model rows against the
// live /v1/models catalog so newly downloaded models become active immediately
// and missing models are marked unavailable without deleting historical rows.
func (h *ModelHandler) SyncSchedulerModels(c *gin.Context) {
	if schedulergateway.Backend() != "scheduler" {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"enabled": false,
			"data":    schedulergateway.SyncResult{},
		})
		return
	}
	reconciler := schedulergateway.DefaultReconciler()
	if reconciler == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"enabled": true,
			"data":    schedulergateway.SyncResult{},
		})
		return
	}
	result, err := reconciler.SyncNow(c.Request.Context())
	if err != nil {
		if translated, ok := schedulergateway.TranslateError(err, "", ""); ok {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"success":    false,
				"message":    translated.MessageZh,
				"error_code": translated.Code,
				"raw_error":  translated.RawError,
			})
			return
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"success":   false,
			"message":   "无法连接 V-Scheduler 模型目录，请检查网关绑定与服务状态后重试。",
			"raw_error": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"enabled": true,
		"data":    result,
	})
}
