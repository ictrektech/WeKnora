package repository

import (
	"context"
	"slices"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// Restrict rows before paging, counts and joins. Internal durable jobs use a
// separate context and supply tenant IDs explicitly.
func (r *smartArchiveRepository) scoped(ctx context.Context, tenant uint64, kind string) *gorm.DB {
	db := r.db.WithContext(ctx)
	s := types.CurrentArchiveScope(ctx)
	if s == nil {
		return db
	}
	docs := func(col string) *gorm.DB {
		return r.db.WithContext(ctx).Table("archive_documents").Select(col).Where("tenant_id = ? AND folder_id IN ?", tenant, s.Allowed)
	}
	switch kind {
	case "batch":
		return db.Where("user_id = ?", s.Actor)
	case "document":
		return db.Where("archive_documents.folder_id IN ?", s.Allowed)
	case "customer":
		return db.Where("id IN (?)", docs("customer_id"))
	case "link":
		return db.Where("from_document_id IN (?) AND to_document_id IN (?)", docs("id"), docs("id"))
	case "notification":
		return db.Where("reminder_id IN (?)", r.db.WithContext(ctx).Table("archive_reminders").Select("id").Where("tenant_id = ? AND document_id IN (?)", tenant, docs("id")))
	default:
		return db.Where("document_id IN (?)", docs("id"))
	}
}
func (r *smartArchiveRepository) ArchiveTemplates(ctx context.Context, tenant uint64) ([]types.ArchiveTemplate, error) {
	var rows []types.ArchiveTemplate
	err := r.db.WithContext(ctx).Where("tenant_id = ?", tenant).Order("version desc").Find(&rows).Error
	return rows, err
}

func (r *smartArchiveRepository) CanReceiveArchiveReminder(ctx context.Context, t uint64, id, actor string) bool {
	var doc types.ArchiveDocument
	if r.db.WithContext(ctx).Select("folder_id").Where("tenant_id = ? AND id = ? AND trashed_at IS NULL", t, id).First(&doc).Error != nil {
		return false
	}
	if doc.FolderID == "" {
		return true
	}
	var folders []types.ArchiveFolder
	if r.db.WithContext(ctx).Where("tenant_id = ?", t).Find(&folders).Error != nil {
		return false
	}
	return slices.Contains(types.VisibleArchiveFolders(folders, actor, false), doc.FolderID)
}

func (r *smartArchiveRepository) ArchiveFolder(ctx context.Context, t uint64, id string) (types.ArchiveFolder, error) {
	var row types.ArchiveFolder
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", t, id).First(&row).Error
	return row, err
}
func (r *smartArchiveRepository) ArchiveSource(ctx context.Context, t uint64, hash string) (string, error) {
	var doc types.ArchiveDocument
	err := r.db.WithContext(ctx).Select("file_path").Where("tenant_id = ? AND file_hash = ? AND trashed_at IS NULL", t, hash).First(&doc).Error
	return doc.FilePath, err
}
