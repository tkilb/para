package automations

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tkilb/para/internal/store"
)

const ptoAutomation = `---
name: pto
mode: form
dest: /areas/_employee-resources/time-off/
filename: "PTO {{start}}{{#if end}} to {{end}}{{/if}}"
tags: [pto, "{{type}}"]
fields:
  - name: start
    label: Start date
    type: date
    required: true
    default: today
  - name: end
    type: date
  - name: hours
    type: number
    default: 8
  - name: type
    type: choice
    choices: [pto, sick, holiday, other]
  - name: reason
---

PTO {{type}} from {{start}}{{#if end}} to {{end}}{{/if}}, {{hours}} hours per day.

{{reason}} {{unknown}}
`

func parsePTO(t *testing.T) Automation {
	t.Helper()
	s, err := Parse("pto.md", []byte(ptoAutomation))
	require.NoError(t, err)
	return s
}

func TestParseFormAutomation(t *testing.T) {
	s := parsePTO(t)
	assert.Equal(t, ModeForm, s.Mode)
	assert.Equal(t, "/areas/_employee-resources/time-off/", s.Form.Dest)
	assert.Equal(t, []string{"pto", "{{type}}"}, s.Form.Tags)
	require.Len(t, s.Form.Fields, 5)
	assert.Equal(t, "8", s.Form.Fields[2].Default)
	assert.Equal(t, TypeText, s.Form.Fields[4].Type)
}

func TestFormValidate(t *testing.T) {
	tests := []struct {
		name string
		spec FormSpec
		want error
	}{
		{"no fields", FormSpec{Filename: "x"}, ErrNoFields},
		{"bad name", FormSpec{Filename: "x", Fields: []Field{{Name: "1a"}}}, ErrBadField},
		{"repeat", FormSpec{Filename: "x", Fields: []Field{{Name: "a"}, {Name: "a"}}}, ErrBadField},
		{"bad type", FormSpec{Filename: "x", Fields: []Field{{Name: "a", Type: "blob"}}}, ErrBadField},
		{"choice without choices", FormSpec{Filename: "x", Fields: []Field{{Name: "a", Type: TypeChoice}}}, ErrBadField},
		{"no filename", FormSpec{Fields: []Field{{Name: "a"}}}, ErrNoFilename},
		{"dest escapes", FormSpec{Filename: "x", Dest: "a/../../b", Fields: []Field{{Name: "a"}}}, ErrBadDest},
		{"after non-date", FormSpec{Filename: "x", Fields: []Field{{Name: "a", Type: TypeDate}, {Name: "b", After: "a"}}}, ErrBadField},
		{"after unknown", FormSpec{Filename: "x", Fields: []Field{{Name: "b", Type: TypeDate, After: "a"}}}, ErrBadField},
		{"ok", FormSpec{Filename: "x", Dest: "/a/b/", Fields: []Field{{Name: "a"}}}, nil},
		{"textarea ok", FormSpec{Filename: "x", Fields: []Field{{Name: "a", Type: TypeTextarea}}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.spec.Validate()
			if tt.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestCheckValues(t *testing.T) {
	spec := parsePTO(t).Form
	tests := []struct {
		name    string
		in      map[string]string
		wantErr string
	}{
		{"missing required", map[string]string{}, "Start date is required"},
		{"bad date", map[string]string{"start": "12/24"}, "Start date must be a date"},
		{"bad number", map[string]string{"start": "2026-12-24", "hours": "x"}, "hours must be a number"},
		{"bad choice", map[string]string{"start": "2026-12-24", "type": "nap"}, "type must be one of"},
		{"ok", map[string]string{"start": " 2026-12-24 ", "type": "sick"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := spec.CheckValues(tt.in)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestInitialAndRender(t *testing.T) {
	spec := parsePTO(t).Form
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-12-01", spec.Fields[0].Initial(now))
	assert.Equal(t, "pto", spec.Fields[3].Initial(now))

	vals := map[string]string{"start": "2026-12-24", "end": "", "type": "sick"}
	assert.Equal(t, "PTO 2026-12-24", mustName(t, spec, vals))
	vals["end"] = "2026-12-26"
	assert.Equal(t, "PTO 2026-12-24 to 2026-12-26", mustName(t, spec, vals))
	assert.Equal(t, "{{unknown}} a", RenderForm("{{unknown}} {{start}}", map[string]string{"start": "a"}))
	assert.Equal(t, []string{"pto", "sick"}, spec.NoteTags(vals))
	vals["type"] = "PTO"
	assert.Equal(t, []string{"pto"}, spec.NoteTags(vals))
}

func mustName(t *testing.T, spec FormSpec, vals map[string]string) string {
	t.Helper()
	n, err := spec.NoteName(vals)
	require.NoError(t, err)
	return n
}

func TestNoteNameIsSafe(t *testing.T) {
	spec := FormSpec{Filename: "{{a}}"}
	n, err := spec.NoteName(map[string]string{"a": "../x/y\\z"})
	require.NoError(t, err)
	assert.Equal(t, ".. x y z", n)
	_, err = spec.NoteName(map[string]string{"a": " / "})
	assert.ErrorIs(t, err, ErrNoFilename)
}

func TestCreateFormNote(t *testing.T) {
	root := t.TempDir()
	st := store.NewMarkdown(root)
	s := parsePTO(t)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	vals := map[string]string{"start": "2026-12-24", "hours": "8", "type": "sick", "reason": "flu"}

	res, err := CreateFormNote(st, s, vals, "inbox", now)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("areas", "_employee-resources", "time-off", "PTO 2026-12-24.md"), res.Rel)
	data, err := os.ReadFile(filepath.Join(root, res.Rel))
	require.NoError(t, err)
	assert.Contains(t, string(data), "PTO sick from 2026-12-24, 8 hours per day.")
	assert.Contains(t, string(data), "flu {{unknown}}")
	assert.Contains(t, string(data), `kind: ""`)
	assert.Contains(t, string(data), "sick")

	res2, err := CreateFormNote(st, s, vals, "inbox", now)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("areas", "_employee-resources", "time-off", "PTO 2026-12-24 2.md"), res2.Rel)

	require.NoError(t, res.Action.Undo())
	_, err = os.Stat(filepath.Join(root, res.Rel))
	assert.True(t, os.IsNotExist(err))

	_, err = CreateFormNote(st, s, map[string]string{}, "inbox", now)
	assert.Error(t, err)
}

func TestCreateFormNoteUsesCurrentDirWithoutDest(t *testing.T) {
	root := t.TempDir()
	st := store.NewMarkdown(root)
	s := parsePTO(t)
	s.Form.Dest = ""
	res, err := CreateFormNote(st, s, map[string]string{"start": "2026-12-24"}, "projects/x", time.Now())
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("projects", "x", "PTO 2026-12-24.md"), res.Rel)
}

func TestDuplicateKeepsFormDefinition(t *testing.T) {
	data, ok, err := setNameInData("pto.md", []byte(ptoAutomation), "pto_1", "", true)
	require.NoError(t, err)
	require.True(t, ok)
	s, err := Parse("pto_1.md", data)
	require.NoError(t, err)
	assert.Equal(t, "pto_1", s.Name)
	assert.Len(t, s.Form.Fields, 5)
	assert.Equal(t, "/areas/_employee-resources/time-off/", s.Form.Dest)
}

func TestTextareaKeepsNewlinesInBodyNotName(t *testing.T) {
	spec := FormSpec{Filename: "N {{a}}", Fields: []Field{{Name: "a", Type: TypeTextarea}}}
	vals, err := spec.CheckValues(map[string]string{"a": "one\ntwo"})
	require.NoError(t, err)
	assert.Equal(t, "one\ntwo", RenderForm("{{a}}", vals))
	assert.Equal(t, "N one two", mustName(t, spec, vals))
}

func TestCheckValuesAfter(t *testing.T) {
	spec := FormSpec{Filename: "x", Fields: []Field{
		{Name: "start", Label: "Start date", Type: TypeDate},
		{Name: "end", Label: "End date", Type: TypeDate, After: "start"},
	}}
	require.NoError(t, spec.Validate())
	tests := []struct {
		name, start, end, wantErr string
	}{
		{"before", "2026-12-24", "2026-12-23", "End date must not be before Start date"},
		{"same day", "2026-12-24", "2026-12-24", ""},
		{"later", "2026-12-24", "2026-12-26", ""},
		{"end blank", "2026-12-24", "", ""},
		{"start blank", "", "2026-12-23", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := spec.CheckValues(map[string]string{"start": tt.start, "end": tt.end})
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Equal(t, tt.wantErr, err.Error())
		})
	}
}

func TestDerivedDateValues(t *testing.T) {
	tests := []struct {
		date, year, quarter string
	}{
		{"2026-01-01", "2026", "2026-Q1"},
		{"2026-03-31", "2026", "2026-Q1"},
		{"2026-04-01", "2026", "2026-Q2"},
		{"2026-06-30", "2026", "2026-Q2"},
		{"2026-07-15", "2026", "2026-Q3"},
		{"2026-10-01", "2026", "2026-Q4"},
		{"2026-12-31", "2026", "2026-Q4"},
	}
	spec := FormSpec{
		Filename: "W {{when_quarter}}",
		Tags:     []string{"win", "{{when_year}}", "{{when_quarter}}"},
		Fields:   []Field{{Name: "when", Type: TypeDate, Required: true}, {Name: "note"}},
	}
	require.NoError(t, spec.Validate())
	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			vals, err := spec.CheckValues(map[string]string{"when": tt.date})
			require.NoError(t, err)
			assert.Equal(t, tt.year, vals["when_year"])
			assert.Equal(t, tt.quarter, vals["when_quarter"])
			assert.Equal(t, []string{"win", tt.year, tt.quarter}, spec.NoteTags(vals))
			assert.Equal(t, "W "+tt.quarter, mustName(t, spec, vals))
		})
	}

	t.Run("a blank date gives blank values and its tags are dropped", func(t *testing.T) {
		optional := FormSpec{
			Filename: "x", Tags: []string{"win", "{{when_year}}", "{{when_quarter}}"},
			Fields: []Field{{Name: "when", Type: TypeDate}},
		}
		vals, err := optional.CheckValues(map[string]string{})
		require.NoError(t, err)
		assert.Equal(t, "", vals["when_year"])
		assert.Equal(t, []string{"win"}, optional.NoteTags(vals))
	})
	t.Run("non-date fields get none", func(t *testing.T) {
		vals, err := spec.CheckValues(map[string]string{"when": "2026-05-05", "note": "2026-05-05"})
		require.NoError(t, err)
		assert.NotContains(t, vals, "note_year")
	})
	t.Run("a field named like a derived value is refused", func(t *testing.T) {
		clash := FormSpec{Filename: "x", Fields: []Field{{Name: "when", Type: TypeDate}, {Name: "when_year"}}}
		assert.ErrorIs(t, clash.Validate(), ErrBadField)
	})
}
