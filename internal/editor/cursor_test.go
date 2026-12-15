package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBodyLine(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantLine int
		wantOut  string
		wantOK   bool
	}{
		{"frontmatter only, terminated", "---\na: 1\n---\n", 5, "---\na: 1\n---\n\n\n", true},
		{"frontmatter only, no final newline", "---\na: 1\n---", 5, "---\na: 1\n---\n\n\n", true},
		{"one blank line", "---\na: 1\n---\n\n", 5, "---\na: 1\n---\n\n\n", true},
		{"two blank lines already", "---\na: 1\n---\n\n\n", 5, "---\na: 1\n---\n\n\n", true},
		{"body text on the next line", "---\na: 1\n---\nhi\n", 5, "---\na: 1\n---\nhi\n\n", true},
		{"long body untouched", "---\na: 1\n---\n\n\nbody\nmore\n", 5, "---\na: 1\n---\n\n\nbody\nmore\n", true},
		{"crlf delimiters", "---\r\na: 1\r\n---\r\n", 5, "---\r\na: 1\r\n---\r\n\n\n", true},
		{"no frontmatter", "hello\n", 0, "hello\n", false},
		{"unclosed frontmatter", "---\na: 1\n", 0, "---\na: 1\n", false},
		{"empty file", "", 0, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line, out, ok := BodyLine([]byte(tt.in))
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantLine, line)
			assert.Equal(t, tt.wantOut, string(out))
		})
	}
}

func TestPrepareCursor(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "a.md")
	require.NoError(t, os.WriteFile(note, []byte("---\nt: x\n---\n"), 0o600))

	line, err := PrepareCursor(note)
	require.NoError(t, err)
	assert.Equal(t, 5, line)
	got, _ := os.ReadFile(note)
	assert.Equal(t, "---\nt: x\n---\n\n\n", string(got))

	plain := filepath.Join(dir, "b.md")
	require.NoError(t, os.WriteFile(plain, []byte("hi"), 0o600))
	line, err = PrepareCursor(plain)
	require.NoError(t, err)
	assert.Zero(t, line)
	got, _ = os.ReadFile(plain)
	assert.Equal(t, "hi", string(got))

	_, err = PrepareCursor(filepath.Join(dir, "missing.md"))
	assert.Error(t, err)
}

func TestCommandAt(t *testing.T) {
	tests := []struct {
		name string
		env  string
		line int
		want []string
	}{
		{"nvim gets +line", "nvim", 5, []string{"nvim", "+5", "/n/a.md"}},
		{"path-qualified vim", "/usr/bin/vim -u NONE", 5, []string{"/usr/bin/vim", "-u", "NONE", "+5", "/n/a.md"}},
		{"unset falls back to vi", "", 5, []string{"vi", "+5", "/n/a.md"}},
		{"other editors get no line", "code --wait", 5, []string{"code", "--wait", "/n/a.md"}},
		{"zero line adds nothing", "nvim", 0, []string{"nvim", "/n/a.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := CommandAt("/n/a.md", []string{"EDITOR=" + tt.env}, tt.line)
			require.NoError(t, err)
			assert.Equal(t, tt.want, cmd.Args)
		})
	}
}
