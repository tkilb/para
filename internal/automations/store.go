package automations

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tkilb/para/internal/store"
)

const (
	// DirName is the hidden folder where automations are stored in a notebook.
	DirName = ".automations"
	ext     = ".md"
	maxSize = 1 << 20 // 1 MB limit per automation file
)

var (
	ErrNotFound   = errors.New("automation not found")
	ErrTooLarge   = errors.New("automation file exceeds size limit")
	ErrNotRegular = errors.New("automation file is not a regular file")
)

// CleanName validates a user-supplied automation name or filename. It rejects empty
// names, directories (trailing or embedded "/"), ".", "..", and NUL bytes, and
// returns the canonical ".md" filename and its stem.
func CleanName(input string) (filename, stem string, err error) {
	name, isDir, err := store.CleanNewName(input)
	if err != nil {
		return "", "", err
	}
	if isDir {
		return "", "", store.ErrBadName
	}
	return name, stemOf(name), nil
}

// Dir returns the .automations path inside notebookRoot.
func Dir(notebookRoot string) string {
	return filepath.Join(notebookRoot, DirName)
}

// List returns all automations in notebookRoot/.automations, sorted case-insensitively
// by name (with filename as tie-breaker). An automation file with an empty body is
// still listed so it can be edited or deleted in the UI.
func List(notebookRoot string) ([]Automation, error) {
	dir, err := store.ResolveInRoot(notebookRoot, DirName)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read automations directory: %w", err)
	}

	var automations []Automation
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ext) {
			continue
		}
		path, err := store.ResolveInRoot(notebookRoot, filepath.Join(DirName, name))
		if err != nil {
			continue
		}
		s, err := readAutomation(path, name)
		// An automation that parsed badly (empty body, unknown mode, bad
		// frontmatter) is still listed so it can be fixed or deleted. Only a
		// file that could not be read at all, which has no Filename, is skipped.
		if err != nil && s.Filename == "" {
			continue
		}
		automations = append(automations, s)
	}

	sort.SliceStable(automations, func(i, j int) bool {
		li, lj := strings.ToLower(automations[i].Name), strings.ToLower(automations[j].Name)
		if li != lj {
			return li < lj
		}
		return automations[i].Filename < automations[j].Filename
	})

	return automations, nil
}

// Load loads and validates a single automation by filename (or name) from
// notebookRoot/.automations.
func Load(notebookRoot, filename string) (Automation, error) {
	clean, _, err := CleanName(filename)
	if err != nil {
		return Automation{}, err
	}
	path, err := store.ResolveInRoot(notebookRoot, filepath.Join(DirName, clean))
	if err != nil {
		return Automation{}, err
	}
	return readAutomation(path, clean)
}

func readAutomation(path, filename string) (Automation, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Automation{}, fmt.Errorf("%w: %s", ErrNotFound, filename)
	}
	if err != nil {
		return Automation{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return Automation{}, err
	}
	if !info.Mode().IsRegular() {
		return Automation{}, ErrNotRegular
	}
	if info.Size() > maxSize {
		return Automation{}, ErrTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return Automation{}, fmt.Errorf("read automation file: %w", err)
	}
	if len(data) > maxSize {
		return Automation{}, ErrTooLarge
	}

	s, parseErr := Parse(filename, data)
	s.Path = path
	s.Rel = filepath.Join(DirName, filename)
	if parseErr != nil {
		return s, parseErr
	}
	return s, nil
}
