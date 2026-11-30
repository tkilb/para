package automationsui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tkilb/para/internal/automations"
)

func (m Model) setClip(mode clipMode) (Model, Effect) {
	targets := m.targets()
	if len(targets) == 0 {
		return m, Effect{}
	}
	c := clipState{
		mode:      mode,
		srcStore:  m.store,
		srcRoot:   m.notebookRoot,
		filenames: make([]string, 0, len(targets)),
		set:       make(map[string]bool, len(targets)),
	}
	for _, s := range targets {
		c.filenames = append(c.filenames, s.Filename)
		c.set[s.Filename] = true
	}
	m.clip = c
	m.selected = nil
	m.visual = visualState{}
	return m, Effect{}
}

func (m Model) cancelClip() (Model, Effect) {
	m.clip = clipState{}
	return m, Effect{}
}

func (m Model) paste(overwrite, confirmed bool) (Model, Effect) {
	if m.clip.mode == clipNone || len(m.clip.filenames) == 0 {
		return m, Effect{Info: "Nothing to paste."}
	}
	sameNotebook := m.clip.srcRoot == m.notebookRoot
	cut := m.clip.mode == clipCut
	plan, err := automations.PlanPaste(m.clip.srcStore, m.store, sameNotebook, m.clip.filenames, cut, "")
	if err != nil {
		return m, Effect{Err: fmt.Errorf("paste: %w", err)}
	}
	if plan.Collisions > 0 {
		if !overwrite {
			return m, Effect{Err: fmt.Errorf("paste cancelled: %s here (P overwrites)", alreadyExist(plan.Collisions))}
		}
		if !confirmed {
			return m, Effect{Confirm: &Confirm{
				Prompt: fmt.Sprintf("Overwrite %s? Replaced automations go to the trash.", countAutomations(plan.Collisions)),
				Op:     OpOverwritePaste,
			}}
		}
	}
	if len(plan.Items) == 0 {
		m.clip = clipState{}
		if plan.Skipped > 0 {
			return m, Effect{Info: "Already in this notebook's .automations/."}
		}
		return m, Effect{Info: "Nothing was pasted."}
	}
	act, firstDst, err := automations.ExecutePaste(m.clip.srcStore, m.store, plan, cut)
	if err != nil {
		return m, Effect{Err: fmt.Errorf("paste failed: %w", err)}
	}
	m.clip = clipState{}
	m.keep = firstDst
	m = m.Reload()
	return m, Effect{Action: &act}
}

func (m Model) askDelete(op ConfirmOp) (Model, Effect) {
	targets := m.targets()
	if len(targets) == 0 {
		return m, Effect{}
	}
	verb := "Trash"
	if op == OpDelete {
		verb = "Permanently delete"
	}
	what := targets[0].Name
	if len(targets) > 1 {
		what = countAutomations(len(targets))
	}
	prompt := fmt.Sprintf("%s %s?", verb, what)
	if op == OpDelete {
		prompt += " This cannot be undone."
	}
	return m, Effect{Confirm: &Confirm{Prompt: prompt, Op: op, Danger: true}}
}

func (m Model) askRename() (Model, Effect) {
	s, ok := m.Selected()
	if !ok {
		return m, Effect{}
	}
	initial := strings.TrimSuffix(strings.TrimSuffix(s.Filename, ".md"), ".MD")
	return m, Effect{Prompt: &Prompt{
		Title:   "Rename automation",
		Initial: initial,
		Op:      OpRename,
	}}
}

// ApplyConfirm executes an accepted confirmation for the automations panel.
func (m Model) ApplyConfirm(op ConfirmOp) (Model, Effect) {
	m, eff := m.applyConfirm(op)
	return m.syncScroll(), eff
}

func (m Model) applyConfirm(op ConfirmOp) (Model, Effect) {
	switch op {
	case OpOverwritePaste:
		return m.paste(true, true)
	case OpTrash:
		targets := m.targets()
		if len(targets) == 0 {
			return m, Effect{}
		}
		act, err := automations.TrashInStore(m.store, targetFilenames(targets))
		if err != nil {
			return m.Reload(), Effect{Err: fmt.Errorf("trash failed: %w", err)}
		}
		m.selected = nil
		m.visual = visualState{}
		return m.Reload(), Effect{Action: &act}
	case OpDelete:
		targets := m.targets()
		if len(targets) == 0 {
			return m, Effect{}
		}
		if err := automations.DeleteInStore(m.store, targetFilenames(targets)); err != nil {
			return m.Reload(), Effect{Err: err}
		}
		m.selected = nil
		m.visual = visualState{}
		return m.Reload(), Effect{}
	}
	return m, Effect{}
}

// ApplyInput executes a text prompt submitted for the automations panel.
func (m Model) ApplyInput(op InputOp, text string) (Model, Effect) {
	m, eff := m.applyInput(op, text)
	return m.syncScroll(), eff
}

func (m Model) applyInput(op InputOp, text string) (Model, Effect) {
	switch op {
	case OpCreate:
		if strings.TrimSpace(text) == "" {
			return m, Effect{}
		}
		fn, act, err := automations.CreateInStore(m.store, "", text, automations.ModeNote)
		if err != nil {
			return m, Effect{Err: fmt.Errorf("create automation failed: %w", err)}
		}
		m.keep = fn
		m = m.Reload()
		editPath := filepath.Join(automations.Dir(m.notebookRoot), fn)
		return m, Effect{Action: &act, EditPath: editPath}
	case OpRename:
		s, ok := m.Selected()
		if !ok {
			return m, Effect{}
		}
		newFn, act, err := automations.RenameInStore(m.store, s.Filename, text)
		if errors.Is(err, automations.ErrUnchangedName) {
			return m, Effect{Info: "The name is unchanged."}
		}
		if err != nil {
			return m, Effect{Err: fmt.Errorf("rename automation: %w", err)}
		}
		m.keep = newFn
		m = m.Reload()
		return m, Effect{Action: &act}
	case OpSearch:
		q := strings.TrimSpace(text)
		if q == "" {
			return m, Effect{}
		}
		m.search = q
		m.jumpToMatch(1, true)
		return m, Effect{}
	case OpClearSearch:
		m.search = ""
		return m, Effect{}
	}
	return m, Effect{}
}
