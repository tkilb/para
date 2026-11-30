package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/tkilb/para/internal/skills"
	"github.com/tkilb/para/internal/ui/popup"
	"github.com/tkilb/para/internal/ui/skillform"
)

const discardFormPrompt = "Discard the entry you started?"

// openSkillForm opens the pop-up form of a form skill. The note it saves goes
// to the skill's dest folder, or the folder PARA is showing when it has none.
func (m model) openSkillForm(s skills.Skill) (model, tea.Cmd) {
	form, cmd := skillform.New(s.Name, s.Form.Fields, time.Now(), m.width, m.height)
	return m.showSkillForm(s, form), cmd
}

func (m model) showSkillForm(s skills.Skill, form skillform.Model) model {
	m.skillForm = &form
	m.skillFormSave = func(m model, v map[string]string) (model, tea.Cmd) {
		return m.saveSkillForm(s, form, v)
	}
	return m
}

// saveSkillForm validates the values and creates the note. A mistake puts the
// form back with what was typed and a warning, so nothing is lost.
func (m model) saveSkillForm(s skills.Skill, form skillform.Model, v map[string]string) (model, tea.Cmd) {
	clean, err := s.Form.CheckValues(v)
	if err != nil {
		return m.reopenSkillForm(s, form, v, err)
	}
	res, err := skills.CreateFormNote(m.store, s, clean, filepath.ToSlash(m.para.Dir()), time.Now())
	if err != nil {
		return m.reopenSkillForm(s, form, v, err)
	}
	m.history.Push(res.Action)
	m.para = m.para.Reload()
	m = m.refreshLinks()
	if p, ok := m.para.Reveal(res.Rel); ok {
		m.para = p
	}
	m.syncDirty = true
	return m.notify(popup.Info, "Saved "+filepath.ToSlash(res.Rel)+"."), nil
}

func (m model) reopenSkillForm(s skills.Skill, form skillform.Model, v map[string]string, why error) (model, tea.Cmd) {
	focus := 0
	for _, f := range s.Form.Fields {
		if strings.HasPrefix(why.Error(), f.Title()+" ") {
			focus = form.FieldIndex(f.Name)
			break
		}
	}
	form, cmd := form.WithValues(v, focus)
	m = m.showSkillForm(s, form)
	return m.notify(popup.Warning, capitalize(fmt.Sprintf("%s.", why))), cmd
}

// skillFormKey handles a key while a skill form is open: esc cancels (after
// asking when the form was changed), enter and ctrl+s save, and everything
// else edits the form.
func (m model) skillFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.skillForm.Picking() {
		f, cmd := m.skillForm.Update(msg)
		m.skillForm = &f
		return m, cmd
	}
	switch msg.String() {
	case "esc":
		if m.skillForm.Dirty() {
			return m.ask(discardFormPrompt, func(m model) model {
				m.skillForm, m.skillFormSave = nil, nil
				return m
			}), nil
		}
		m.skillForm, m.skillFormSave = nil, nil
		return m, nil
	case "enter", "ctrl+s":
		if msg.String() == "enter" && m.skillForm.InTextArea() {
			break // enter starts a new line; ctrl+s saves
		}
		v, onSave := m.skillForm.Values(), m.skillFormSave
		m.skillForm, m.skillFormSave = nil, nil
		return onSave(m, v)
	}
	f, cmd := m.skillForm.Update(msg)
	m.skillForm = &f
	return m, cmd
}
