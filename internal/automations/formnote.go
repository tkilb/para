package automations

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/tkilb/para/internal/intake"
	"github.com/tkilb/para/internal/store"
)

// CreateFormNote validates values against the form automation, renders its body
// into a new note and creates it in st. The note goes in the automation's dest
// folder, or in currentDir (relative to the notebook root; "" is the root) when
// the automation has none. A taken name gets a numeric suffix.
func CreateFormNote(st store.Store, s Automation, values map[string]string, currentDir string, now time.Time) (NoteResult, error) {
	if s.Mode != ModeForm {
		return NoteResult{}, fmt.Errorf("%q is not a form automation", s.Name)
	}
	if err := s.Form.Validate(); err != nil {
		return NoteResult{}, err
	}
	if strings.TrimSpace(s.Body) == "" {
		return NoteResult{}, ErrEmptyBody
	}
	clean, err := s.Form.CheckValues(values)
	if err != nil {
		return NoteResult{}, err
	}
	name, err := s.Form.NoteName(clean)
	if err != nil {
		return NoteResult{}, err
	}
	dir, err := CleanDest(s.Form.Dest)
	if err != nil {
		return NoteResult{}, err
	}
	if dir == "" {
		dir = strings.Trim(currentDir, "/")
	}
	body := RenderForm(s.Body, clean) + "\n"
	tags := s.Form.NoteTags(clean)
	date := now.Format(dateLayout)

	for n := 1; n <= maxNameTries; n++ {
		base := name + ext
		if n > 1 {
			base = fmt.Sprintf("%s %d%s", name, n, ext)
		}
		rel := path.Join(dir, base)
		taken, err := st.Exists(rel)
		if err != nil {
			return NoteResult{}, err
		}
		if taken {
			continue
		}
		data, err := store.IntakeNote(base, store.KindUnset, "", date, body, tags)
		if err != nil {
			return NoteResult{}, fmt.Errorf("build note: %w", err)
		}
		act, err := st.Create(rel, data)
		if errors.Is(err, store.ErrExists) {
			continue
		}
		if err != nil {
			return NoteResult{}, fmt.Errorf("write note: %w", err)
		}
		return NoteResult{Rel: rel, Action: act}, nil
	}
	return NoteResult{}, intake.ErrNoFreeName
}
