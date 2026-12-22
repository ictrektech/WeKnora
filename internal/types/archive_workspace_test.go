package types

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArchiveFolderInheritance(t *testing.T) {
	rows := []ArchiveFolder{
		{ID: "team", Members: `{"a":"view","b":"edit"}`},
		{ID: "nested", ParentID: "team", Members: "{}"},
		{ID: "other", ParentID: "team", Members: `{"c":"edit"}`},
		{ID: "broken", ParentID: "absent", Members: "{}"},
		{ID: "cycle", ParentID: "cycle", Members: "{}"},
		{ID: "invalid", Members: "null"},
	}
	require.Equal(t, []string{"", "team", "nested"}, VisibleArchiveFolders(rows, "a", false))
	require.Equal(t, []string{""}, VisibleArchiveFolders(rows, "a", true))
	require.Equal(t, []string{"", "team", "nested"}, VisibleArchiveFolders(rows, "b", true))
	require.Equal(t, []string{""}, VisibleArchiveFolders(rows, "c", true))
}
