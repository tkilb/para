package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/tkilb/para/internal/attach"
	"github.com/tkilb/para/internal/automations"
	"github.com/tkilb/para/internal/digest"
	"github.com/tkilb/para/internal/editor"
	"github.com/tkilb/para/internal/loader"
	"github.com/tkilb/para/internal/store"
	"github.com/tkilb/para/internal/textsafe"
	automationsui "github.com/tkilb/para/internal/ui/automations"
	"github.com/tkilb/para/internal/ui/para"
	"github.com/tkilb/para/internal/ui/picker"
	"github.com/tkilb/para/internal/ui/popup"
)

const (
	automationsPickerTitle = "Automations"
)

type automationNoteDoneMsg struct {
	store  store.Store
	result automations.NoteResult
	err    error
}

type automationInteractiveDoneMsg struct {
	err error
}

type automationEditDoneMsg struct {
	path string
	err  error
}

// Values of the rows in the automations picker: a folder, the "../" row (with
// the folder it leaves), and an automation (by key).
const (
	pickFolderValue = "dir:"
	pickUpValue     = "up:"
	pickKeyValue    = "key:"
)

// summonAutomations opens a fuzzy picker on the top level of .automations/.
func (m model) summonAutomations() (model, tea.Cmd) {
	return m.openAutomationPicker("", "")
}

// openAutomationPicker shows one level of .automations/: in a folder, a "../"
// row first, then the folders (top level only) and the automations. Typing
// filters that level only. highlight is the value to start on.
func (m model) openAutomationPicker(folder, highlight string) (model, tea.Cmd) {
	folders, loaded, err := automations.Browse(m.notebookPath(), folder)
	if err != nil {
		return m.notify(popup.Warning, capitalize(fmt.Sprintf("could not list automations: %s.", err))), nil
	}
	if folder == "" && len(folders)+len(loaded) == 0 {
		return m.notify(popup.Info, "No automations in .automations/ (focus [1] and press a to add one)."), nil
	}

	items := make([]picker.Item, 0, len(folders)+len(loaded)+1)
	if folder != "" {
		items = append(items, picker.Item{Label: "../", Detail: "up", Value: pickUpValue + folder})
	}
	for _, f := range folders {
		items = append(items, picker.Item{Label: textsafe.SingleLine(f) + "/", Detail: "folder", Value: pickFolderValue + f})
	}
	for _, s := range loaded {
		detail := fmt.Sprintf("[%s]", s.Mode)
		if s.Description != "" {
			detail += " " + textsafe.SingleLine(s.Description)
		}
		items = append(items, picker.Item{
			Label:  textsafe.SingleLine(s.Name),
			Detail: detail,
			Value:  pickKeyValue + s.Key,
		})
	}
	cursor := 0
	for i, it := range items {
		if it.Value == highlight {
			cursor = i
		}
	}

	title := automationsPickerTitle
	if folder != "" {
		title += " / " + textsafe.SingleLine(folder)
	}
	p, cmd := picker.New(title, items)
	p = p.KeepOrder().WithCursor(cursor)
	m.picker, m.pickerOp = &p, pickAutomation
	return m, cmd
}

// onAutomationChosen handles a row chosen in the picker: a folder opens, "../"
// goes up to the top level (on the folder it left), and an automation runs.
func (m model) onAutomationChosen(value string) (model, tea.Cmd) {
	switch {
	case strings.HasPrefix(value, pickFolderValue):
		return m.openAutomationPicker(strings.TrimPrefix(value, pickFolderValue), "")
	case strings.HasPrefix(value, pickUpValue):
		left := strings.TrimPrefix(value, pickUpValue)
		return m.openAutomationPicker("", pickFolderValue+left)
	}
	s, err := automations.Load(m.notebookPath(), strings.TrimPrefix(value, pickKeyValue))
	if errors.Is(err, automations.ErrEmptyBody) {
		return m.notify(popup.Warning, "That automation has no instructions yet. Focus [1] and press e to edit it."), nil
	}
	if err != nil {
		return m.notify(popup.Error, capitalize(fmt.Sprintf("could not load automation: %s.", err))), nil
	}
	return m.executeAutomation(s)
}

// executeAutomation dispatches the automation according to its mode.
func (m model) executeAutomation(s automations.Automation) (model, tea.Cmd) {
	if strings.TrimSpace(s.Body) == "" {
		return m.notify(popup.Warning, "That automation has no instructions yet. Press e to edit it."), nil
	}
	switch s.Mode {
	case automations.ModeImport:
		return m.openImportPromptForAutomation(s)
	case automations.ModeInteractive:
		return m.runInteractiveAutomation(s)
	case automations.ModeForm:
		return m.openAutomationForm(s)
	case automations.ModeNote:
		return m.runNoteAutomation(s)
	default:
		return m.runNoteAutomation(s)
	}
}

// runInteractiveAutomation launches the automations agent interactively with prompt & note pre-fed.
func (m model) runInteractiveAutomation(s automations.Automation) (model, tea.Cmd) {
	if m.agentErr != nil {
		return m.notify(popup.Warning, capitalize(m.agentErr.Error())+"."), nil
	}

	var noteRel, noteContent string
	if entry, ok := m.para.SelectedNote(); ok {
		noteRel = entry.Rel
		if p, err := m.store.Path(entry.Rel); err == nil {
			if data, err := os.ReadFile(p); err == nil {
				noteContent = string(data)
			}
		}
	}

	prompt := automations.BuildInteractivePrompt(s, noteRel, noteContent)
	cmd := m.agent.InteractiveCmd(m.notebookPath(), prompt, map[string]string{"automation": s.Name, "note": noteRel})

	m = m.saveOrWarn()
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return automationInteractiveDoneMsg{err: err}
	})
}

// finishAutomationInteractive handles terminal handover return.
func (m model) finishAutomationInteractive(msg automationInteractiveDoneMsg) (model, tea.Cmd) {
	m.para = m.para.Reload()
	m = m.refreshLinks()
	m.automations = m.automations.Reload()
	m.focus = panelPARA
	if msg.err != nil {
		m = m.notify(popup.Error, fmt.Sprintf("Agent interactive session exited with error: %s.", msg.err))
	}
	m, syncCmd := m.forceSync()
	return m, tea.Batch(tea.ClearScreen, syncCmd)
}

// runNoteAutomation executes the automation non-interactively and saves a timestamped note.
func (m model) runNoteAutomation(s automations.Automation) (model, tea.Cmd) {
	if m.agentErr != nil {
		return m.notify(popup.Warning, capitalize(m.agentErr.Error())+"."), nil
	}

	entry, ok := m.para.SelectedNote()
	if !ok {
		return m.notify(popup.Info, "Select a note to run this automation against."), nil
	}

	notePath, err := m.store.Path(entry.Rel)
	if err != nil {
		return m.notify(popup.Error, fmt.Sprintf("Could not find note: %s.", err)), nil
	}
	data, err := os.ReadFile(notePath)
	if err != nil {
		return m.notify(popup.Error, fmt.Sprintf("Could not read note: %s.", err)), nil
	}

	if m.automationRunning > 0 {
		return m.notify(popup.Info, "An automation is already running. Press ctrl+x to cancel it."), nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.automationCancel = cancel
	m.automationRunning++
	m.automationLabel = fmt.Sprintf("Running %s… (ctrl+x cancels)", s.Name)

	st := m.store
	nbRoot := m.notebookPath()
	runner := m.agent
	relPath := entry.Rel
	content := string(data)

	return m, func() tea.Msg {
		res, err := runner.RunNoteInStore(ctx, st, nbRoot, relPath, content, s, time.Now())
		return automationNoteDoneMsg{store: st, result: res, err: err}
	}
}

// finishAutomationNote handles completion of non-interactive automation execution.
func (m model) finishAutomationNote(msg automationNoteDoneMsg) (model, tea.Cmd) {
	m.automationRunning = max(m.automationRunning-1, 0)
	if m.automationRunning == 0 {
		m.automationLabel = ""
	}
	m = m.cancelAutomation() // release the run's context
	m.automationCancel = nil

	if msg.result.Action.Undo != nil {
		m.history.Push(msg.result.Action)
	}
	if errors.Is(msg.err, context.Canceled) {
		return m.notify(popup.Info, "Automation cancelled."), nil
	}
	if msg.err != nil {
		return m.notify(popup.Error, fmt.Sprintf("Automation failed: %s.", msg.err)), nil
	}

	if msg.store == m.store {
		m.para = m.para.Reload()
		m = m.refreshLinks()
		if p, ok := m.para.Reveal(msg.result.Rel); ok {
			m.para = p
		}
		m.focus = panelPARA
		m.syncDirty = true
	}

	return m.notify(popup.Info, fmt.Sprintf("Created note %s.", filepath.Base(msg.result.Rel))), nil
}

// openImportPromptForAutomation prompts for input source to import using a custom automation prompt.
func (m model) openImportPromptForAutomation(s automations.Automation) (model, tea.Cmd) {
	if m.importing > 0 {
		return m.notify(popup.Info, "An import is already running."), nil
	}
	inbox, _ := m.store.Path("inbox")
	label := fmt.Sprintf("Import with %s · Blank: clipboard · URL: web page · else: file", s.Name)
	in, cmd := m.openInput(&para.Prompt{Title: "Import with " + s.Name, Label: label})
	clipImage, hasClipImage := attach.ProbeClipboard(context.Background(), m.imageClip)
	in.hint = func(text string) string {
		if hasClipImage && loader.Classify(text).Kind == loader.Clipboard {
			return clipImage
		}
		if hint, ok := attach.ProbeFile(text, inbox); ok {
			return hint
		}
		return loader.Describe(text, inbox, clipboard.ReadAll)
	}
	in.complete = func(text string) (string, []string) { return loader.Complete(text, inbox) }
	in.accept = func(m model, text string) (model, tea.Cmd) {
		return m.startImportWithAutomationPrompt(text, inbox, s.Body, s.Name)
	}
	in.refresh()
	m.input = in
	return m, cmd
}

func (m model) startImportWithAutomationPrompt(text, inbox, customPrompt, automationName string) (model, tea.Cmd) {
	if m.importing > 0 {
		return m.notify(popup.Info, "An import is already running."), nil
	}
	if res, handled, err := attach.Import(context.Background(), m.store, m.imageClip, m.para.Dir(), text, inbox, time.Now()); handled {
		return m.finishImage(res, err), nil
	}
	if !m.digest.Enabled {
		return m.notify(popup.Info, importOffNotice), nil
	}
	in := loader.Classify(text)
	fetcher := m.fetcher
	load := func(ctx context.Context) (loader.Source, error) {
		switch in.Kind {
		case loader.Clipboard:
			return loader.ReadClipboard(clipboard.ReadAll)
		case loader.Web:
			return loader.ReadURL(ctx, fetcher, in.Value)
		}
		return loader.ReadFile(loader.ResolveFile(in.Value, inbox))
	}
	return m.runImportWithCustomPrompt("Importing ("+automationName+")…", customPrompt, func(ctx context.Context, dg digest.Digester, st store.Store, kind store.Kind) (digest.Result, error, bool) {
		src, err := load(ctx)
		if err != nil {
			return digest.Result{}, err, true
		}
		res, err := digest.Import(ctx, st, time.Now(), kind, dg, src)
		return res, err, false
	})
}

// automationsKey handles keys when the [1] Automations panel is focused.
func (m model) automationsKey(msg tea.KeyMsg) (model, tea.Cmd) {
	var eff automationsui.Effect
	m.automations, eff = m.automations.Update(msg)
	return m.applyAutomationsEffect(eff)
}

func (m model) applyAutomationsEffect(eff automationsui.Effect) (model, tea.Cmd) {
	if eff.Action != nil {
		m.history.Push(*eff.Action)
		m.syncDirty = true
	}
	if eff.Info != "" {
		m = m.notify(popup.Info, eff.Info)
	}
	if eff.Warn != "" {
		m = m.notify(popup.Warning, eff.Warn)
	}
	if eff.Err != nil {
		m = m.notify(popup.Error, capitalize(eff.Err.Error())+".")
	}
	if eff.Leave {
		m.focus = panelPARA
	}
	if eff.CopyPath != "" {
		if err := m.writeClipboard(eff.CopyPath); err != nil {
			m = m.notify(popup.Error, capitalize(fmt.Sprintf(
				"could not copy to the clipboard: %s (it needs pbcopy on macOS, or xclip, xsel or wl-copy on Linux).", err)))
		} else {
			m = m.notify(popup.Info, "Copied "+eff.CopyPath)
		}
	}
	if eff.Execute != nil {
		return m.executeAutomation(*eff.Execute)
	}
	if eff.EditPath != "" {
		return m.openAutomationEditor(eff.EditPath)
	}
	if eff.Prompt != nil {
		return m.openAutomationsInput(eff.Prompt)
	}
	if eff.Confirm != nil {
		op := eff.Confirm.Op
		m = m.askDanger(eff.Confirm.Prompt, eff.Confirm.Danger, func(m model) (model, tea.Cmd) {
			var nextEff automationsui.Effect
			m.automations, nextEff = m.automations.ApplyConfirm(op)
			return m.applyAutomationsEffect(nextEff)
		})
	}
	return m, nil
}

func (m model) openAutomationsInput(p *automationsui.Prompt) (model, tea.Cmd) {
	in, cmd := m.openInput(&para.Prompt{
		Title:       p.Title,
		Label:       p.Label,
		Initial:     p.Initial,
		Placeholder: p.Placeholder,
		Inline:      p.Inline,
	})
	op := p.Op
	cancelOp := p.CancelOp
	in.accept = func(m model, text string) (model, tea.Cmd) {
		var eff automationsui.Effect
		m.automations, eff = m.automations.ApplyInput(op, text)
		return m.applyAutomationsEffect(eff)
	}
	if cancelOp != 0 {
		in.cancel = func(m model) (model, tea.Cmd) {
			var eff automationsui.Effect
			m.automations, eff = m.automations.ApplyInput(cancelOp, "")
			return m.applyAutomationsEffect(eff)
		}
	}
	m.input = in
	return m, cmd
}

func (m model) openAutomationEditor(path string) (model, tea.Cmd) {
	cmd, err := editor.Command(path, os.Environ())
	if err != nil {
		return m.notify(popup.Error, fmt.Sprintf("Could not open editor: %s.", err)), nil
	}
	m = m.saveOrWarn()
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return automationEditDoneMsg{path: path, err: err}
	})
}

func (m model) finishAutomationEdit(msg automationEditDoneMsg) (model, tea.Cmd) {
	m.automations = m.automations.Reload()
	m.syncDirty = true
	if msg.err != nil {
		m = m.notify(popup.Error, fmt.Sprintf("Editor exited with error: %s.", msg.err))
	}
	return m, tea.ClearScreen
}

// cancelAutomation stops the running note automation, if there is one. The
// agent command is killed, and the run ends with "Automation cancelled."
func (m model) cancelAutomation() model {
	if m.automationCancel != nil {
		m.automationCancel()
	}
	return m
}
