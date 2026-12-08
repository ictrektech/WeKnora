package schedulergateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// FetchPublishedModels queries V-Scheduler's /v1/models using the bound
// application credential and returns the set of published model IDs.
func FetchPublishedModels(ctx context.Context) (map[string]struct{}, error) {
	baseURL := CatalogGateway()
	client := Client("", baseURL, "", &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("V-Scheduler /v1/models returned HTTP %d", resp.StatusCode)
	}
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&catalog); err != nil {
		return nil, fmt.Errorf("decode V-Scheduler /v1/models: %w", err)
	}
	published := make(map[string]struct{}, len(catalog.Data))
	for _, item := range catalog.Data {
		if id := strings.TrimSpace(item.ID); id != "" {
			published[id] = struct{}{}
		}
	}
	return published, nil
}

// IsSchedulerBuiltinModel identifies built-in YAML-managed rows backed by
// V-Scheduler so reconciliation only updates their readiness status and never
// touches user-created or manually overridden models.
func IsSchedulerBuiltinModel(m *types.Model) bool {
	if m == nil || !m.IsBuiltin || m.ManagedBy != types.BuiltinModelManagedBy {
		return false
	}
	if strings.HasPrefix(m.Name, "v-scheduler/") {
		return true
	}
	baseURL := strings.TrimRight(strings.TrimSpace(m.Parameters.BaseURL), "/")
	return trustedGateway(baseURL)
}

// SyncResult summarizes one reconciliation pass against V-Scheduler /v1/models.
type SyncResult struct {
	Checked     int      `json:"checked"`
	Activated   []string `json:"activated"`
	Unavailable []string `json:"unavailable"`
	Published   int      `json:"published"`
}

// ReconcileBuiltinModels queries V-Scheduler's published model list and
// updates each built-in V-Scheduler model's status to active (when published)
// or unavailable (when absent), without deleting any row so historical KBs
// referencing those model IDs remain intact.
func ReconcileBuiltinModels(
	ctx context.Context,
	db *gorm.DB,
	fetch func(context.Context) (map[string]struct{}, error),
) (SyncResult, error) {
	var result SyncResult
	if db == nil {
		return result, nil
	}
	if fetch == nil {
		fetch = FetchPublishedModels
	}
	published, err := fetch(ctx)
	if err != nil {
		return result, err
	}
	result.Published = len(published)

	var models []types.Model
	if err := db.WithContext(ctx).
		Where("is_builtin = ? AND managed_by = ?", true, types.BuiltinModelManagedBy).
		Find(&models).Error; err != nil {
		return result, err
	}

	now := time.Now()
	for i := range models {
		m := &models[i]
		if !IsSchedulerBuiltinModel(m) {
			continue
		}
		result.Checked++
		_, ready := published[m.Name]
		if ready {
			if m.Status != types.ModelStatusActive {
				if err := db.WithContext(ctx).Model(&types.Model{}).
					Where("id = ? AND managed_by = ?", m.ID, types.BuiltinModelManagedBy).
					Updates(map[string]any{
						"status":     types.ModelStatusActive,
						"updated_at": now,
					}).Error; err != nil {
					log.Printf("[scheduler-sync] WARN: activate %s failed: %v", m.ID, err)
					continue
				}
				result.Activated = append(result.Activated, m.ID)
			}
		} else {
			updates := map[string]any{}
			if m.Status != types.ModelStatusUnavailable {
				updates["status"] = types.ModelStatusUnavailable
			}
			if m.IsDefault {
				updates["is_default"] = false
			}
			if len(updates) > 0 {
				updates["updated_at"] = now
				if err := db.WithContext(ctx).Model(&types.Model{}).
					Where("id = ? AND managed_by = ?", m.ID, types.BuiltinModelManagedBy).
					Updates(updates).Error; err != nil {
					log.Printf("[scheduler-sync] WARN: mark unavailable %s failed: %v", m.ID, err)
					continue
				}
			}
			result.Unavailable = append(result.Unavailable, m.ID)
		}
	}
	return result, nil
}

// Reconciler coordinates startup, post-binding, and throttled on-demand
// reconciliation of built-in V-Scheduler models.
type Reconciler struct {
	db      *gorm.DB
	fetch   func(context.Context) (map[string]struct{}, error)
	minTTL  time.Duration
	mu      sync.Mutex
	lastRun time.Time
}

var (
	defaultReconcilerMu sync.RWMutex
	defaultReconciler   *Reconciler
)

// RegisterDefaultReconciler configures the process-wide reconciler used by
// startup, binding callbacks, and HTTP handlers.
func RegisterDefaultReconciler(db *gorm.DB) *Reconciler {
	r := &Reconciler{
		db:     db,
		fetch:  FetchPublishedModels,
		minTTL: 10 * time.Second,
	}
	defaultReconcilerMu.Lock()
	defaultReconciler = r
	defaultReconcilerMu.Unlock()
	return r
}

// DefaultReconciler returns the registered reconciler, or nil if unset.
func DefaultReconciler() *Reconciler {
	defaultReconcilerMu.RLock()
	defer defaultReconcilerMu.RUnlock()
	return defaultReconciler
}

// SyncNow forces an immediate reconciliation against V-Scheduler /v1/models.
func (r *Reconciler) SyncNow(ctx context.Context) (SyncResult, error) {
	if r == nil || r.db == nil {
		return SyncResult{}, nil
	}
	res, err := ReconcileBuiltinModels(ctx, r.db, r.fetch)
	r.mu.Lock()
	r.lastRun = time.Now()
	r.mu.Unlock()
	return res, err
}

// SyncIfStale runs reconciliation at most once per minTTL. Errors are ignored
// so read paths like ListModels stay responsive if V-Scheduler is temporarily
// unreachable.
func (r *Reconciler) SyncIfStale(ctx context.Context) {
	if r == nil || r.db == nil || Backend() != "scheduler" {
		return
	}
	r.mu.Lock()
	if !r.lastRun.IsZero() && time.Since(r.lastRun) < r.minTTL {
		r.mu.Unlock()
		return
	}
	r.lastRun = time.Now()
	r.mu.Unlock()

	syncCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if _, err := ReconcileBuiltinModels(syncCtx, r.db, r.fetch); err != nil {
		log.Printf("[scheduler-sync] background refresh skipped: %v", err)
	}
}

// StartStartupSync retries reconciliation a few times after startup so fresh
// installs or restarts where V-Scheduler is still warming up converge quickly.
func (r *Reconciler) StartStartupSync(ctx context.Context) {
	if r == nil || r.db == nil || Backend() != "scheduler" {
		return
	}
	go func() {
		delays := []time.Duration{0, 3 * time.Second, 8 * time.Second, 15 * time.Second, 30 * time.Second}
		for _, delay := range delays {
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
			syncCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			res, err := r.SyncNow(syncCtx)
			cancel()
			if err == nil {
				log.Printf("[scheduler-sync] startup reconcile complete: checked=%d activated=%d unavailable=%d published=%d",
					res.Checked, len(res.Activated), len(res.Unavailable), res.Published)
				return
			}
			log.Printf("[scheduler-sync] startup reconcile attempt deferred: %v", err)
		}
	}()
}
