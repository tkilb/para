# para

[![Build](https://github.com/tkilb/para/actions/workflows/build.yml/badge.svg)](https://github.com/tkilb/para/actions/workflows/build.yml)

A terminal note browser for a folder of markdown notes, written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea). It is modeled on [lazytask](https://github.com/tkilb/lazytask): a [lazygit](https://github.com/jesseduffield/lazygit)-style panel layout, with a [Yazi](https://yazi-rs.github.io/)-style file browser for the notes.

Notes are plain markdown files with YAML properties, so a notebook opens unchanged in Obsidian or any editor. Notes are organized with [PARA](https://fortelabs.com/blog/para/) (Projects, Areas, Resources, Archives) plus an Inbox for new material, and every note has a **kind** that says how far it can be trusted.

> **Windows is not supported.** Not in CI, not in releases, not in the install script.

## Install

Linux and macOS only.

```bash
curl -fsSL https://raw.githubusercontent.com/tkilb/para/main/scripts/install.sh | bash
```

This downloads the latest release for your OS and architecture, checks its checksum, and installs it to `~/bin` (set `INSTALL_DIR=/some/path` to change that). Make sure the directory is on your `PATH`.

To build from source (Go 1.25 or newer):

```bash
make build      # writes ./para
make install    # builds, then copies it to ~/bin
make test       # go test ./...
```

`para version` prints the version.

## Setup

para reads `~/.config/para/config.yaml`. The only required key is the list of notebooks, each a folder of notes:

```yaml
notebooks:
  - ~/Notes/work
  - ~/Notes/personal
retention:
  daily: 30d        # optional, default 30d
ui:
  mouse: true       # optional, default true
digest:             # optional: the agentic import (see Importing with an agent)
  enabled: true     # off by default
automations:             # optional: the AI command that runs automations (see Automations)
  agent:
    command: claude # any command-line AI tool; default claude
sources:            # optional: the sources the Add Note form offers
  - adhoc
  - meeting
  - conversation
kinds:              # optional: restyle kinds or add your own (see Kinds)
  - name: fact
    color: "#2ea043"
  - name: recipe
    color: "#ff8800"
    meaning: Something to cook
    badge: cook
link_types:         # optional: pills for link notes by address (see Link pills)
  - badge: GLAB
    color: "#fc6d26"
    match: [gitlab.com, gitlab.*]
```

- **`notebooks`**: the first available entry opens on the first run, and after that the notebook you used last. A path that is not an existing folder is listed as unavailable and cannot be opened. `~` is expanded.
- **`retention.daily`**: how long archived daily notes are kept, a whole number of days followed by `d`.
- **`ui.mouse`**: set to `false` to turn the mouse off.
- **`~/.config/para/templates/`**: note templates, found by their place and never named in `config.yaml`. A notebook uses the subfolder named after its folder: notebook `~/Notes/work` uses `templates/work/`. `.md` files directly in `templates/` are shared by every notebook, and a notebook's template of the same name overrides the shared one. Other notebooks' subfolders are never seen.
  - **`daily.md`** makes each new daily note (`b`, `t` and `T`). It is looked up as `templates/<notebook>/daily.md`, then `templates/daily.md`, so an existing setup keeps working. The new note keeps the template's properties and text but gets its own `uid`, the day's date and its file name as the title. If the template is an example of one day, with that day in its `date` property, that date and the weekday written after it (such as `(Monday)`) are replaced by the new day's wherever they appear; or write `{{date}}` and `{{weekday}}` where the day goes, and only those are replaced. A daily that exists is never changed. If the template cannot be read, you get a warning and an empty daily. `daily` is never offered in the template pickers.
  - **Every other template** is offered in the Add Note form (`A`) and appended with `ctrl+t`. Its properties are only used to pre-fill the Add Note form (`kind`, `source`, `tags`); appending drops them. Its body may use exactly `{{date}}` (YYYY-MM-DD), `{{weekday}}` (such as Monday) and `{{title}}` (the note's name, or the title typed in the Add Note form; left as written while that is blank). Any other `{{word}}` stays as written, and there is no example-day replacement. A template with no body, or one that cannot be read, gives a warning and changes nothing.
- **`digest`**: the agentic import, off until `enabled: true`. The other keys are `command` (default `claude`), `model` (default `sonnet`), `timeout` (default `5m`, at most `1h`), `prompt` and `merge_prompt` (optional files that replace the built-in import and merge prompts; by default neither is set). See Importing with an agent.
- **`sources`**: up to 40 characters each, distinct ignoring case. Without it the list is adhoc, meeting, conversation, email, web, document.

A notebook needs no particular layout. These folders are used and created when first needed:

```
inbox/          new material
  _daily/       daily notes (YYYY-MM-DD.md)
projects/
areas/
resources/
archives/
  _daily/       archived daily notes
.para/      hidden: the trash (see Syncing)
```

Where para keeps its own state (your position in each notebook and the last notebook) is `~/.local/state/para/state.db`, or `$XDG_STATE_HOME/para`, or the folder in `PARA_STATE_DIR`. It is outside the notebooks.

## Syncing and version control

**Exclude `.para/` from sync and version control.** Trashing a note with `d` moves it to `.para/trash/` inside the notebook so that `u` can undo it, and that folder is not cleaned up automatically. Sync tools and git would otherwise pick it up. For git, add this line to the notebook's `.gitignore`:

```
.para/
```

para never edits files other than your notes, `.para-marks`, and notebook automations in `.automations/`, so it does not add that line for you. Obsidian already hides folders that start with a dot. The other files para keeps in a notebook are `.para-marks` (your marks, one note uid per line), described under `m` `m`, and `.automations/` (notebook automations and prompts, described under Automations). Unlike `.para/`, `.automations/` is tracked by git and travels with the notebook. Positions live outside the notebook.

## The screen

| Key | Panel | What it shows |
| --- | --- | --- |
| `1` | **Automations** | Notebook automations (prompts and forms), stored as markdown files in the notebook's `.automations/` folder and configured under `automations:` in the config file: compact at 1 line when unfocused; expands to 7-10 rows with nvim-like scrolloff when focused. |
| `2` | **PARA** | Five tabs (Inbox, Projects, Areas, Resources, Archives), each a folder browser. Only the selected tab is spelled out. Inside a folder, the first row is its path, with a dividing line under it. A `link` note whose `source` points at Figma, Jira or Confluence also shows a filled `FIGM`, `JIRA` or `CONF` pill between its `link` badge and its name. |
| `3` | **Related** | What the selected note references and what references it, from its `related` property. |
| `0` | **Content** | The selected note's text, with a cursor line. |
| `4` | **Info** | The note's kind, source, date, tags, people and any other properties. |
| | Title | The note's title, led by its kind badge. Not focusable. |

When the terminal is short (under 24 rows above the status bar), only PARA and Content are drawn, each the full height; the `[1]` pane, Title, Related and Info return when there is room, and `Tab` and the number keys skip the hidden ones. Move between panels with `0`-`4` or `Tab`/`Shift+Tab`. The open notebook's name is shown in the status bar. When the notebook is in a git repository, the name is followed by its git state with no space, such as `work(629,2↑3↓)`: `629` (red) is the files changed, added or removed since the last commit; `↑` (orange) is commits to push and `↓` (blue) is commits to pull, each shown only when it needs syncing. With an upstream, nothing to sync and nothing uncommitted, a green `✓` is shown, such as `work(✓)`; with uncommitted files and nothing to sync, only the count is shown, such as `work(40)`. Without an upstream only the uncommitted files are shown, such as `work(629)`, or a yellow `✓` when everything is committed, since there is nothing to compare with. Nothing is shown outside a repository. It reads local git state only, so `↓` is as of your last fetch; it is read at startup, when you switch notebooks, on `ctrl+l` and when you leave lazygit, and again after notes change (an edit, a new note, a move, a delete and so on) or the terminal regains focus, at most once every 60 seconds, so a burst of changes costs one read. Press `?` for the full key list of the focused panel. In that list, `/` searches the keys and descriptions (`n` and `N` step through matches).

### Kinds

Every note has one kind, stored in its `kind` property and shown as a badge:

| Kind | Meaning |
| --- | --- |
| `fact` | Accurate information |
| `rumor` | Unconfirmed information |
| `proposal` | Documented desired outcome, which may not reflect reality |
| `fossil` | Is or was true, but may have drifted |
| `idea` | A loose thought |
| `draft` | Incomplete, still being revised |
| `link` | A link to a web page, saved by its address (the `source`) |

Add your own kinds, or change how these look, with the `kinds` list in the config file. Each entry needs a `name`; `color` is a hex value such as `#ff8800`, `meaning` is a short description shown in the pickers, and `badge` is up to four characters for the PARA list (an added kind defaults to the first four letters of its name). An entry named like a built-in kind (`fact`, `link` and so on) changes that kind; any other name adds one. The pickers list the kinds in the order of your `kinds` list, followed by any built-in kinds you did not list, in their usual order. Built-in kinds cannot be removed. A note whose kind is not in the list reads as unset and is left alone, so nothing is lost if you remove one.

**Link pills.** A `link` note whose `source` matches a link type shows that type as a filled pill between its badge and its name. `FIGM` (Figma), `JIRA` and `CONF` (Confluence) are built in. Add or change types with the `link_types` list: `badge` is one to four characters, `color` a hex value such as `#fc6d26`, and `match` a list of patterns. A pattern is a host with an optional path: `figma.com` matches that host and its subdomains, `atlassian.net/wiki` only addresses under `/wiki`, and `jira.*` any host whose first label is `jira`. Your entries are tried first, in order, then the built-in types. An entry with a built-in badge (`FIGM`, `JIRA`, `CONF`) replaces that type's patterns and color, and may give only a color to keep its patterns. A built-in type cannot be removed. When a note has several sources, the first one that matches decides.

## Keys

Every long list (the PARA panel, the finders, the text search and the pickers) scrolls with a margin: the cursor moves inside the window and the list scrolls only when it comes within three rows of the top or bottom, until the list ends.

**Anywhere**

| Key | Action |
| --- | --- |
| `q` / `ctrl+c` | Quit |
| `+` | Zoom the focused panel to full screen, or back |
| `?` | Help for the focused panel |
| `0`-`4`, `Tab` | Focus a panel |
| `B` | Choose the notebook to open |
| `ctrl+f` | Find a note, image or PDF by path (fuzzy). Images (`.png`, `.svg`) and PDFs, loose or bundled with a note, are listed with their extension, such as `projects/deep/scan.pdf`; the text search (`ctrl+/`) still covers notes only. Results are ranked: the whole file name, then names that start with what you typed, then names where it starts a word, then names that contain it, then scattered letters in the name, then matches only in a folder; shorter names first. With several words, the note with more of them in its file name comes first, however well the others match the folders. The folders are drawn grey Above the list are the same filters as the text search: **Space**, **Kind** and **Dir** (with its folder dropdown), and `ctrl+f` opens the **Filters** popup with **Modified since** and **_source.md** (hidden at first). The Modified since choice shows in the top right border of the list. `tab` moves between the query and the boxes. The finder starts on All, not on the folder PARA shows. With nothing typed the notes sit under the same headings as Marks: the space (Inbox, Projects, Areas, Resources, Archives), then the top folder inside it; typing keeps the headings, with the group of the best match first and the matches ranked inside each group. `ctrl+t` toggles between this tree view and a flat list, one row per note with its full path and no headings; the choice is kept, for Recent notes too, until para closes. |
| `R` | Recent notes: the 200 notes, images and PDFs changed most recently (by file modification time), newest first, each with how long ago it changed. It has the same Space, Kind and Dir boxes and `ctrl+f` filters popup as Find note, and the 200 are taken after the filters. Typing narrows them by fuzzy match: a word found whole in the name ranks first, newest first among those, then letters scattered across the name, then a match only in a folder. With nothing typed the notes sit under the Marks headings, ordered by their newest note, newest first inside each; typing keeps them, the group of the best match first. `ctrl+t` toggles the flat list of full paths, newest first, as in Find note. `enter` jumps to the note, `esc` closes |
| `ctrl+/` or `F` | Search text in the notes of the notebook, as grep -i does, limited by three filters above the list: **Space** (All or one of the five PARA folders), **Kind** (All, one kind, or `unset` for notes with none) and **Dir** (a path inside the space; from the notebook root when the space is All). Space and Dir start at the folder PARA shows; Kind starts at All. `tab` / `shift+tab` move between the query, Space, Kind and Dir; in Space and Kind, `←` `→` or `space` change it, and changing the Space clears the Dir. In Dir, the folders that could come next drop down under the box. `↓` `↑` choose one and `enter` puts it in with a `/`; with none chosen, `enter` opens the note as usual. `tab` always moves to the next field. `ctrl+w` in Dir deletes the last folder name (`a/b/c` becomes `a/b/`) and `ctrl+u` clears the whole field, so `ctrl+u` does not scroll the preview there. Type words: type words, and every line holding all of them, exactly and ignoring case, is listed with its note, line and column and a preview of the note beside it. `↑` `↓` move, `pgup` `pgdown` page, `ctrl+d` `ctrl+u` scroll the preview, `ctrl+f` opens a **Filters** popup with **Modified since** (anytime, 7, 14, 30, 60 or 90 days, by the file's modification time), shown in the top right border of the list and **_source.md**, the full transcripts of an import, which are hidden when the search opens (`↑` `↓` pick a row, `←` `→` or `space` change it, `esc` closes; the choices stay until the search closes), `enter` opens the note at the line, `esc` cancels |
| `s` | Open the scratch pad, `_scratch.md` in the notebook root, in `$EDITOR` (always edit mode; the editor creates the file when you save) |
| `M` | Search the marked notes by name in a popup. Notes are listed under their top folder (orange) and second folder (blue); a note directly in a folder has no second heading. When the selected note is marked, it is highlighted in the middle of the list. `enter` jumps to the note |
| `A` | Add Note: add a note in the folder PARA shows |
| `I` | Import the clipboard, a web page or a file with the agent; on an `IMPORT_` folder, run that import again. An image (on the clipboard, or an image file) is saved as a PNG instead, with no agent and even when the import is off (see Images) |
| `U` | Clip a web page |
| `o` | Open the web address in the selected note's `source` in the browser; on an image or an image tab, open the image in the system's preferred viewer |
| `ctrl+y` | Glossary: fuzzy-pick a term from `glossary.yaml` in the notebook root (listed alphabetically by term, ignoring case, whatever order the file has), a YAML mapping of term to definition (for example `PARA: Projects, Areas, Resources, Archive`). A term with several meanings, such as a three letter acronym, holds a list (`NAM:` then `- National Account Manager` and `- Not Actual Mileage` on indented lines) and shows as one row per meaning; adding a term that exists adds another meaning, and only an identical term and definition is refused. Typing also searches the definitions: a match in the term ranks first, then one in the first line of the definition, then one in the rest of it (whole text, ignoring case). `enter` shows the whole definition; `ctrl+n` adds a term, `ctrl+e` edits the highlighted one and `ctrl+x` deletes it (that meaning only, after a confirmation; `u` does not undo it). A new or edited term opens `$EDITOR` on a short buffer, as lazytask does: a `Term:` line, then `Definition:` with the text after it, which may run over as many lines as you like. Save and quit to store it; an empty definition is stored as blank, a buffer with no term is refused, and an editor that exits with an error cancels the edit. A Definition pane under the list shows the whole wrapped definition of the highlighted term, with the first line break doubled so the first line stands apart. Comments and the order of the other terms in the file are kept. A missing file is an empty glossary, created by the first add; a file that is not a mapping of text or lists of text is left untouched and reported |
| `ctrl+t` | Append a template to the end of the selected note (choose it in a picker; `u` undoes it) |
| `ctrl+x` | Cancel the running note automation (the agent command is stopped and no note is saved) |
| `ctrl+s` or `ctrl+p` | Summon automations (the picker shows one level at a time: `enter` on a folder opens it, `../` goes back up, and typing filters that level): choose a notebook automation to run on the selected note (`mode: note`), interactively (`mode: interactive`), as a custom import (`mode: import`), or through a pop-up form (`mode: form`) |
| `b` / `t` / `T` | Open yesterday's / today's / tomorrow's daily note |
| `u` / `ctrl+r` | Undo / redo |
| `ctrl+g` | Open [lazygit](https://github.com/jesseduffield/lazygit) in the open notebook's folder, so a commit needs no `cd`. para hands the terminal over until you quit lazygit, then refreshes from disk and re-reads the git state in the status bar. lazygit must be on your `PATH` |
| `ctrl+l` | Refresh from disk |
| `ctrl+z` | Suspend |

**Folders.** Automations can sit in folders under `.automations/`, one level deep, such as `.automations/wins/log.md`. In the Automations panel, `enter` or `→` opens a folder and `←` goes up (at the top level `←` returns to PARA, and `esc` always does). A name ending in `/` in the new prompt (`a`) makes a folder, at the top level only; `r` renames the folder under the cursor, and `d` or `D` trashes or deletes it with everything in it (`u` undoes a trash). New automations go in the folder you are viewing. To move automations, cut them with `x`, open the other folder and paste with `p`; yank and paste copies them, and a copy onto a taken name becomes `name_1`. The `ctrl+s` (or `ctrl+p`) picker browses the same folders. The panel title shows the folder (`1 Automations / wins`). Each panel keeps its own folders: nothing moves between the Automations panel and PARA.

The exact formats, for people and agents writing automations, are in `docs/automations.md`.

**Form automations.** An automation with `mode: form` opens a pop-up form like Add Note and saves a new note from the answers. Its frontmatter defines the input form; its body is the note template:

```yaml
---
name: pto
mode: form
dest: areas/hr/time-off          # folder from the notebook root, created if missing; omit to use the folder PARA shows
filename: "PTO {{start}}{{#if end}} to {{end}}{{/if}}"
tags: [pto, "{{type}}"]          # may use placeholders; blanks and repeats are dropped
fields:
  - name: start                  # letters, digits and _; used as {{start}}
    label: Start date            # optional; defaults to the name
    type: date                   # text (default), textarea (multi-line), date (YYYY-MM-DD), number or choice
    required: true
    default: today               # "today" works for a date field
  - name: type
    type: choice
    choices: [pto, sick, holiday, other]
---
PTO {{type}} from {{start}}.
```

`{{field}}` is replaced by the answer, and `{{#if field}}text{{/if}}` keeps its text only when the answer is not blank. Any other `{{word}}` stays as written. Every `date` field also provides `{{name_year}}` (`2026`) and `{{name_quarter}}` (`2026-Q4`, by calendar quarter), blank while the date is blank, for names, tags and text. A date field may set `after: start` (another date field's name) so that, when both are filled, it cannot be earlier than that field. A `textarea` field is a taller box where enter starts a new line (`ctrl+s` saves). On a date field, `ctrl+d` opens a calendar (arrows move the day, `[` and `]` the month, `t` is today, enter picks, esc closes); it does nothing on other fields. A taken file name gets a number (`PTO 2026-12-24 2.md`), `u` undoes the new note, and the note has no kind.

**The automation agent.** Note automations (`mode: note`), import automations (`mode: import`) and interactive automations (`mode: interactive`) run the command in `automations.agent`. Para holds no tool-specific flags except the default for `claude`, which is `-p --tools "" --disable-slash-commands` with the prompt on stdin. For any other command, list the arguments yourself:

```yaml
automations:
  agent:
    command: mytool                 # a name on the PATH or a path
    args: [--print, --no-tools]     # required for a command other than claude: make it answer once and exit
    prompt: arg                     # stdin or arg (default arg for a command other than claude); {prompt} in args marks where an arg prompt goes, else it is added last
    interactive_args: [chat, --title, "para: {automation}"]  # before the prompt for an interactive automation; {automation} and {note} are replaced; default for claude: [--name, "para: {automation}"], else none
    timeout: 5m                     # 1s to 1h, default 5m
```

To keep an interactive session from being mistaken for an ordinary AI pane, para names it: claude gets `--name "para: <automation>"` by default, which claude shows in its prompt box and the terminal title for the whole session. For another tool, put its own naming flag in `interactive_args`, using `{automation}` or `{note}`. Only one note automation runs at a time. An interactive automation puts the selected note's text in its first prompt; a note over 64 KiB is left out and the agent is told to read the file instead. A note's text is untrusted, so choose `args` that keep the tool from reading or writing files and running commands; para cannot check that for a tool it does not know. If the command is not on the PATH, those automations show a warning that names it. An import automation asks the agent to reply with JSON in a schema given in the prompt. The plain `I` import still uses the `digest` section.

In every picker, type to narrow the list (words separated by spaces must all match), move with `↑`/`↓`, page with `pgup`/`pgdown` or `ctrl+u`/`ctrl+d`, choose with `enter`, cancel with `esc`.

**PARA**

| Key | Action |
| --- | --- |
| `↑` `↓` | Move |
| `←` / `→` or `enter` | Go to the parent folder / open a folder or note. On a note with bundled images, `enter` goes into its images folder (see Images) and `→` moves to its Content |
| `g` `g` / `G` | First / last entry |
| `ctrl+u` `ctrl+d` or `pgup` `pgdown` | Page up / down |
| `[` `]` | Previous / next tab, stopping at Inbox and Archives instead of wrapping |
| `space` | Select and move down |
| `v` / `V` | Select / unselect a range as you move |
| `ctrl+a` | Select all |
| `y` / `x` | Yank / cut into a buffer that lasts while you move between folders (`Y` / `X` clear it) |
| `c` | Copy the full path of the selected folder or file to the system clipboard |
| `p` / `P` | Paste / paste over |
| `d` / `D` | Move to the trash / delete permanently |
| `a` | New note, dated today (end the name with `/` for a folder) |
| `r` | Rename, updating references in other notes |
| `K` | Set the kind |
| `m` `m` | Press `m` twice in a row to mark the selected note with an orange bullet in the first column of its row (a selected, yanked or cut row shows its bar instead), or clear the mark. Notes only. A mark follows the note's `uid` (one is added to the note when it has none) and is kept in `.para-marks`, a hidden file at the notebook root, so marks travel with the notebook (git sync, backups). Marks an older para kept in the state database move into that file the first time the notebook opens |
| `e` | Edit in `$EDITOR`. With vi, vim or nvim the cursor starts 2 lines below the frontmatter; para adds blank lines to the file first if they are missing |
| `/` then `n` / `N` | Search names, then step through the matches |
| `.` | Show hidden files |

**Content**: `↑` `↓` move the cursor line, `space` picks lines, `v`/`V` select a range, `ctrl+d` and `ctrl+u` move half a page (`pgdown` and `pgup` a whole page), `{` and `}` jump between paragraphs, `ctrl+a` selects all, `m` switches between the rendered Markdown view and plain text (the rendered view has a cursor row that keeps your place, and is read-only: `space`, `v`, `V`, `ctrl+a` and `y` leave it for plain text so lines can be picked), `y` copies the selection (or the line) to the system clipboard, `e` edits the note in `$EDITOR`, `r` renames it, and `enter` extracts the selection into a new Inbox note, after you choose its kind. **Related**: `enter` jumps to the note, `l` adds a reference, `d` removes one.

The mouse works too: click a panel to focus it, click a row, tab or Content line to select it, and use the wheel to move. While a popup is open, only the wheel (in lists) and a click to dismiss a notice do anything, so a stray click never discards what you typed. Mouse reporting changes native text selection in most terminals: hold `Shift` (or `Option` on macOS) while dragging to select text.

## Capturing notes

New material lands in the Inbox as a note with a `uid`, `title`, `kind`, `source`, `date`, `tags`, `people` and `related`.

**Property standard.** Every note follows one order: `uid`, `title`, `kind`, `source`, `date`, `tags`, `people`, then any other properties as they were, then `related` last. para applies it to every note it creates and to every note you view or open. Viewing a note adds any missing standard property (empty, never guessed), sets the title to the file name, puts the properties in order, and writes the file only when something changed. Your other properties and the text are kept, and a note whose properties cannot be parsed is left as it is.

- **`A` Add Note** opens a form for the title, body, kind, source, optional source, tags and people, and saves the note in the folder PARA is showing (`para add` still saves to the Inbox). When the notebook has templates (see Setup) the form also has a **Template** field, `none` by default; choosing one fills the body with the template's text and sets the kind, source and tags the template has, and you can still edit everything. **Source** is an arrow picker (`←`/`→`) for one of your `sources`. **Optional source**, beside it, takes any additional sources as comma separated free text, so a note can have several (such as `slack` and `link`); Source takes only the width its longest choice needs and Optional source the rest. One source is saved as plain text in `source`; two or more are saved as a list. `o` opens the first web address in the list. **People** is a comma separated list of names, kept as you type them (`Tyler K., Amber D.`; a name may have spaces) with blanks and repeated names dropped; it is written to the note's `people` property, and left empty it writes none. If you have typed in the body, changing the template asks before replacing it.
- **`ctrl+t` Append a template** adds a template's body to the end of the selected note after one blank line. The note's properties and existing text are never changed, and `u` removes what was added.
- **`I` Import** hands the clipboard, a web page or a file to an agent, which writes grouped notes (see Importing with an agent).
- **`U` Clip** opens a form with a Title (optional) and a URL. The URL is filled in from your clipboard only when it holds a web address and nothing else. It saves a `link` note in the folder PARA is showing, named after the title you typed or, when you leave it blank, the page's own title (fetched for you), with the address in `source` and an empty body. `o` later opens it. Only `http` and `https` addresses are fetched, never anything on your own machine or private network.
- **Extract**: in Content, select lines and press `enter` to turn them into a new note that links back to the original.

The same capture works from a shell, without opening the interface. The command prints the new note's path:

```bash
para add "Water boils" "At 100C at sea level" --kind fact --tags physics
para add --clipboard --source meeting
echo "an idea" | para add --kind idea
```

It saves into the notebook the interface would open. Run `para add -h` for the flags.

## Images

para keeps images as plain `.png` files in the notebook. Nothing is added to a note, so a notebook still opens unchanged in any editor.

- **Adding one.** `I` takes an image the same way it takes text. With an image on the clipboard, a blank entry saves it; a path to a PNG, JPEG, WebP or AVIF file saves that file (Tab completes, and a bare name is looked for in the inbox). The hint line under the box says it is an image and its size. The image goes in the folder PARA shows: a clipboard image is named for the moment, such as `2026-11-18 09-05-07.png`, and a file keeps its name (a number is added if the name is taken). The cursor lands on it, and `u` undoes it. Only raw image data counts on the clipboard: a screenshot, or an image copied from a browser or an app, not a file copied in a file manager. An image is never sent to the agent, so this works with `digest.enabled` off; text, web pages and re-runs still need it on.
- **Pasting.** `ctrl+v` saves an image or PDF from the clipboard in the folder PARA shows, by the same logic as `I` with a blank entry (a copied file in Finder, raw image data or SVG text), without the agent. `cmd+v` does the same: when the terminal pastes text while no prompt is open (kitty pastes a Finder-copied file as its name), para ignores the text and reads the clipboard instead. With anything else on the clipboard, it says so and writes nothing. `u` undoes it.
- **PDFs.** `I` with the path of a `.pdf` file saves it unchanged in the folder PARA shows, without the agent. The file must start with a `%PDF-` header and be no larger than 32 MB; anything else is refused and nothing is written. A path may be quoted or have its spaces escaped with a backslash, as a terminal or file manager gives it. With the box empty, a PDF (or image file) copied in Finder or a file manager is saved as the file itself, not as the thumbnail image that comes with it.
- **Formats.** PNG is the only format stored. A JPEG, WebP or AVIF image is converted to PNG first. An image over 32 MB or about 50 megapixels, or one that is damaged, is refused and nothing is written.
- **Platforms.** macOS needs nothing installed. On Linux, para uses `wl-paste` (package `wl-clipboard`) in a Wayland session and `xclip` in an X11 one; without either, a clipboard image cannot be read and the box says to install one. Image files need neither.
- **Bundling with a note.** Yank (`y`) or cut (`x`) a single image, put the cursor on a note and press `p` or `P`: para asks whether to **bundle** it with the note (`y`) or **paste it beside** the note (`n`; `esc` cancels). A bundled image goes into a folder named for the note, `plan.assets/` beside `plan.md`, keeping its name. The folder is hidden in PARA: the note's row shows a `❖` in the same color as the `IMG` badge, and Content gets a tab for each image (next item). The image is copied when yanked and moved when cut, and is one undo entry. The question is asked only for a single image with a note under the cursor; several items, or a folder or image under the cursor, paste as before.
- **Viewing a bundle.** With the cursor on a note that has bundled images, the title of Content (pane `[0]`) becomes tabs: `Content` for the note text, then one tab for each image, named for its file without `.png` and led by a `❖` in the color of the `IMG` badge, such as `Content - ❖diagram - ❖whiteboard`, with the open tab highlighted. When the title is too narrow for every name, the tabs that are not open shrink to `C` and a number, without the `❖` (`C - 1 - ❖whiteboard - 3`), and if the open name still does not fit it is cut with `…`. `→` moves focus to Content, and there `→` and `←` open the next and previous tab without wrapping (`→` stops at the last image, and `←` on the `Content` tab goes back to PARA), while `]` and `[` do the same but wrap around. Each image tab shows a scaled preview, with `1/2 name.png`, its size in pixels and bytes in the footer. In PARA, `[` and `]` still switch the PARA tabs, without wrapping (`[` on Inbox and `]` on Archives do nothing). `esc` goes back to PARA from any tab, and moving to another note returns to its `Content` tab.
- **Going into the folder.** `Enter` on a note with bundled images goes into its `.assets` folder, which is otherwise hidden. Its images are listed as `IMG` rows and each is previewed as you move, and `←` returns with the cursor on the note. In there you can rename or trash an image, yank or cut one and paste it elsewhere to take it out of the bundle, and `p` an image into it to bundle it; `I` saves an image straight into the bundle, because it saves in the folder PARA shows. `Enter` on a note with no bundled images still moves to its Content.
- **The bundle stays with the note.** Moving, renaming, copying, trashing or deleting a note does the same to its `.assets` folder, as one undo entry, so the two never part. If the new name's `.assets` folder is already taken, nothing is done. This holds for changes made in para; a rename made in a file manager or another editor leaves the folder behind, and it then shows as an ordinary folder.
- **In PARA.** A loose image row has the badge `IMG` and no kind. `r` renames it (the `.png` stays), `y` `x` `p` `d` `D` work as on notes, and `u` undoes them. `K`, `m` `m` and `e` are for notes and do nothing for an image; `o` opens the image in the system's preferred viewer. Images are not searched and do not count as notes.
- **The preview.** With an image selected, Content shows it scaled to fit, never enlarged, with its size in pixels and bytes below. In Kitty and Ghostty it is drawn with the Kitty graphics protocol, and in iTerm2 with its inline image protocol. Everywhere else, including inside tmux or screen, it is drawn with colored half-block characters, which needs a true color terminal. Set `PARA_IMAGE_PROTOCOL` to `kitty`, `iterm2` or `blocks` to choose yourself, for example when a terminal that supports an image protocol is not detected. In a terminal that uses a protocol, the image is taken away while a popup or prompt is open, because a terminal draws an image over any text, and comes back when it closes.
- **PDFs.** A `.pdf` file is an attachment like an image: it is listed with the badge `PDF`, can be bundled, renamed, trashed and opened with `o`, and shows as a tab on a note. Content shows page 1, drawn by `pdftoppm` (from poppler: `brew install poppler`, or the `poppler-utils` package on Linux); without it, the preview says so and `o` still opens the file.

## Importing with an agent

(An image is the exception: `I` saves it as a PNG without the agent, whether or not this is on. See Images.) `I` turns a meeting transcript, a Confluence page, a Slack thread, a web page or any UTF-8 text file into a folder of notes. It is off until you set `digest.enabled: true`, which also means you accept that imported content is sent to the `digest.command` (the Claude Code CLI, which uses your own login; para handles no API key).

- **What to give it.** Press `I` and type nothing to import the clipboard, an `http` or `https` address to import a page, or a file path. `Tab` completes a path, `~` works, and a bare name such as `standup` is looked for in `inbox/` first. A line under the box previews what will be read. A page behind a login cannot be fetched: paste its text or save it as a file instead.
- **What comes out.** `inbox/IMPORT_YYYY-MM-DD <topic>/` holds `_source.md` (your text, saved first so nothing is lost), one note for each cluster of related concepts and ideas, `_actions.md` only when there are action items, and `_facts.md` only when the source states facts (short standalone statements, also covered in the notes, for you to pick from), and `_conclusions.md` only when the source settles or decides something (short standalone statements, with the reason or owner when given; they may repeat the notes and facts). Small talk is dropped. Every file has kind `import` (add it under `kinds`, or the files get no kind), a source, the date, suggested tags and the people who take part in the source, each as first name and last initial, such as `Tyler K.`. The original file is never changed.
- **While it runs.** The status bar shows `Importing…` and the app stays usable. A success message clears itself after five seconds, and the cursor does not move. Sort the notes into PARA yourself.
- **Run it again.** `I` on an `IMPORT_` folder, or on a file inside it, re-runs the agent over `_source.md` at once. Every note in the folder except `_source.md` is replaced, and `u` brings the old ones back. If the agent fails, nothing is changed.
- **If the agent fails** the folder stays with its `_source.md` and a message says so; press `I` on it to try again.
- **Large sources.** A source over about 400 KiB is split at speaker turns and messages, each part is digested, and a second pass merges them. If only the merge fails, the notes of the parts are kept side by side with a warning.
- **The prompts are built in.** Para carries the import and merge prompts itself, so they always match the code that reads the answer and cannot drift. Set `digest.prompt` or `digest.merge_prompt` to a file to replace one; that file is the whole prompt, including the shape of the answer, so a replacement must be kept up to date by hand. Whatever the agent returns is checked, cleaned and size-limited before anything is written, and it can only write inside its own `IMPORT_` folder.
- **Good to know.** The CLI also sends your global Claude instructions with every call, so they can shape the notes; say what you want in the prompt files. There is no cancel key: a stuck run stops at `digest.timeout`.

## Daily notes

`b`, `t` and `T` open yesterday's, today's and tomorrow's note in `inbox/_daily/`, creating an empty one when the day has none. Digest a daily note (extract the useful lines, then archive it by cutting it with `x` and pasting it into `archives/_daily/` with `p`). Archived daily notes are temporary: when a notebook is opened, those older than `retention.daily` are **permanently deleted** and the count is reported. A daily note still in `inbox/_daily/` past that age is only shown in orange, never deleted.

## Links, undo and safety

- Notes link with `[[Name]]` entries in a `related` property, resolved by file name. Renaming a note rewrites the links to it.
- Every change to a note is undoable with `u`, except permanent deletion (`D`), the daily purge and editing in `$EDITOR`.
- All file operations stay inside the notebook, and a note with unreadable properties is never rewritten.

## Testing

```bash
go test ./...
```

The tests cover the engine packages (storage, state, undo, config, intake, the import engine and its source readers, image conversion, clipboard paste and preview drawing, the command line and the link index). None calls a real model or the network. The interface has no automated tests.

## More

Releases are cut with `make release` (patch), `make release minor` or `make release major`, which asks before it commits, tags and pushes, and the Release workflow then publishes the binaries.
