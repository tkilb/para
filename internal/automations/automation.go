package automations

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tkilb/para/internal/store"
)

// Mode represents how an automation is executed.
type Mode string

const (
	ModeNote        Mode = "note"
	ModeInteractive Mode = "interactive"
	ModeImport      Mode = "import"
	ModeForm        Mode = "form"
)

var (
	ErrInvalidMode = errors.New("invalid automation mode (must be note, interactive, import, or form)")
	ErrEmptyBody   = errors.New("automation has no body or instructions")
)

var knownKeys = map[string]bool{
	"name":        true,
	"description": true,
	"mode":        true,
	"dest":        true,
	"filename":    true,
}

// Automation represents a notebook-associated prompt/automation definition.
type Automation struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Mode        Mode   `yaml:"mode"`
	Body        string `yaml:"-"`
	// Form is the form definition of a ModeForm automation.
	Form     FormSpec `yaml:"-"`
	Filename string   `yaml:"-"`
	// Folder is the folder under .automations/ that holds the file, "" at the
	// top level. Key is the file's path under .automations/ (Folder and
	// Filename joined), which identifies it.
	Folder string `yaml:"-"`
	Key    string `yaml:"-"`
	Rel    string `yaml:"-"`
	Path   string `yaml:"-"`
}

// stemOf returns filename without a trailing .md extension (case-insensitive).
func stemOf(filename string) string {
	base := filepath.Base(filename)
	if len(base) > len(ext) && strings.EqualFold(base[len(base)-len(ext):], ext) {
		return base[:len(base)-len(ext)]
	}
	return base
}

// Parse parses an automation markdown file from its content and filename.
// Even when an error is returned (such as ErrEmptyBody or ErrInvalidMode),
// the returned Automation has its Filename and fallback Name populated so the UI
// can still list, edit, or delete the file.
func Parse(filename string, data []byte) (Automation, error) {
	base := filepath.Base(filename)
	name := stemOf(base)
	s := Automation{
		Name:     name,
		Mode:     ModeNote,
		Filename: base,
		Rel:      filepath.Join(DirName, base),
	}

	n := store.ParseNote(base, data)
	if n.FrontmatterErr != nil {
		return s, fmt.Errorf("read frontmatter: %w", n.FrontmatterErr)
	}
	if n.Frontmatter != nil {
		for _, prop := range n.Frontmatter.Properties() {
			switch prop.Key {
			case "fields":
				if err := decodeNode(prop.Value, &s.Form.Fields); err != nil {
					return s, fmt.Errorf("read frontmatter: fields: %w", err)
				}
				continue
			case "tags":
				if err := decodeNode(prop.Value, &s.Form.Tags); err != nil {
					return s, fmt.Errorf("read frontmatter: tags: %w", err)
				}
				continue
			}
			if !knownKeys[prop.Key] {
				continue
			}
			if prop.Value.Kind != yaml.ScalarNode {
				return s, fmt.Errorf("read frontmatter: %s must be text", prop.Key)
			}
			val := strings.TrimSpace(prop.Value.Value)
			switch prop.Key {
			case "name":
				if val != "" {
					s.Name = val
				}
			case "description":
				s.Description = val
			case "mode":
				if val != "" {
					s.Mode = Mode(strings.ToLower(val))
				}
			case "dest":
				s.Form.Dest = val
			case "filename":
				s.Form.Filename = val
			}
		}
	}

	s.Body = strings.TrimRight(strings.TrimLeft(n.Body, "\r\n"), " \t\r\n")

	switch s.Mode {
	case ModeNote, ModeInteractive, ModeImport:
		// valid
	case ModeForm:
		if err := s.Form.Validate(); err != nil {
			return s, err
		}
	default:
		return s, fmt.Errorf("%w: %q", ErrInvalidMode, s.Mode)
	}

	if strings.TrimSpace(s.Body) == "" {
		return s, ErrEmptyBody
	}

	return s, nil
}

// Format renders the automation to markdown bytes with properly encoded YAML frontmatter.
func Format(s Automation) []byte {
	mode := s.Mode
	if mode == "" {
		mode = ModeNote
	}
	name := strings.TrimSpace(s.Name)
	if name == "" && s.Filename != "" {
		name = stemOf(s.Filename)
	}

	fm := store.NewFrontmatter()
	fm.SetString("name", name)
	if strings.TrimSpace(s.Description) != "" {
		fm.SetString("description", strings.TrimSpace(s.Description))
	}
	fm.SetString("mode", string(mode))
	raw, _ := fm.Marshal()

	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(raw)
	buf.WriteString("---\n\n")
	if s.Body != "" {
		buf.WriteString(strings.TrimRight(s.Body, "\r\n"))
		buf.WriteString("\n")
	}
	return buf.Bytes()
}

// StarterTemplate returns a markdown skeleton for creating a new automation.
func StarterTemplate(name string, mode Mode) string {
	if mode == "" {
		mode = ModeNote
	}
	name = strings.TrimSpace(stemOf(name))
	fm := store.NewFrontmatter()
	fm.SetString("name", name)
	fm.SetString("description", "")
	fm.SetString("mode", string(mode))
	raw, _ := fm.Marshal()

	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(raw)
	buf.WriteString("---\n\n")
	return buf.String()
}
