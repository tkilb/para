package automations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name             string
		filename         string
		content          string
		expectAutomation Automation
		expectErr        bool
	}{
		{
			name:     "full frontmatter",
			filename: "summarize.md",
			content: `---
name: Custom Summarizer
description: A helpful summarizer
mode: note
---

Summarize the following note clearly.`,
			expectAutomation: Automation{
				Name:        "Custom Summarizer",
				Description: "A helpful summarizer",
				Mode:        ModeNote,
				Body:        "Summarize the following note clearly.",
				Filename:    "summarize.md",
				Rel:         filepath.Join(DirName, "summarize.md"),
			},
		},
		{
			name:     "frontmatter with triple dash inside value",
			filename: "dashes.md",
			content: `---
name: Dash --- Automation
description: Has --- inside description
mode: note
---
Prompt body with --- inside.`,
			expectAutomation: Automation{
				Name:        "Dash --- Automation",
				Description: "Has --- inside description",
				Mode:        ModeNote,
				Body:        "Prompt body with --- inside.",
				Filename:    "dashes.md",
				Rel:         filepath.Join(DirName, "dashes.md"),
			},
		},
		{
			name:     "interactive mode",
			filename: "chat.md",
			content: `---
mode: interactive
description: Chat with assistant
---
Interactive session instructions.`,
			expectAutomation: Automation{
				Name:        "chat",
				Description: "Chat with assistant",
				Mode:        ModeInteractive,
				Body:        "Interactive session instructions.",
				Filename:    "chat.md",
				Rel:         filepath.Join(DirName, "chat.md"),
			},
		},
		{
			name:     "import mode",
			filename: "transcribe.md",
			content: `---
mode: import
---
Import instructions.`,
			expectAutomation: Automation{
				Name:     "transcribe",
				Mode:     ModeImport,
				Body:     "Import instructions.",
				Filename: "transcribe.md",
				Rel:      filepath.Join(DirName, "transcribe.md"),
			},
		},
		{
			name:     "no frontmatter defaults to note",
			filename: "review.md",
			content:  "Review this note for grammar and style.",
			expectAutomation: Automation{
				Name:     "review",
				Mode:     ModeNote,
				Body:     "Review this note for grammar and style.",
				Filename: "review.md",
				Rel:      filepath.Join(DirName, "review.md"),
			},
		},
		{
			name:      "empty body returns ErrEmptyBody",
			filename:  "empty.md",
			content:   "---\nname: Empty\n---\n",
			expectErr: true,
		},
		{
			name:     "invalid mode fails",
			filename: "bad.md",
			content: `---
mode: unknown
---
Body text.`,
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Parse(tt.filename, []byte(tt.content))
			if tt.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expectAutomation, s)
			}
		})
	}
}

func TestCleanNameAndPathSafety(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantFile  string
		wantStem  string
		expectErr bool
	}{
		{name: "plain name", input: "summarize", wantFile: "summarize.md", wantStem: "summarize"},
		{name: "with md ext", input: "summarize.md", wantFile: "summarize.md", wantStem: "summarize"},
		{name: "trimmed whitespace", input: "  my automation  ", wantFile: "my automation.md", wantStem: "my automation"},
		{name: "empty", input: "   ", expectErr: true},
		{name: "dot", input: ".", expectErr: true},
		{name: "dotdot", input: "..", expectErr: true},
		{name: "parent traversal", input: "../outside", expectErr: true},
		{name: "subdirectory slash", input: "sub/automation", expectErr: true},
		{name: "trailing slash directory", input: "folder/", expectErr: true},
		{name: "nul byte", input: "bad\x00name", expectErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, stem, err := CleanName(tt.input)
			if tt.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.wantFile, file)
				assert.Equal(t, tt.wantStem, stem)
			}
		})
	}

	tempDir := t.TempDir()
	_, err := Load(tempDir, "../evil.md")
	require.Error(t, err)
}

// writeAutomation writes s into root/.automations and returns the file's path.
func writeAutomation(t *testing.T, root string, s Automation) string {
	t.Helper()
	filename := s.Filename
	if filename == "" {
		filename = s.Name + ".md"
	}
	dir := filepath.Join(root, DirName)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, filename)
	require.NoError(t, os.WriteFile(path, Format(s), 0o644))
	return path
}

func TestStoreOperations(t *testing.T) {
	tempDir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	// Initially list should be empty
	list, err := listTop(tempDir)
	require.NoError(t, err)
	assert.Empty(t, list)

	// Save automation 1
	s1 := Automation{
		Name:        "b-automation",
		Description: "Second automation",
		Mode:        ModeNote,
		Body:        "Prompt B",
	}
	p1 := writeAutomation(t, tempDir, s1)
	assert.Equal(t, filepath.Join(tempDir, ".automations", "b-automation.md"), p1)

	// Save automation 2
	s2 := Automation{
		Name:        "a-automation",
		Description: "First automation",
		Mode:        ModeInteractive,
		Body:        "Prompt A",
	}
	writeAutomation(t, tempDir, s2)

	// List should return sorted by name (a-automation, b-automation)
	list, err = listTop(tempDir)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "a-automation", list[0].Name)
	assert.Equal(t, ModeInteractive, list[0].Mode)
	assert.Equal(t, "b-automation", list[1].Name)
	assert.Equal(t, ModeNote, list[1].Mode)

	// Load loaded
	loaded, err := Load(tempDir, "b-automation")
	require.NoError(t, err)
	assert.Equal(t, "b-automation", loaded.Name)
	assert.Equal(t, "Prompt B", loaded.Body)

	// An empty-body automation file (e.g. starter template before body is added) is still listed
	starterPath := filepath.Join(tempDir, ".automations", "c-starter.md")
	require.NoError(t, os.WriteFile(starterPath, []byte(StarterTemplate("c-starter", ModeNote)), 0o644))
	list, err = listTop(tempDir)
	require.NoError(t, err)
	require.Len(t, list, 3)
	assert.Equal(t, "c-starter", list[2].Name)

	// A removed file leaves the list
	require.NoError(t, os.Remove(p1))

	list, err = listTop(tempDir)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "a-automation", list[0].Name)

	// Loading a missing automation returns ErrNotFound
	_, err = Load(tempDir, "b-automation.md")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestFormatAndStarterTemplateSpecialYAMLChars(t *testing.T) {
	s := Automation{
		Name:        "my-automation: part #1",
		Description: "desc: with 'quotes' and #hash",
		Mode:        ModeNote,
		Body:        "My instructions",
	}
	out := Format(s)
	parsed, err := Parse("my-automation.md", out)
	require.NoError(t, err)
	assert.Equal(t, s.Name, parsed.Name)
	assert.Equal(t, s.Description, parsed.Description)
	assert.Equal(t, s.Mode, parsed.Mode)
	assert.Equal(t, s.Body, parsed.Body)

	tmpl := StarterTemplate("new: one #2", ModeInteractive)
	assert.Contains(t, tmpl, "mode: interactive")
	parsedTmpl, err := Parse("new.md", []byte(tmpl+"Some body"))
	require.NoError(t, err)
	assert.Equal(t, "new: one #2", parsedTmpl.Name)
	assert.Equal(t, ModeInteractive, parsedTmpl.Mode)
}

func TestStoreEdgeCases(t *testing.T) {
	tempDir := t.TempDir()

	// Load non-existent
	_, err := Load(tempDir, "missing")
	require.ErrorIs(t, err, ErrNotFound)

	// Automation file over size limit
	automationsDir := filepath.Join(tempDir, ".automations")
	require.NoError(t, os.MkdirAll(automationsDir, 0o755))
	largeFile := filepath.Join(automationsDir, "large.md")
	f, err := os.Create(largeFile)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(2<<20)) // 2 MB
	require.NoError(t, f.Close())

	_, err = Load(tempDir, "large.md")
	require.ErrorIs(t, err, ErrTooLarge)
}

func TestListKeepsAutomationWithInvalidMode(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, DirName), 0o755))
	data := []byte("---\nname: odd\nmode: bogus\n---\n\nbody\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, DirName, "odd.md"), data, 0o644))

	list, err := listTop(dir)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "odd.md", list[0].Filename)
}

// listTop lists the automations at the top level of notebookRoot/.automations.
func listTop(notebookRoot string) ([]Automation, error) {
	_, items, err := Browse(notebookRoot, "")
	return items, err
}
