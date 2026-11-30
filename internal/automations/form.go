package automations

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// FieldType is the kind of value a form field holds.
type FieldType string

const (
	TypeText   FieldType = "text"
	TypeDate   FieldType = "date"
	TypeNumber FieldType = "number"
	TypeChoice FieldType = "choice"
	// TypeTextarea is multi-line text; the form gives it a taller box.
	TypeTextarea FieldType = "textarea"
)

const (
	todayDefault = "today"
	dateFormat   = "2006-01-02"
)

var (
	// ErrNoFields reports a form automation that defines no fields.
	ErrNoFields = errors.New("form automation needs at least one field")
	// ErrBadField reports an invalid field definition.
	ErrBadField = errors.New("invalid form field")
	// ErrBadDest reports a destination folder outside the notebook.
	ErrBadDest = errors.New("invalid dest folder")
	// ErrNoFilename reports a form automation whose filename renders empty.
	ErrNoFilename = errors.New("form filename is empty")

	fieldNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	placeholder = regexp.MustCompile(`\{\{(\w+)\}\}`)
	ifBlock     = regexp.MustCompile(`(?s)\{\{#if (\w+)\}\}(.*?)\{\{/if\}\}`)
)

// Field is one input of a form automation.
type Field struct {
	Name     string    `yaml:"name"`
	Label    string    `yaml:"label"`
	Type     FieldType `yaml:"type"`
	Required bool      `yaml:"required"`
	Default  string    `yaml:"default"`
	Choices  []string  `yaml:"choices"`
	// After names another date field; when both are filled this one must not
	// be earlier than it, such as an end date after a start date.
	After string `yaml:"after"`
}

// Title is the label shown for the field.
func (f Field) Title() string {
	if strings.TrimSpace(f.Label) != "" {
		return strings.TrimSpace(f.Label)
	}
	return f.Name
}

// FormSpec is the input form of a ModeForm automation and where its note goes.
type FormSpec struct {
	Fields []Field
	// Dest is a folder relative to the notebook root; empty means the folder
	// the caller supplies (the one PARA shows).
	Dest string
	// Filename is the template for the new note's name.
	Filename string
	// Tags are templates for the new note's tags.
	Tags []string
}

func decodeNode(n *yaml.Node, out any) error { return n.Decode(out) }

// Validate checks the definition: fields exist, names are unique identifiers,
// types are known, choices are given for a choice field, a filename is set and
// the destination stays inside the notebook.
func (f *FormSpec) Validate() error {
	if len(f.Fields) == 0 {
		return ErrNoFields
	}
	seen := map[string]bool{}
	for i := range f.Fields {
		fl := &f.Fields[i]
		fl.Name = strings.TrimSpace(fl.Name)
		if fl.Type == "" {
			fl.Type = TypeText
		}
		switch {
		case !fieldNameRe.MatchString(fl.Name):
			return fmt.Errorf("%w: name %q must be letters, digits or _", ErrBadField, fl.Name)
		case seen[fl.Name]:
			return fmt.Errorf("%w: %q is repeated", ErrBadField, fl.Name)
		case !slices.Contains([]FieldType{TypeText, TypeDate, TypeNumber, TypeChoice, TypeTextarea}, fl.Type):
			return fmt.Errorf("%w: %q has unknown type %q", ErrBadField, fl.Name, fl.Type)
		case fl.Type == TypeChoice && len(fl.Choices) == 0:
			return fmt.Errorf("%w: %q is a choice with no choices", ErrBadField, fl.Name)
		}
		seen[fl.Name] = true
	}
	if err := f.validateAfter(); err != nil {
		return err
	}
	if err := f.validateDerived(); err != nil {
		return err
	}
	if strings.TrimSpace(f.Filename) == "" {
		return ErrNoFilename
	}
	if _, err := CleanDest(f.Dest); err != nil {
		return err
	}
	return nil
}

// Suffixes of the values a date field provides besides its own: name_year
// (2026) and name_quarter (2026-Q4), by calendar quarter.
const (
	yearSuffix    = "_year"
	quarterSuffix = "_quarter"
)

// derivedDateValues returns the year and quarter of a YYYY-MM-DD date, or
// false when text is not a date.
func derivedDateValues(text string) (year, quarter string, ok bool) {
	d, err := time.Parse(dateFormat, text)
	if err != nil {
		return "", "", false
	}
	year = strconv.Itoa(d.Year())
	return year, fmt.Sprintf("%s-Q%d", year, (int(d.Month())-1)/3+1), true
}

// validateDerived checks that no field is named like a value a date field
// provides, such as start_year for a date field named start.
func (f *FormSpec) validateDerived() error {
	taken := map[string]string{}
	for _, fl := range f.Fields {
		if fl.Type == TypeDate {
			taken[fl.Name+yearSuffix], taken[fl.Name+quarterSuffix] = fl.Name, fl.Name
		}
	}
	for _, fl := range f.Fields {
		if owner, clash := taken[fl.Name]; clash {
			return fmt.Errorf("%w: %q is the year or quarter of date field %q", ErrBadField, fl.Name, owner)
		}
	}
	return nil
}

// validateAfter checks that each After names another date field.
func (f *FormSpec) validateAfter() error {
	types := map[string]FieldType{}
	for _, fl := range f.Fields {
		types[fl.Name] = fl.Type
	}
	for _, fl := range f.Fields {
		if fl.After == "" {
			continue
		}
		switch {
		case fl.Type != TypeDate:
			return fmt.Errorf("%w: %q uses after but is not a date", ErrBadField, fl.Name)
		case fl.After == fl.Name || types[fl.After] != TypeDate:
			return fmt.Errorf("%w: %q must come after another date field", ErrBadField, fl.Name)
		}
	}
	return nil
}

// CleanDest turns an automation's dest into a notebook-relative folder. A leading or
// trailing "/" is ignored, so "/areas/hr/" and "areas/hr" are the same; ".."
// and NUL are rejected. An empty dest returns "".
func CleanDest(dest string) (string, error) {
	d := strings.Trim(strings.TrimSpace(dest), "/")
	if d == "" {
		return "", nil
	}
	if strings.ContainsRune(d, 0) {
		return "", ErrBadDest
	}
	for _, seg := range strings.Split(d, "/") {
		if seg == ".." || seg == "." || strings.TrimSpace(seg) == "" {
			return "", fmt.Errorf("%w: %q", ErrBadDest, dest)
		}
	}
	return path.Clean(d), nil
}

// Initial returns the starting value of a field: its default, with "today"
// resolved for a date field.
func (fl Field) Initial(now time.Time) string {
	if fl.Type == TypeDate && strings.EqualFold(strings.TrimSpace(fl.Default), todayDefault) {
		return now.Format(dateFormat)
	}
	if fl.Type == TypeChoice && fl.Default == "" && len(fl.Choices) > 0 {
		return fl.Choices[0]
	}
	return strings.TrimSpace(fl.Default)
}

// CheckValues validates form input and returns the cleaned values by field
// name: required fields filled, dates as YYYY-MM-DD, numbers numeric, choices
// among the choices. The error names the first field at fault.
func (f FormSpec) CheckValues(in map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(f.Fields))
	for _, fl := range f.Fields {
		v := strings.TrimSpace(in[fl.Name])
		if v == "" {
			if fl.Required {
				return nil, fmt.Errorf("%s is required", fl.Title())
			}
			out[fl.Name] = ""
			continue
		}
		switch fl.Type {
		case TypeDate:
			if _, err := time.Parse(dateFormat, v); err != nil {
				return nil, fmt.Errorf("%s must be a date as YYYY-MM-DD", fl.Title())
			}
		case TypeNumber:
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				return nil, fmt.Errorf("%s must be a number", fl.Title())
			}
		case TypeChoice:
			if !slices.Contains(fl.Choices, v) {
				return nil, fmt.Errorf("%s must be one of %s", fl.Title(), strings.Join(fl.Choices, ", "))
			}
		}
		out[fl.Name] = v
	}
	for _, fl := range f.Fields {
		if fl.Type != TypeDate {
			continue
		}
		// A blank date gives blank values, so a {{name_year}} tag is dropped
		// instead of staying as written.
		year, quarter, _ := derivedDateValues(out[fl.Name])
		out[fl.Name+yearSuffix], out[fl.Name+quarterSuffix] = year, quarter
	}
	for _, fl := range f.Fields {
		other := f.fieldTitle(fl.After)
		// Dates are YYYY-MM-DD, so comparing the text compares the days.
		if fl.After != "" && out[fl.Name] != "" && out[fl.After] != "" && out[fl.Name] < out[fl.After] {
			return nil, fmt.Errorf("%s must not be before %s", fl.Title(), other)
		}
	}
	return out, nil
}

func (f FormSpec) fieldTitle(name string) string {
	for _, fl := range f.Fields {
		if fl.Name == name {
			return fl.Title()
		}
	}
	return name
}

// RenderForm fills a template from values. {{name}} becomes the field's value
// and {{#if name}}text{{/if}} keeps text only when the value is not blank.
// Any other {{word}} stays as written.
func RenderForm(tmpl string, values map[string]string) string {
	out := ifBlock.ReplaceAllStringFunc(tmpl, func(m string) string {
		sub := ifBlock.FindStringSubmatch(m)
		if strings.TrimSpace(values[sub[1]]) == "" {
			return ""
		}
		return sub[2]
	})
	return placeholder.ReplaceAllStringFunc(out, func(m string) string {
		name := placeholder.FindStringSubmatch(m)[1]
		if v, ok := values[name]; ok {
			return v
		}
		return m
	})
}

// NoteName renders the filename template into a safe note name (without
// extension): path separators and control characters become spaces.
func (f FormSpec) NoteName(values map[string]string) (string, error) {
	name := RenderForm(f.Filename, values)
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 0x20 {
			return ' '
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	name = strings.TrimSuffix(name, ext)
	if name == "" || name == "." || name == ".." {
		return "", ErrNoFilename
	}
	return name, nil
}

// NoteTags renders the tag templates, dropping blanks and repeats (ignoring
// case).
func (f FormSpec) NoteTags(values map[string]string) []string {
	var tags []string
	seen := map[string]bool{}
	for _, t := range f.Tags {
		t = strings.TrimSpace(RenderForm(t, values))
		key := strings.ToLower(t)
		if t == "" || seen[key] {
			continue
		}
		seen[key] = true
		tags = append(tags, t)
	}
	return tags
}
