package digest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tkilb/para/internal/store"
)

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	require.NoError(t, err)
	return string(b)
}

// imported runs a full import of a transcript with dg and returns the store,
// the notebook root and the result.
func imported(t *testing.T, dg Digester) (string, store.Store, Result) {
	t.Helper()
	root, s := newStore(t)
	res, err := Import(context.Background(), s, day, importKind, dg, fileSource("Standup", "Sam: the transcript\n\nAnna: more"))
	require.NoError(t, err)
	return root, s, res
}

func TestImportRunsTheWholeFlow(t *testing.T) {
	f := &Fake{Result: sample}
	root, s, res := imported(t, f)

	assert.Equal(t, "inbox/IMPORT_2026-11-03 Pricing review", res.Rel)
	assert.Equal(t, []string{"Renewal rules.md", "Tier pricing.md", "_actions.md", "_source.md"}, names(t, root, res.Rel))
	assert.Equal(t, []string{"Sam: the transcript\n\nAnna: more\n"}, f.Calls, "the agent gets the source text")
	_ = s
}

func TestImportKeepsTheSourceWhenTheAgentFails(t *testing.T) {
	boom := errors.New("backend down")
	root, s := newStore(t)
	res, err := Import(context.Background(), s, day, importKind, &Fake{Err: boom}, fileSource("Standup", "the transcript"))

	require.ErrorIs(t, err, boom)
	assert.Equal(t, "inbox/IMPORT_2026-11-03 Standup", res.Rel, "the fallback name, from the source")
	assert.Equal(t, []string{"_source.md"}, names(t, root, res.Rel))
	assert.Equal(t, "the transcript\n", readNote(t, root, res.Rel+"/_source.md").Body)

	require.NoError(t, res.Action.Undo(), "the caller can still undo what exists")
	assert.NoDirExists(t, filepath.Join(root, res.Rel))
}

func TestImportReportsAnEmptyAnswerButKeepsTheSource(t *testing.T) {
	root, s := newStore(t)
	res, err := Import(context.Background(), s, day, importKind, &Fake{Err: ErrEmpty}, fileSource("Standup", "hello everyone"))
	require.ErrorIs(t, err, ErrEmpty)
	assert.FileExists(t, filepath.Join(root, res.Rel, "_source.md"))
}

func TestImportWarnsWhenThePartsWereNotMerged(t *testing.T) {
	d := sample
	d.Unmerged = true
	_, _, res := imported(t, &Fake{Result: d})
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "merge")
}

func TestImportRefusesEmptyText(t *testing.T) {
	_, s := newStore(t)
	f := &Fake{Result: sample}
	_, err := Import(context.Background(), s, day, importKind, f, fileSource("x", " \n"))
	assert.ErrorIs(t, err, ErrEmptySource)
	assert.Empty(t, f.Calls, "the agent is never called")
}

func snapshot(t *testing.T, root, rel string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range names(t, root, rel) {
		out[name] = readFile(t, root, filepath.Join(rel, name))
	}
	return out
}

func TestImportNeverOverwritesAnExistingImportFolder(t *testing.T) {
	root, s, first := imported(t, &Fake{Result: sample})
	before := snapshot(t, root, first.Rel)

	second, err := Import(context.Background(), s, day, importKind, &Fake{Result: sample}, fileSource("Standup", "Sam: the transcript\n\nAnna: more"))
	require.NoError(t, err)

	assert.NotEqual(t, first.Rel, second.Rel, "a second import gets its own folder")
	assert.Equal(t, before, snapshot(t, root, first.Rel), "the first folder is untouched")
}
