package findtext

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tkilb/para/internal/store"
)

func TestMediaListsLooseAndBundledFiles(t *testing.T) {
	root := t.TempDir()
	put(t, root, "inbox/note.md", "text\n")
	put(t, root, "inbox/pic.png", "x")
	put(t, root, "inbox/Doc.PDF", "x")
	put(t, root, "inbox/note.assets/bundled.svg", "x")
	put(t, root, "projects/deep/scan.pdf", "x")
	put(t, root, "projects/readme.txt", "x")
	put(t, root, "notroot/other.png", "x")
	put(t, root, "areas/.hidden/secret.png", "x")

	got := Media(store.NewMarkdown(root), []string{"inbox", "projects", "areas"})

	rels := make([]string, len(got))
	for i, l := range got {
		rels[i] = l.Rel
		assert.Equal(t, store.KindUnset, l.Kind, l.Rel)
		assert.False(t, l.Mod.IsZero(), l.Rel)
	}
	assert.ElementsMatch(t, []string{
		"inbox/pic.png",
		"inbox/Doc.PDF",
		"inbox/note.assets/bundled.svg",
		"projects/deep/scan.pdf",
	}, rels)
}

func TestMediaSkipsMissingRoots(t *testing.T) {
	got := Media(store.NewMarkdown(t.TempDir()), []string{"inbox"})
	require.Empty(t, got)
}
