package editor

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// linesBelowFrontmatter is how far below the closing delimiter the
	// cursor starts.
	linesBelowFrontmatter = 2
	fmDelimiter           = "---"
)

// vimFamily lists the editors that accept a +LINE argument.
var vimFamily = map[string]bool{"vi": true, "vim": true, "nvim": true}

// BodyLine returns the 1-based line the cursor should start on for the note
// in data: linesBelowFrontmatter below the closing frontmatter delimiter. It
// also returns data padded with newlines so that line exists. It reports
// ok=false, with data unchanged, when the note has no closed frontmatter.
func BodyLine(data []byte) (line int, padded []byte, ok bool) {
	text := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	lines := strings.Split(string(text), "\n")
	if strings.TrimRight(lines[0], "\r") != fmDelimiter {
		return 0, data, false
	}
	closing := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r") == fmDelimiter {
			closing = i + 1
			break
		}
	}
	if closing < 0 {
		return 0, data, false
	}
	line = closing + linesBelowFrontmatter
	// A file of n lines ending in "\n" splits into n+1 parts; the last is "".
	have := len(lines)
	if lines[have-1] == "" {
		have--
	}
	padded = append([]byte{}, data...)
	if have > 0 && !bytes.HasSuffix(padded, []byte("\n")) {
		padded = append(padded, '\n')
	}
	for ; have < line; have++ {
		padded = append(padded, '\n')
	}
	return line, padded, true
}

// PrepareCursor pads the note at path so the lines below its frontmatter
// exist, and returns the line the cursor should start on. It returns 0 and
// leaves the file alone when the note has no frontmatter.
func PrepareCursor(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	line, padded, ok := BodyLine(data)
	if !ok {
		return 0, nil
	}
	if !bytes.Equal(padded, data) {
		info, err := os.Stat(path)
		if err != nil {
			return 0, err
		}
		if err := os.WriteFile(path, padded, info.Mode().Perm()); err != nil {
			return 0, err
		}
	}
	return line, nil
}

// supportsLine reports whether the editor command in fields takes +LINE.
func supportsLine(fields []string) bool {
	return len(fields) > 0 && vimFamily[filepath.Base(fields[0])]
}

func lineArg(line int) string { return "+" + strconv.Itoa(line) }
