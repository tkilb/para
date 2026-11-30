package automations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tkilb/para/internal/store"
)

// writeIn writes an automation file at .automations/<key> and returns its path.
func writeIn(t *testing.T, root, key, body string) string {
	t.Helper()
	p := filepath.Join(root, DirName, key)
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte("---\nname: "+stemOf(key)+"\nmode: note\n---\n\n"+body+"\n"), 0o644))
	return p
}

func TestCleanRelAndFolderName(t *testing.T) {
	rels := []struct {
		in, folder, file string
		err              error
	}{
		{"pto", "", "pto.md", nil},
		{"pto.md", "", "pto.md", nil},
		{"wins/pto", "wins", "pto.md", nil},
		{"/wins/pto.md/", "wins", "pto.md", nil},
		{"a/b/c.md", "", "", ErrTooDeep},
		{"../x.md", "", "", store.ErrBadName},
		{".hidden/x.md", "", "", store.ErrBadName},
		{"wins/..", "", "", store.ErrBadName},
		{"", "", "", store.ErrEmptyName},
	}
	for _, tt := range rels {
		t.Run("rel "+tt.in, func(t *testing.T) {
			folder, file, err := CleanRel(tt.in)
			if tt.err != nil {
				assert.ErrorIs(t, err, tt.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.folder, folder)
			assert.Equal(t, tt.file, file)
		})
	}

	folders := []struct {
		in, want string
		err      error
	}{
		{"wins", "wins", nil},
		{" wins/ ", "wins", nil},
		{"", "", store.ErrEmptyName},
		{"a/b", "", store.ErrBadName},
		{".git", "", store.ErrBadName},
		{"..", "", store.ErrBadName},
		{"a\x00b", "", store.ErrNulByte},
	}
	for _, tt := range folders {
		t.Run("folder "+tt.in, func(t *testing.T) {
			got, err := CleanFolderName(tt.in)
			if tt.err != nil {
				assert.ErrorIs(t, err, tt.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBrowseFoldersOneLevel(t *testing.T) {
	root := t.TempDir()
	writeIn(t, root, "zeta.md", "z")
	writeIn(t, root, "alpha.md", "a")
	writeIn(t, root, "Wins/pto.md", "p")
	writeIn(t, root, "Wins/deep/too-deep.md", "d")
	writeIn(t, root, "hr/leave.md", "l")
	writeIn(t, root, ".hidden/x.md", "h")
	require.NoError(t, os.WriteFile(filepath.Join(root, DirName, "Wins", "broken.md"),
		[]byte("---\nname: broken\nmode: bogus\n---\n\nbody\n"), 0o644))

	folders, items, err := Browse(root, "")
	require.NoError(t, err)
	assert.Equal(t, []string{"hr", "Wins"}, folders, "folders sorted ignoring case; hidden ones left out")
	require.Len(t, items, 2)
	assert.Equal(t, "alpha", items[0].Name)
	assert.Equal(t, "zeta", items[1].Name)
	assert.Equal(t, "alpha.md", items[0].Key)

	folders, items, err = Browse(root, "Wins")
	require.NoError(t, err)
	assert.Empty(t, folders, "folders go one level deep: none inside a folder")
	require.Len(t, items, 2)
	assert.Equal(t, "broken", items[0].Name, "an automation that fails to parse is still listed")
	assert.Equal(t, "pto", items[1].Name)
	assert.Equal(t, "Wins", items[1].Folder)
	assert.Equal(t, "Wins/pto.md", items[1].Key)
	assert.Equal(t, filepath.Join(DirName, "Wins", "pto.md"), items[1].Rel)

	folders, items, err = Browse(root, "missing")
	require.NoError(t, err)
	assert.Empty(t, folders)
	assert.Empty(t, items)

	_, _, err = Browse(root, "../etc")
	assert.Error(t, err)
	_, _, err = Browse(root, "a/b")
	assert.Error(t, err)
}

func TestLoadByKey(t *testing.T) {
	root := t.TempDir()
	writeIn(t, root, "wins/pto.md", "folder body")
	writeIn(t, root, "pto.md", "top body")

	a, err := Load(root, "wins/pto.md")
	require.NoError(t, err)
	assert.Equal(t, "folder body", a.Body)
	assert.Equal(t, "wins", a.Folder)

	a, err = Load(root, "pto")
	require.NoError(t, err)
	assert.Equal(t, "top body", a.Body)

	_, err = Load(root, "wins/none.md")
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = Load(root, "a/b/c.md")
	assert.ErrorIs(t, err, ErrTooDeep)
}

func TestFolderLifecycleAndUndo(t *testing.T) {
	root := t.TempDir()
	st := store.NewMarkdown(root)

	name, _, err := CreateFolder(st, "wins/")
	require.NoError(t, err)
	assert.Equal(t, "wins", name)
	assert.DirExists(t, filepath.Join(root, DirName, "wins"))
	_, _, err = CreateFolder(st, "wins")
	assert.Error(t, err, "an existing folder is never replaced")
	_, _, err = CreateFolder(st, "a/b")
	assert.Error(t, err, "folders go one level deep")

	key, _, err := CreateInStore(st, "wins", "pto", ModeNote)
	require.NoError(t, err)
	assert.Equal(t, "wins/pto.md", key)
	_, err = Load(root, key)
	assert.ErrorIs(t, err, ErrEmptyBody, "the starter template has no body yet, but it loads")

	newKey, ren, err := RenameInStore(st, key, "leave")
	require.NoError(t, err)
	assert.Equal(t, "wins/leave.md", newKey, "a rename stays in its folder")
	a, _ := Load(root, newKey)
	assert.Equal(t, "leave", a.Name)
	require.NoError(t, ren.Undo())
	assert.FileExists(t, filepath.Join(root, DirName, "wins", "pto.md"))
	require.NoError(t, ren.Redo())

	newName, rf, err := RenameFolder(st, "wins", "wins-2026")
	require.NoError(t, err)
	assert.Equal(t, "wins-2026", newName)
	assert.FileExists(t, filepath.Join(root, DirName, "wins-2026", "leave.md"))
	_, _, err = RenameFolder(st, "wins-2026", "wins-2026")
	assert.ErrorIs(t, err, ErrUnchangedName)
	require.NoError(t, rf.Undo())
	assert.DirExists(t, filepath.Join(root, DirName, "wins"))

	tr, err := TrashFolder(st, "wins")
	require.NoError(t, err)
	assert.NoDirExists(t, filepath.Join(root, DirName, "wins"))
	require.NoError(t, tr.Undo())
	assert.FileExists(t, filepath.Join(root, DirName, "wins", "leave.md"), "undo brings back the folder and what was in it")

	require.NoError(t, DeleteFolder(st, "wins"))
	assert.NoDirExists(t, filepath.Join(root, DirName, "wins"))
	assert.Error(t, DeleteFolder(st, "../.."))
}

func TestPasteBetweenFolders(t *testing.T) {
	root := t.TempDir()
	st := store.NewMarkdown(root)
	writeIn(t, root, "a/tool.md", "x")
	writeIn(t, root, "b/other.md", "y")

	// Cut to the folder it is already in: nothing to do.
	plan, err := PlanPaste(st, st, true, []string{"a/tool.md"}, true, "a")
	require.NoError(t, err)
	assert.Equal(t, 1, plan.Skipped)
	assert.Empty(t, plan.Items)

	// Cut to another folder moves it, and undo puts it back.
	plan, err = PlanPaste(st, st, true, []string{"a/tool.md"}, true, "b")
	require.NoError(t, err)
	require.Len(t, plan.Items, 1)
	assert.Equal(t, PasteItem{SrcKey: "a/tool.md", DstKey: "b/tool.md"}, plan.Items[0])
	act, first, err := ExecutePaste(st, st, plan, true)
	require.NoError(t, err)
	assert.Equal(t, "b/tool.md", first)
	assert.FileExists(t, filepath.Join(root, DirName, "b", "tool.md"))
	assert.NoFileExists(t, filepath.Join(root, DirName, "a", "tool.md"))
	require.NoError(t, act.Undo())
	assert.FileExists(t, filepath.Join(root, DirName, "a", "tool.md"))
	assert.NoFileExists(t, filepath.Join(root, DirName, "b", "tool.md"))

	// Copy to another folder keeps the name; to the top level too.
	plan, err = PlanPaste(st, st, true, []string{"a/tool.md"}, false, "b")
	require.NoError(t, err)
	assert.Equal(t, "b/tool.md", plan.Items[0].DstKey)
	assert.False(t, plan.Items[0].Duplicate)
	plan, err = PlanPaste(st, st, true, []string{"a/tool.md"}, false, "")
	require.NoError(t, err)
	assert.Equal(t, "tool.md", plan.Items[0].DstKey)

	// Copy where the name is taken makes a "_1" duplicate with its own name.
	plan, err = PlanPaste(st, st, true, []string{"a/tool.md"}, false, "a")
	require.NoError(t, err)
	assert.Equal(t, PasteItem{SrcKey: "a/tool.md", DstKey: "a/tool_1.md", Duplicate: true}, plan.Items[0])
	_, _, err = ExecutePaste(st, st, plan, false)
	require.NoError(t, err)
	dup, err := Load(root, "a/tool_1.md")
	require.NoError(t, err)
	assert.Equal(t, "tool_1", dup.Name)

	// A cut onto a name already in the other folder is a collision to confirm.
	writeIn(t, root, "b/tool.md", "other")
	plan, err = PlanPaste(st, st, true, []string{"a/tool.md"}, true, "b")
	require.NoError(t, err)
	assert.Equal(t, 1, plan.Collisions)
	assert.True(t, plan.Items[0].Collides)

	// Bad destination folder.
	_, err = PlanPaste(st, st, true, []string{"a/tool.md"}, true, "../x")
	assert.Error(t, err)
}
