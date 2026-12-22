package handler

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func archiveResult(c *gin.Context, v any) { c.JSON(200, gin.H{"success": true, "data": v}) }
func archiveStop(c *gin.Context, code int, msg string) {
	c.AbortWithStatusJSON(code, gin.H{"success": false, "message": msg})
}
func (h *SmartArchiveHandler) enabled(c *gin.Context, t uint64) (bool, error) {
	var row types.Tenant
	err := h.db.WithContext(c.Request.Context()).Select("archive_enabled").Where("id = ?", t).First(&row).Error
	return row.ArchiveEnabled != nil && *row.ArchiveEnabled, err
}
func (h *SmartArchiveHandler) Access(c *gin.Context) {
	_, t, ok := archiveContext(c)
	if !ok {
		return
	}
	if c.Request.Method == "PUT" {
		var v struct {
			Enabled *bool `json:"enabled"`
		}
		if c.ShouldBindJSON(&v) != nil || v.Enabled == nil {
			archiveStop(c, 400, "enabled required")
			return
		}
		if err := h.db.WithContext(c.Request.Context()).Model(&types.Tenant{}).Where("id = ?", t).UpdateColumn("archive_enabled", *v.Enabled).Error; err != nil {
			archiveError(c, err)
			return
		}
	}
	enabled, err := h.enabled(c, t)
	if err != nil {
		archiveError(c, err)
		return
	}
	archiveResult(c, gin.H{"enabled": enabled})
}
func (h *SmartArchiveHandler) Authorize(c *gin.Context) {
	u, t, ok := archiveContext(c)
	if !ok {
		c.Abort()
		return
	}
	on, err := h.enabled(c, t)
	if err != nil || !on {
		archiveStop(c, 403, "archive unavailable")
		return
	}
	var rows []types.ArchiveFolder
	db := h.db.WithContext(c.Request.Context())
	if err = db.Where("tenant_id = ?", t).Find(&rows).Error; err != nil {
		archiveStop(c, 503, "archive unavailable")
		return
	}
	path := c.FullPath()
	write := c.Request.Method != "GET" && !strings.HasSuffix(path, "/search") && !strings.HasSuffix(path, "/assistant")
	a := &types.ArchiveScope{Actor: u, Allowed: types.VisibleArchiveFolders(rows, u, write), Folder: c.Query("folder_id"), Template: c.Query("template_id")}
	if !slices.Contains(a.Allowed, a.Folder) {
		archiveStop(c, 403, "folder unavailable")
		return
	}
	if a.Template != "" {
		var n int64
		if db.Model(&types.ArchiveTemplate{}).Where("tenant_id = ? AND id = ?", t, a.Template).Count(&n).Error != nil || n != 1 {
			archiveStop(c, 400, "unknown template")
			return
		}
	}
	for _, f := range rows {
		if slices.Contains(a.Allowed, f.ID) {
			a.Folders = append(a.Folders, f)
		}
	}
	c.Request = c.Request.WithContext(types.WithArchiveScope(c.Request.Context(), a))
	c.Next()
}
func (h *SmartArchiveHandler) Workspace(c *gin.Context) {
	_, t, ok := archiveContext(c)
	if !ok {
		return
	}
	a := types.CurrentArchiveScope(c.Request.Context())
	var templates []types.ArchiveTemplate
	if err := h.db.WithContext(c.Request.Context()).Where("tenant_id = ?", t).Order("name,version DESC").Find(&templates).Error; err != nil {
		archiveError(c, err)
		return
	}
	archiveResult(c, gin.H{"folders": a.Folders, "templates": templates, "editable": types.VisibleArchiveFolders(a.Folders, a.Actor, true)})
}
func (h *SmartArchiveHandler) Folder(c *gin.Context) {
	u, t, ok := archiveContext(c)
	if !ok {
		return
	}
	a := types.CurrentArchiveScope(c.Request.Context())
	var f types.ArchiveFolder
	id := c.Param("id")
	if c.ShouldBindJSON(&f) != nil || strings.TrimSpace(f.Name) == "" || strings.ContainsAny(f.Name, "/\\") || f.Name == ".." || (id == "" && !slices.Contains(a.Allowed, f.ParentID)) {
		archiveStop(c, 400, "invalid folder")
		return
	}
	if f.Members == "" {
		f.Members = "{}"
	}
	var grants map[string]string
	if json.Unmarshal([]byte(f.Members), &grants) != nil || grants == nil {
		archiveStop(c, 400, "invalid permissions")
		return
	}
	for id, v := range grants {
		if id == "" || v != "view" && v != "edit" {
			archiveStop(c, 400, "invalid member role")
			return
		}
	}
	f.ID = uuid.NewString()
	f.TenantID = t
	f.CreatedBy = u
	db := h.db.WithContext(c.Request.Context())
	if id != "" {
		if !slices.Contains(a.Allowed, id) {
			archiveStop(c, 403, "folder unavailable")
			return
		}
		if err := db.Model(&types.ArchiveFolder{}).Where("tenant_id = ? AND id = ?", t, id).Updates(map[string]any{"name": f.Name, "members": f.Members}).Error; err != nil {
			archiveStop(c, 409, "folder conflict")
			return
		}
		f.ID = id
	} else if db.Create(&f).Error != nil {
		archiveStop(c, 409, "folder conflict")
		return
	}
	archiveResult(c, f)
}
func (h *SmartArchiveHandler) Template(c *gin.Context) {
	_, t, ok := archiveContext(c)
	if !ok {
		return
	}
	var v types.ArchiveTemplate
	var def types.ArchiveDefinition
	if c.ShouldBindJSON(&v) != nil || strings.TrimSpace(v.Name) == "" || json.Unmarshal([]byte(v.Definition), &def) != nil || len(def.Fields) == 0 {
		archiveStop(c, 400, "invalid template")
		return
	}
	seen := map[string]bool{}
	for _, field := range def.Fields {
		_, err := regexp.Compile(field.Pattern)
		if field.Name == "" || seen[field.Name] || err != nil || field.Days != nil && (*field.Days < 0 || *field.Days > 3650) {
			archiveStop(c, 400, "invalid field")
			return
		}
		seen[field.Name] = true
	}
	db := h.db.WithContext(c.Request.Context())
	v.TenantID = t
	v.ID = uuid.NewString()
	if err := db.Model(&types.ArchiveTemplate{}).Select("coalesce(max(version),0)+1").Where("tenant_id = ? AND name = ?", t, v.Name).Scan(&v.Version).Error; err != nil {
		archiveError(c, err)
		return
	}
	if db.Create(&v).Error != nil {
		archiveStop(c, 409, "template version conflict")
		return
	}
	archiveResult(c, v)
}
func (h *SmartArchiveHandler) History(c *gin.Context) {
	_, t, ok := archiveContext(c)
	if !ok {
		return
	}
	doc, err := h.service.GetDocument(c.Request.Context(), t, c.Param("id"))
	if err != nil {
		archiveError(c, err)
		return
	}
	var changes []types.ArchiveChange
	if err = h.db.WithContext(c.Request.Context()).Where("tenant_id = ? AND document_id = ?", t, doc.ID).Order("created_at DESC").Find(&changes).Error; err != nil {
		archiveError(c, err)
		return
	}
	archiveResult(c, gin.H{"changes": changes, "text": doc.ExtractedText})
}
func (h *SmartArchiveHandler) Metadata(c *gin.Context) {
	u, t, ok := archiveContext(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	doc, err := h.service.GetDocument(ctx, t, c.Param("id"))
	if err != nil {
		archiveError(c, err)
		return
	}
	var v struct {
		Tags     *string `json:"tags"`
		Status   *string `json:"status"`
		Review   bool    `json:"review"`
		Close    bool    `json:"close"`
		Link     string  `json:"link"`
		Reject   bool    `json:"reject"`
		Template *string `json:"template_id"`
	}
	if c.ShouldBindJSON(&v) != nil {
		archiveStop(c, 400, "invalid metadata")
		return
	}
	values := map[string]any{}
	if v.Tags != nil {
		values["tags"] = *v.Tags
	}
	if v.Status != nil {
		values["business_status"] = *v.Status
	}
	if v.Review && doc.ExtractionStatus == types.ArchiveExtractionReview {
		values["extraction_status"] = types.ArchiveExtractionCompleted
		values["error_message"] = ""
	}
	if v.Template != nil {
		if *v.Template != "" {
			var template types.ArchiveTemplate
			if h.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", t, *v.Template).First(&template).Error != nil {
				archiveStop(c, 400, "invalid template")
				return
			}
		}
		values["template_id"] = *v.Template
	}
	if v.Link != "" {
		if _, err = h.service.GetDocument(ctx, t, v.Link); err != nil || v.Link == doc.ID {
			archiveStop(c, 400, "invalid link")
			return
		}
	}
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(values) > 0 {
			if err := tx.Model(&types.ArchiveDocument{}).Where("tenant_id = ? AND id = ?", t, doc.ID).Updates(values).Error; err != nil {
				return err
			}
		}
		if v.Review {
			if err := tx.Model(&types.ArchiveReminderCandidate{}).Where("tenant_id = ? AND document_id = ? AND status = ?", t, doc.ID, types.ArchiveReminderCandidatePending).Update("needs_review", false).Error; err != nil {
				return err
			}
		}
		if v.Close {
			if err := tx.Model(&types.ArchiveReminder{}).Where("tenant_id = ? AND document_id = ? AND status IN ?", t, doc.ID, []string{"active", "snoozed"}).Update("status", types.ArchiveReminderHandled).Error; err != nil {
				return err
			}
			if err := tx.Model(&types.ArchiveReminderCandidate{}).Where("tenant_id = ? AND document_id = ? AND status = ?", t, doc.ID, "pending").Update("status", types.ArchiveReminderCandidateIgnored).Error; err != nil {
				return err
			}
		}
		if v.Link != "" {
			var link types.ArchiveDocumentLink
			err := tx.Where("tenant_id = ? AND ((from_document_id = ? AND to_document_id = ?) OR (from_document_id = ? AND to_document_id = ?))", t, doc.ID, v.Link, v.Link, doc.ID).First(&link).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				link = types.ArchiveDocumentLink{TenantID: t, FromDocumentID: doc.ID, ToDocumentID: v.Link, Relation: "manual"}
			} else if err != nil {
				return err
			}
			link.LinkStatus = types.ArchiveLinkConfirmed
			if v.Reject {
				link.LinkStatus = types.ArchiveLinkRejected
			}
			if err = tx.Save(&link).Error; err != nil {
				return err
			}
		}
		detail, _ := json.Marshal(v)
		return tx.Create(&types.ArchiveChange{ID: uuid.NewString(), TenantID: t, Actor: u, DocumentID: doc.ID, Detail: string(detail)}).Error
	})
	if err != nil {
		archiveError(c, err)
		return
	}
	archiveResult(c, values)
}

func (h *SmartArchiveHandler) Ask(c *gin.Context) {
	_, t, ok := archiveContext(c)
	if !ok {
		return
	}
	var input struct {
		Mode     string   `json:"mode"`
		Question string   `json:"question"`
		IDs      []string `json:"ids"`
	}
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Question) == "" || len(input.IDs) > 500 || len(input.Question) > 100000 {
		archiveStop(c, 400, "invalid question or selection")
		return
	}
	ctx := c.Request.Context()
	var docs []*types.ArchiveDocument
	for _, id := range input.IDs {
		doc, err := h.service.GetDocument(ctx, t, id)
		if err != nil || doc.TrashedAt != nil {
			archiveStop(c, 404, "source unavailable")
			return
		}
		docs = append(docs, doc)
	}
	answer, err := h.service.ArchiveAnswer(ctx, t, input.Mode, input.Question, docs)
	if err != nil {
		archiveError(c, err)
		return
	}
	// Recheck live grants after a potentially long model call.
	on, checkErr := h.enabled(c, t)
	var folders []types.ArchiveFolder
	if checkErr != nil || !on || h.db.WithContext(ctx).Where("tenant_id = ?", t).Find(&folders).Error != nil {
		archiveStop(c, 403, "archive unavailable")
		return
	}
	allowed := types.VisibleArchiveFolders(folders, types.CurrentArchiveScope(ctx).Actor, false)
	for _, doc := range docs {
		if !slices.Contains(allowed, doc.FolderID) {
			archiveStop(c, 403, "source unavailable")
			return
		}
	}
	archiveResult(c, gin.H{"answer": answer, "ids": input.IDs})
}

func (h *SmartArchiveHandler) MirrorAccess(c *gin.Context) {
	ctx := c.Request.Context()
	if types.ArchiveMirrorCheck(ctx) == nil {
		caller := types.CallerFromContext(ctx)
		db := h.db.WithContext(ctx)
		check := func(kb *types.KnowledgeBase) bool {
			if caller.TenantID != kb.TenantID || caller.UserID == "" {
				return false
			}
			var tenant types.Tenant
			if db.Select("archive_enabled").Where("id = ?", caller.TenantID).First(&tenant).Error != nil || tenant.ArchiveEnabled == nil || !*tenant.ArchiveEnabled {
				return false
			}
			if !strings.HasPrefix(kb.Description, types.ManagedSmartArchiveKnowledgeBaseMarker+" folder/") {
				var n int64
				return db.Model(&types.ArchiveSettings{}).Where("tenant_id = ? AND managed_knowledge_base_id = ?", caller.TenantID, kb.ID).Count(&n).Error == nil && n == 1
			}
			var rows []types.ArchiveFolder
			if db.Where("tenant_id = ?", caller.TenantID).Find(&rows).Error != nil {
				return false
			}
			return slices.Contains(types.VisibleArchiveFolders(rows, caller.UserID, false), kb.ID)
		}
		c.Request = c.Request.WithContext(types.WithArchiveMirrorCheck(ctx, check))
	}
	c.Next()
}

func (h *SmartArchiveHandler) Sample(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		archiveStop(c, 400, "file required")
		return
	}
	body, err := file.Open()
	if err != nil {
		archiveError(c, err)
		return
	}
	defer body.Close()
	text, err := h.service.ArchiveSample(c.Request.Context(), file.Filename, file.Header.Get("Content-Type"), body)
	if err != nil {
		archiveError(c, err)
		return
	}
	archiveResult(c, gin.H{"text": text})
}
