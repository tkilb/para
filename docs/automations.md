# Automations: a guide for agents

Read this before you write, edit or debug an automation, or change the code
that runs them. It states what para does today, taken from the code and its
tests (`internal/automations`, `internal/config/automations.go`, `cmd/para`).
`README.md` is the user-facing description; this file is the exact one.

## What an automation is

An automation is one markdown file in the notebook's `.automations/` folder,
with a YAML frontmatter block and a body. Para lists it in the Automations
panel (`1`) and in the `ctrl+s` (or `ctrl+p`) picker, and runs it in one of four modes:

| `mode` | Uses AI | What it does |
| --- | --- | --- |
| `note` | yes | Runs the agent once, with no tools, on the selected note, and saves the answer as a new note beside it. |
| `interactive` | yes | Hands the terminal to a live agent session, started with the note in its first prompt. |
| `import` | yes | Imports the clipboard, a web page or a file into a folder of notes, using the body as extra instructions. |
| `form` | no | Opens a pop-up form and saves a new note from the answers and the body as a template. |

The folder name `.automations`, the config key `automations:` and the mode
names are fixed. The interface calls the panel "Automations".

## Where files live

- `<notebook>/.automations/<name>.md`, or one folder deep:
  `<notebook>/.automations/<folder>/<name>.md`. Nothing deeper is read.
- Only regular `.md` files up to 1 MiB are read. Hidden names (starting with
  `.`), other extensions and symlinks leaving the notebook are ignored.
- An automation is identified by its key, its path under `.automations/`, such
  as `wins/log.md`. The same file name may exist in different folders.
- Every `.md` file in the folder is listed, so never put a README or notes
  file there: it would show as a broken automation.
- A file that fails to parse (bad `mode`, bad frontmatter, no form fields) is
  still listed, so the user can fix or delete it; running it shows the error.

## File format

```markdown
---
name: summarize
description: Summarize the selected note
mode: note
---

Summarize the note below in five bullets.
```

| Key | Meaning |
| --- | --- |
| `name` | Display name. Defaults to the file name without `.md`. |
| `description` | One line shown beside the name in the panel and picker. Optional. |
| `mode` | `note`, `interactive`, `import` or `form`. Defaults to `note`. Case is ignored. |
| `dest`, `filename`, `tags`, `fields` | Form automations only (see below). |

- Unknown keys are ignored. Each of `name`, `description`, `mode`, `dest` and
  `filename` must be text.
- The body is the instructions (or, for `form`, the output template). An empty
  body is listed but cannot run: para says it has no instructions yet.
- Renaming or duplicating an automation in para keeps all its frontmatter and
  only updates `name`.

## Modes in detail

### `note`

- Needs a note selected in the PARA panel. The body is sent as instructions
  with this line and the note's text: `Note: <file name>`. Placeholders are not
  substituted; the body goes as written.
- Para prefixes fixed rules: output only the note body, no preamble, no code
  fence around the whole answer, and do not use tools to write files. A single
  outer ``` fence in the answer is stripped.
- The agent runs in an empty temporary directory, with the print-mode
  arguments from the config (claude by default: `-p --tools ""
  --disable-slash-commands`, prompt on stdin). Output over 4 MiB, or a run past
  the timeout (default 5 minutes), fails.
- The answer is saved beside the original as `<stem> YYYY-MM-DD HH-MM-SS.md`
  (`... 2.md` on a collision). The new note copies the original's `kind`,
  `source`, `tags` and `people`, and its `date` is today. `u` undoes it.
- Only one note automation runs at a time. `ctrl+x` cancels it: the agent is
  killed and no note is saved.

### `interactive`

- Starts the agent in the notebook's root folder with the prompt as its last
  argument: the body, then `Note: <path under the notebook>` and the note's
  text. A note over 64 KiB is left out, and the prompt tells the agent to read
  the file instead.
- If no note is selected, the prompt has only the body.
- The agent has whatever tools it normally has. Para saves its state before
  starting, and reloads the panels when the session ends.
- claude gets `--name "para: <automation>"` by default so the session is
  recognizable. `interactive_args` in the config can change this (below).

### `import`

- Asks for a source (blank is the clipboard, a URL is a web page, anything else
  is a file), then runs the agent over it and writes `inbox/IMPORT_<date>
  <topic>/` as described under "Importing with an agent" in `README.md`.
- It runs only when `digest.enabled: true` is set in the config: that setting
  is the user's consent to send imported content to the agent.
- The body adds instructions to para's built-in import prompt. If the body
  itself contains both `"notes"` and `"topic"`, it replaces that prompt
  entirely and must define the whole JSON answer. The reply format is a JSON
  schema that para puts in the prompt, then validates.
- Large sources are split and merged, as for the plain `I` import.

### `form`

No AI is involved. See the next section.

## Form automations

The frontmatter defines the input form and where the note goes; the body is the
note's template.

```markdown
---
name: pto
description: Log a PTO entry for a date or date range
mode: form
dest: areas/_employee-resources/time-off
filename: "PTO {{start}}{{#if end}} to {{end}}{{/if}}"
tags: [pto, "{{type}}"]
fields:
  - name: start
    label: Start date
    type: date
    required: true
    default: today
  - name: end
    label: End date
    type: date
    after: start
  - name: hours
    label: Hours per day
    type: number
    default: 8
  - name: type
    type: choice
    choices: [pto, sick, holiday, other]
  - name: reason
    type: textarea
---

# PTO {{start}}{{#if end}} to {{end}}{{/if}}

- **Type:** {{type}}
- **Hours per day:** {{hours}}

{{#if reason}}**Reason:** {{reason}}{{/if}}
```

### Keys

| Key | Meaning |
| --- | --- |
| `fields` | Required, at least one. The inputs, in order (below). |
| `filename` | Required. A template for the note's name, without `.md`. |
| `dest` | A folder relative to the notebook root, created if missing. It is always read as relative to the notebook root, so a leading or trailing `/` is ignored; `..` is refused. If absent, the note goes in the folder the PARA panel shows. |
| `tags` | A list of templates. Blanks and repeats (ignoring case) are dropped. |

### Field attributes

| Attribute | Meaning |
| --- | --- |
| `name` | Required. A letter, then letters, digits or `_`. Unique. Used as `{{name}}`. |
| `label` | Shown in the form. Defaults to the name. |
| `type` | `text` (default), `textarea` (several lines), `date` (`YYYY-MM-DD`), `number`, or `choice`. |
| `required` | The form refuses a blank value. |
| `default` | The starting value. A date field may use `today`. A choice defaults to its first choice. |
| `choices` | Required for `choice`: a list of values. The value must be one of them. |
| `after` | Only on a `date`: the name of another date field. When both are filled, this date may not be earlier than that one. |

A name that equals another date field's derived value (`start_year`,
`start_quarter` for a date field `start`) is refused.

### Template syntax

Used in `filename`, `tags` and the body:

- `{{name}}` becomes the field's value (trimmed). Blank gives nothing.
- `{{#if name}}text{{/if}}` keeps `text` only when the value is not blank.
  `text` may span lines and contain other `{{name}}` placeholders. It does not
  nest.
- Every `date` field also gives `{{name_year}}` (`2026`) and `{{name_quarter}}`
  (`2026-Q4`, calendar quarters), blank while the date is blank.
- Any other `{{word}}` stays as written.
- In `filename`, `/`, `\` and control characters become spaces, runs of spaces
  collapse, and a trailing `.md` is dropped. A newline from a `textarea` is
  kept in the body but flattened in the name.

### The note it writes

- Named `<filename>.md` in `dest`. A taken name gets `... 2.md`, `... 3.md`.
- Frontmatter: `uid`, `title` (the file name), `kind` (always blank: do not
  expect a kind), `source` (blank), `date` (**the day it was saved**, not any
  field's date), `tags`, `people: []`, `related: []`. The body is the rendered
  template.
- It is saved with undo (`u`).

### The form

- One box per field. `tab`, `shift+tab` and the arrows move; `enter` saves,
  except in a `textarea`, where `enter` is a new line and `ctrl+s` saves.
  `esc` cancels (it asks first if anything changed).
- `ctrl+d` opens a calendar on a focused date field (arrows move the day,
  `[` `]` the month, `t` today, `enter` picks); it does nothing elsewhere.
- A choice changes with `←`/`→` or by typing its first letters.
- A bad entry (missing required value, bad date or number, a choice that is not
  listed, an `after` date out of order) reopens the form with what was typed, a
  warning, and the field focused.
- Single-line values are limited to 500 characters, a `textarea` to 20,000.

## The AI command: `automations.agent`

In `~/.config/para/config.yaml` (absent means claude with the defaults):

```yaml
automations:
  agent:
    command: claude            # a name on the PATH, or a path
    args: ["-p", "--tools", "", "--disable-slash-commands"]  # print mode
    prompt: stdin              # stdin or arg
    interactive_args: ["--name", "para: {automation}"]
    timeout: 5m                # 1s to 1h
```

- `claude` (or a path ending in `claude`) has the defaults above. **Any other
  command must set `args`** (arguments that make it answer once and exit,
  ideally without tools); para knows no other tool's flags. `prompt` then
  defaults to `arg`.
- An argument that is exactly `{prompt}` is replaced by the prompt, and then
  stdin is not used. Without one, `prompt: arg` adds the prompt as the last
  argument and `prompt: stdin` sends it on stdin.
- `interactive_args` go before the prompt in an interactive session.
  `{automation}` and `{note}` in them are replaced by the automation's name and
  the note's path, cleaned of control characters. An empty list turns the claude
  default off.
- A note's text is untrusted input to the agent. Choose `args` that keep the
  tool from reading or writing files or running commands. Para cannot check
  that for a tool it does not know.
- If the command is not on the PATH, note, interactive and import automations
  show a warning naming it. Form automations never use it.

## Using them (keys)

- Panel `1`: `enter` or `→` opens a folder or runs an automation, `←` goes up,
  `a` creates one (a name ending in `/` makes a top-level folder), `r` renames,
  `d` trashes, `D` deletes, `x`/`y`/`p` cut, yank and paste (cut, open another
  folder and paste to move), `e` edits in `$EDITOR`, `c` copies the path, `/`
  searches. Full list in the in-app help (`?`) and `README.md`.
- `ctrl+s` or `ctrl+p` anywhere: a picker, one level at a time. `enter` on a folder opens
  it, `../` goes up, and typing filters that level.

## Writing a new automation

1. Pick the mode: use `form` for structured records that need no AI, `note` to
   transform one note, `interactive` for a conversation about a note, `import`
   to turn a big source into notes.
2. Create `<notebook>/.automations/[folder/]<name>.md` with the frontmatter and
   body above. Use short, lowercase `name`s. Give every automation a
   `description`.
3. For a `form`, keep field names simple, mark what a record must have as
   `required`, use `choice` for fixed vocabularies (they make good tags), and
   build the `filename` from values that are always filled. Wrap optional parts
   in `{{#if ...}}`.
4. Check it parses: open the panel (the badge shows the mode) or run
   `go test ./internal/automations/` after adding a case to the tests.
5. Do not write into a user's real notebook without being asked, and never
   touch their `config.yaml` without confirmation.

## Where the code is

| What | File |
| --- | --- |
| Frontmatter, parsing, modes | `internal/automations/automation.go` |
| Listing, loading, name and key checks | `internal/automations/store.go` |
| Create, rename, trash, paste, folders | `internal/automations/ops.go` |
| Form spec, validation, templates, derived dates | `internal/automations/form.go`, `formnote.go` |
| Running the agent, prompts | `internal/automations/runner.go` |
| `automations:` config | `internal/config/automations.go` |
| The panel | `internal/ui/automations/` |
| The form pop-up, the calendar | `internal/ui/automationform/`, `internal/ui/calendar/` |
| Wiring, picker, cancel key | `cmd/para/automations.go`, `automationform.go` |

Engine and config packages have table-driven tests; UI packages have none (see
`AGENTS.md`). When you change a format described here, change this file in the
same commit.
