package container

import (
	"context"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

// recoverPendingSmartArchiveImports re-arms durable archive import items only
// after the task handlers have been registered. It is intentionally
// best-effort: a Redis/SQLite outage must not prevent the HTTP server from
// starting, and the next restart/compensation pass can retry the wake-up.
func recoverPendingSmartArchiveImports(svc interfaces.SmartArchiveService) {
	if svc == nil {
		return
	}
	if err := svc.RecoverPendingImports(context.Background()); err != nil {
		logger.Warnf(context.Background(), "[SmartArchive] pending import recovery failed: %v", err)
	}
}

// recoverPendingSmartArchiveMirrors re-arms pending work and schedules a
// wake-up at the lease deadline for in-flight work. The archive row is the
// durable queue.
func recoverPendingSmartArchiveMirrors(svc interfaces.SmartArchiveService) {
	if svc == nil {
		return
	}
	if err := svc.RecoverPendingMirrors(context.Background()); err != nil {
		logger.Warnf(context.Background(), "[SmartArchive] pending mirror recovery failed: %v", err)
	}
}

// Snapshot the effective legacy flag once, including deployment defaults.
// The conditional update never overwrites an administrator's later choice.
func initializeArchiveAccess(db *gorm.DB) error {
	var rows []types.Tenant
	if err := db.Select("id", "legal_workspace_config").Where("archive_enabled IS NULL").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := db.Model(&types.Tenant{}).Where("id = ? AND archive_enabled IS NULL", row.ID).UpdateColumn("archive_enabled", row.LegalWorkspaceConfig.IsEnabled()).Error; err != nil {
			return err
		}
	}
	return nil
}
