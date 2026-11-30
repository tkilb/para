package automations

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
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

// ErrTooDeep reports a path with more than one folder under .automations/.
var ErrTooDeep = fmt.Errorf("%w: automations go one folder deep", store.ErrBadName)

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

// CleanFolderName validates a folder name under .automations/: one name, with a
// trailing "/" allowed. It rejects empty names, ".", "..", names with a "/" in
// them, hidden names that start with "." and NUL bytes.
func CleanFolderName(input string) (string, error) {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(input), "/"))
	switch {
	case name == "":
		return "", store.ErrEmptyName
	case strings.ContainsRune(name, 0):
		return "", store.ErrNulByte
	case name == "." || name == ".." || strings.Contains(name, "/") || strings.HasPrefix(name, "."):
		return "", store.ErrBadName
	}
	return name, nil
}

// CleanRel validates a key: an automation's path under .automations/, such as
// "pto.md" or "wins/pto.md". It allows at most one folder and returns the
// folder ("" at the top level) and the canonical filename.
func CleanRel(key string) (folder, filename string, err error) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(key), "/"), "/")
	switch len(parts) {
	case 1:
		filename, _, err = CleanName(parts[0])
		return "", filename, err
	case 2:
		if folder, err = CleanFolderName(parts[0]); err != nil {
			return "", "", err
		}
		filename, _, err = CleanName(parts[1])
		return folder, filename, err
	}
	return "", "", ErrTooDeep
}

// KeyOf joins a folder ("" for the top level) and a filename into a key.
func KeyOf(folder, filename string) string { return path.Join(folder, filename) }

// Dir returns the .automations path inside notebookRoot.
func Dir(notebookRoot string) string {
	return filepath.Join(notebookRoot, DirName)
}

// Browse lists one level of notebookRoot/.automations: the folders (only at the
// top level, where folder is ""), and the automations in folder, each sorted
// case-insensitively (automations by name, with filename as tie-breaker). An
// automation that parsed badly is still listed so it can be fixed or deleted. A
// missing folder lists as empty.
func Browse(notebookRoot, folder string) (folders []string, items []Automation, err error) {
	folder, err = cleanFolder(folder)
	if err != nil {
		return nil, nil, err
	}
	dir, err := store.ResolveInRoot(notebookRoot, filepath.Join(DirName, folder))
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read automations directory: %w", err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if entry.IsDir() {
			// Folders go one level deep: none inside a folder.
			if folder == "" && isRealDir(notebookRoot, name) {
				folders = append(folders, name)
			}
			continue
		}
		if !strings.HasSuffix(strings.ToLower(name), ext) {
			continue
		}
		file, err := store.ResolveInRoot(notebookRoot, filepath.Join(DirName, folder, name))
		if err != nil {
			continue
		}
		s, err := readAutomation(file, folder, name)
		// An automation that parsed badly (empty body, unknown mode, bad
		// frontmatter) is still listed so it can be fixed or deleted. Only a
		// file that could not be read at all, which has no Filename, is skipped.
		if err != nil && s.Filename == "" {
			continue
		}
		items = append(items, s)
	}

	sort.SliceStable(folders, func(i, j int) bool {
		li, lj := strings.ToLower(folders[i]), strings.ToLower(folders[j])
		if li != lj {
			return li < lj
		}
		return folders[i] < folders[j]
	})
	sort.SliceStable(items, func(i, j int) bool {
		li, lj := strings.ToLower(items[i].Name), strings.ToLower(items[j].Name)
		if li != lj {
			return li < lj
		}
		return items[i].Filename < items[j].Filename
	})
	return folders, items, nil
}

// cleanFolder accepts "" (the top level) or a valid folder name.
func cleanFolder(folder string) (string, error) {
	if strings.TrimSpace(folder) == "" {
		return "", nil
	}
	return CleanFolderName(folder)
}

// isRealDir reports whether .automations/name resolves, without following a
// link out of the notebook, to a directory.
func isRealDir(notebookRoot, name string) bool {
	p, err := store.ResolveInRoot(notebookRoot, filepath.Join(DirName, name))
	if err != nil {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// Load loads and validates a single automation by key (its path under
// notebookRoot/.automations, such as "pto.md" or "wins/pto.md").
func Load(notebookRoot, key string) (Automation, error) {
	folder, filename, err := CleanRel(key)
	if err != nil {
		return Automation{}, err
	}
	path, err := store.ResolveInRoot(notebookRoot, filepath.Join(DirName, folder, filename))
	if err != nil {
		return Automation{}, err
	}
	return readAutomation(path, folder, filename)
}

func readAutomation(path, folder, filename string) (Automation, error) {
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
	s.Folder = folder
	s.Key = KeyOf(folder, filename)
	s.Rel = filepath.Join(DirName, folder, filename)
	if parseErr != nil {
		return s, parseErr
	}
	return s, nil
}
