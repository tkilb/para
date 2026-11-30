package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/tkilb/para/internal/automations"
	"github.com/tkilb/para/internal/ui/automationform"
	"github.com/tkilb/para/internal/ui/popup"
)

const discardFormPrompt = "Discard the entry you started?"

// openAutomationForm opens the pop-up form of a form automation. The note it saves goes
// to the automation's dest folder, or the folder PARA is showing when it has none.
func (m model) openAutomationForm(s automations.Automation) (model, tea.Cmd) {
	form, cmd := automationform.New(s.Name, s.Form.Fields, time.Now(), m.width, m.height)
	return m.showAutomationForm(s, form), cmd
}

func (m model) showAutomationForm(s automations.Automation, form automationform.Model) model {
	m.automationForm = &form
	m.automationFormSave = func(m model, v map[string]string) (model, tea.Cmd) {
		return m.saveAutomationForm(s, form, v)
	}
	return m
}

// saveAutomationForm validates the values and creates the note. A mistake puts the
// form back with what was typed and a warning, so nothing is lost.
func (m model) saveAutomationForm(s automations.Automation, form automationform.Model, v map[string]string) (model, tea.Cmd) {
	clean, err := s.Form.CheckValues(v)
	if err != nil {
		return m.reopenAutomationForm(s, form, v, err)
	}
	res, err := automations.CreateFormNote(m.store, s, clean, filepath.ToSlash(m.para.Dir()), time.Now())
	if err != nil {
		return m.reopenAutomationForm(s, form, v, err)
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

func (m model) reopenAutomationForm(s automations.Automation, form automationform.Model, v map[string]string, why error) (model, tea.Cmd) {
	focus := 0
	for _, f := range s.Form.Fields {
		if strings.HasPrefix(why.Error(), f.Title()+" ") {
			focus = form.FieldIndex(f.Name)
			break
		}
	}
	form, cmd := form.WithValues(v, focus)
	m = m.showAutomationForm(s, form)
	return m.notify(popup.Warning, capitalize(fmt.Sprintf("%s.", why))), cmd
}

// automationFormKey handles a key while an automation form is open: esc cancels (after
// asking when the form was changed), enter and ctrl+s save, and everything
// else edits the form.
func (m model) automationFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.automationForm.Picking() {
		f, cmd := m.automationForm.Update(msg)
		m.automationForm = &f
		return m, cmd
	}
	switch msg.String() {
	case "esc":
		if m.automationForm.Dirty() {
			return m.ask(discardFormPrompt, func(m model) model {
				m.automationForm, m.automationFormSave = nil, nil
				return m
			}), nil
		}
		m.automationForm, m.automationFormSave = nil, nil
		return m, nil
	case "enter", "ctrl+s":
		if msg.String() == "enter" && m.automationForm.InTextArea() {
			break // enter starts a new line; ctrl+s saves
		}
		v, onSave := m.automationForm.Values(), m.automationFormSave
		m.automationForm, m.automationFormSave = nil, nil
		return onSave(m, v)
	}
	f, cmd := m.automationForm.Update(msg)
	m.automationForm = &f
	return m, cmd
}
