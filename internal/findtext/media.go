package findtext

import (
	"github.com/tkilb/para/internal/store"
)

// Media returns one line for each image (PNG or SVG) and PDF under the
// folders in roots, with its Rel and Mod and no text, in the order found: the
// folders of a root depth first, then the files of each folder by name. It
// includes the files bundled with a note, which sit in the note's hidden
// sidecar folder. A folder that cannot be read is skipped. A media line has
// no kind (KindUnset).
func Media(s store.Store, roots []string) []Line {
	var out []Line
	for _, root := range roots {
		out = walkMedia(s, root, out)
	}
	return out
}

// walkMedia appends the media under dir to out.
func walkMedia(s store.Store, dir string, out []Line) []Line {
	entries, err := s.List(dir, store.ListOptions{IncludeImages: true})
	if err != nil {
		return out
	}
	for _, e := range entries {
		switch {
		case e.IsDir:
			out = walkMedia(s, e.Rel, out)
		case e.IsImage:
			out = append(out, Line{Rel: e.Rel, Kind: store.KindUnset, Mod: e.ModTime})
		case e.Attachments > 0:
			out = appendSidecar(s, e.Rel, out)
		}
	}
	return out
}

// appendSidecar appends the media bundled with the note at rel to out.
func appendSidecar(s store.Store, rel string, out []Line) []Line {
	entries, err := s.List(store.SidecarOf(rel), store.ListOptions{IncludeImages: true})
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsImage {
			out = append(out, Line{Rel: e.Rel, Kind: store.KindUnset, Mod: e.ModTime})
		}
	}
	return out
}
