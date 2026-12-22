package types

import (
	"context"
	"encoding/json"
	"time"
)

type ArchiveFolder struct {
	ID        string `json:"id"`
	TenantID  uint64 `json:"-"`
	ParentID  string `json:"parent_id"`
	Name      string `json:"name"`
	Members   string `json:"members"`
	CreatedBy string `json:"created_by"`
}

type ArchiveTemplate struct {
	ID         string `json:"id"`
	TenantID   uint64 `json:"-"`
	Name       string `json:"name"`
	Version    int    `json:"version"`
	Definition string `json:"definition"`
}
type ArchiveDefinition struct {
	Fields []struct {
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		Hint     string `json:"hint"`
		Required bool   `json:"required"`
		Pattern  string `json:"pattern"`
		Days     *int   `json:"days,omitempty"`
	} `json:"fields"`
	States []string `json:"states"`
}
type ArchiveChange struct {
	ID         string    `json:"id"`
	TenantID   uint64    `json:"-"`
	DocumentID string    `json:"document_id"`
	Actor      string    `json:"actor"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"created_at"`
}
type ArchiveScope struct {
	Actor, Folder, Template string
	Allowed                 []string
	Folders                 []ArchiveFolder
}
type archiveScopeKey struct{}

func WithArchiveScope(ctx context.Context, s *ArchiveScope) context.Context {
	return context.WithValue(ctx, archiveScopeKey{}, s)
}
func CurrentArchiveScope(ctx context.Context) *ArchiveScope {
	s, _ := ctx.Value(archiveScopeKey{}).(*ArchiveScope)
	return s
}

// Every ancestor must allow the operation. Broken paths and cycles fail closed.
func VisibleArchiveFolders(rows []ArchiveFolder, actor string, write bool) []string {
	byID := map[string]ArchiveFolder{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	ids := []string{""}
	for _, row := range rows {
		id := row.ID
		for n := 0; id != "" && n < len(rows); n++ {
			f, ok := byID[id]
			if !ok {
				break
			}
			var grants map[string]string
			if json.Unmarshal([]byte(f.Members), &grants) != nil || grants == nil {
				break
			}
			role := grants[actor]
			if len(grants) > 0 && role != "edit" && (write || role != "view") {
				break
			}
			id = f.ParentID
		}
		if id == "" {
			ids = append(ids, row.ID)
		}
	}
	return ids
}

type archiveMirrorKey struct{}

func WithArchiveMirrorCheck(ctx context.Context, check func(*KnowledgeBase) bool) context.Context {
	return context.WithValue(ctx, archiveMirrorKey{}, check)
}
func ArchiveMirrorCheck(ctx context.Context) func(*KnowledgeBase) bool {
	v, _ := ctx.Value(archiveMirrorKey{}).(func(*KnowledgeBase) bool)
	return v
}
