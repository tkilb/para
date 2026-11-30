package automations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tkilb/para/internal/store"
	"github.com/tkilb/para/internal/undo"
)

const maxDuplicates = 9999

var (
	// ErrNoFreeName reports that every "_N" duplicate name is taken.
	ErrNoFreeName = errors.New("no free name for the copy")
	// ErrUnchangedName reports a rename to the same name.
	ErrUnchangedName = errors.New("the name is unchanged")
)

// CreateInStore creates a new automation file in .automations/<folder> ("" for the
// top level) with a starter template, and returns its key and undo.Action.
func CreateInStore(st store.Store, folder, inputName string, mode Mode) (string, undo.Action, error) {
	folder, err := cleanFolder(folder)
	if err != nil {
		return "", undo.Action{}, err
	}
	filename, stem, err := CleanName(inputName)
	if err != nil {
		return "", undo.Action{}, err
	}
	rel := filepath.Join(DirName, folder, filename)
	tmpl := StarterTemplate(stem, mode)
	act, err := st.Create(rel, []byte(tmpl))
	if err != nil {
		return "", undo.Action{}, err
	}
	return KeyOf(folder, filename), act, nil
}

// RenameInStore renames the automation at oldKey to newInput, in the same folder,
// updating the frontmatter name property to match the new stem. It returns the
// new key and one undo.Action.
func RenameInStore(st store.Store, oldKey, newInput string) (string, undo.Action, error) {
	folder, oldClean, err := CleanRel(oldKey)
	if err != nil {
		return "", undo.Action{}, err
	}
	oldStem := stemOf(oldClean)
	newClean, newStem, err := CleanName(newInput)
	if err != nil {
		return "", undo.Action{}, err
	}
	if oldClean == newClean {
		return "", undo.Action{}, ErrUnchangedName
	}

	oldRel := filepath.Join(DirName, folder, oldClean)
	newRel := filepath.Join(DirName, folder, newClean)

	var acts []undo.Action
	moveAct, err := st.Move(oldRel, newRel)
	if err != nil {
		return "", undo.Action{}, err
	}
	acts = append(acts, moveAct)

	// Update frontmatter name if valid frontmatter exists.
	editAct, err := updateAutomationName(st, newRel, oldStem, newStem, true)
	if err != nil {
		if rbErr := moveAct.Undo(); rbErr != nil {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
		}
		return "", undo.Action{}, fmt.Errorf("update automation name: %w", err)
	}
	if editAct.Undo != nil {
		acts = append(acts, editAct)
	}

	return KeyOf(folder, newClean), undo.Group("rename "+oldClean+" to "+newClean, acts...), nil
}

// updateAutomationName rewrites the frontmatter name property of the automation at rel.
func updateAutomationName(st store.Store, rel, oldStem, newStem string, always bool) (undo.Action, error) {
	abs, err := st.Path(rel)
	if err != nil {
		return undo.Action{}, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return undo.Action{}, err
	}
	preMod := info.ModTime()
	before, err := os.ReadFile(abs)
	if err != nil {
		return undo.Action{}, err
	}
	after, ok, err := setNameInData(filepath.Base(rel), before, newStem, oldStem, always)
	if err != nil || !ok {
		return undo.Action{}, err
	}

	if err := os.WriteFile(abs, after, info.Mode().Perm()); err != nil {
		return undo.Action{}, err
	}
	var postMod time.Time
	if postInfo, err := os.Lstat(abs); err == nil {
		postMod = postInfo.ModTime()
	}
	return undo.Action{
		Description: "update automation name " + filepath.Base(rel),
		Undo: func() error {
			if err := os.WriteFile(abs, before, info.Mode().Perm()); err != nil {
				return err
			}
			_ = os.Chtimes(abs, preMod, preMod)
			return nil
		},
		Redo: func() error {
			if err := os.WriteFile(abs, after, info.Mode().Perm()); err != nil {
				return err
			}
			if !postMod.IsZero() {
				_ = os.Chtimes(abs, postMod, postMod)
			}
			return nil
		},
	}, nil
}

// setNameInData rewrites the frontmatter name property of an automation file to
// newStem, keeping every other property. ok is false when the file has no
// valid frontmatter, or, unless always is set, when its name is neither blank
// nor oldStem.
func setNameInData(filename string, before []byte, newStem, oldStem string, always bool) (after []byte, ok bool, err error) {
	n := store.ParseNote(filename, before)
	if !n.HasFrontmatter || n.FrontmatterErr != nil || n.Frontmatter == nil {
		return nil, false, nil
	}
	cur := getScalar(n.Frontmatter, "name")
	if !always && cur != "" && cur != oldStem {
		return nil, false, nil
	}
	n.Frontmatter.SetString("name", newStem)
	raw, err := n.Frontmatter.Marshal()
	if err != nil {
		return nil, false, err
	}
	after = append(after, "---\n"...)
	after = append(after, raw...)
	after = append(after, "---\n\n"...)
	after = append(after, strings.TrimLeft(n.Body, "\r\n")...)
	return after, true, nil
}

// relOfKey is the notebook-relative path of the automation at key, and the key
// in its canonical form.
func relOfKey(key string) (rel, clean string, err error) {
	folder, filename, err := CleanRel(key)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(DirName, folder, filename), KeyOf(folder, filename), nil
}

// TrashInStore moves the automations at the given keys into .para/trash as a single
// undoable action. On error, any already-trashed items are rolled back.
func TrashInStore(st store.Store, keys []string) (undo.Action, error) {
	var done []undo.Action
	rollback := func() {
		if len(done) > 0 {
			_ = undo.Group("rollback", done...).Undo()
		}
	}
	for _, key := range keys {
		rel, _, err := relOfKey(key)
		if err != nil {
			rollback()
			return undo.Action{}, err
		}
		act, err := st.Trash(rel)
		if err != nil {
			rollback()
			return undo.Action{}, err
		}
		done = append(done, act)
	}
	if len(done) == 0 {
		return undo.Action{}, nil
	}
	desc := "trash " + keys[0]
	if len(keys) > 1 {
		desc = fmt.Sprintf("trash %d automations", len(keys))
	}
	return undo.Group(desc, done...), nil
}

// DeleteInStore permanently deletes the automations at the given keys.
func DeleteInStore(st store.Store, keys []string) error {
	for i, key := range keys {
		rel, _, err := relOfKey(key)
		if err != nil {
			return err
		}
		if err := st.Delete(rel); err != nil {
			return fmt.Errorf("delete failed after %d of %d: %w", i, len(keys), err)
		}
	}
	return nil
}

// CreateFolder creates the folder named input under .automations/ and returns its
// name and undo.Action. Folders go one level deep, so a folder is made only at
// the top level.
func CreateFolder(st store.Store, input string) (string, undo.Action, error) {
	name, err := CleanFolderName(input)
	if err != nil {
		return "", undo.Action{}, err
	}
	act, err := st.MakeDir(filepath.Join(DirName, name))
	if err != nil {
		return "", undo.Action{}, err
	}
	return name, act, nil
}

// RenameFolder renames the folder oldName to newInput and returns the new name
// and undo.Action. It never replaces an existing folder.
func RenameFolder(st store.Store, oldName, newInput string) (string, undo.Action, error) {
	oldClean, err := CleanFolderName(oldName)
	if err != nil {
		return "", undo.Action{}, err
	}
	newClean, err := CleanFolderName(newInput)
	if err != nil {
		return "", undo.Action{}, err
	}
	if oldClean == newClean {
		return "", undo.Action{}, ErrUnchangedName
	}
	act, err := st.Move(filepath.Join(DirName, oldClean), filepath.Join(DirName, newClean))
	if err != nil {
		return "", undo.Action{}, err
	}
	return newClean, act, nil
}

// TrashFolder moves a folder and everything in it into .para/trash as one
// undoable action.
func TrashFolder(st store.Store, name string) (undo.Action, error) {
	clean, err := CleanFolderName(name)
	if err != nil {
		return undo.Action{}, err
	}
	return st.Trash(filepath.Join(DirName, clean))
}

// DeleteFolder permanently deletes a folder and everything in it.
func DeleteFolder(st store.Store, name string) error {
	clean, err := CleanFolderName(name)
	if err != nil {
		return err
	}
	return st.Delete(filepath.Join(DirName, clean))
}

// PasteItem describes one planned automation paste, by key.
type PasteItem struct {
	SrcKey    string
	DstKey    string
	Collides  bool
	Duplicate bool
}

// PastePlan is a resolved paste operation against a destination store.
type PastePlan struct {
	Items      []PasteItem
	Missing    int
	Skipped    int
	Collisions int
}

// PlanPaste resolves pasting the automations at keys from srcStore into the
// folder dstFolder ("" for the top level) of dstStore. Within one notebook, a
// copy whose name is taken gets a "_N" name, a cut to the folder it is already
// in is skipped, and a cut to another folder moves it. Across notebooks, a name
// that is taken is a collision, replaced only when the caller confirms.
func PlanPaste(srcStore, dstStore store.Store, sameNotebook bool, keys []string, cut bool, dstFolder string) (PastePlan, error) {
	var plan PastePlan
	if srcStore == nil || dstStore == nil {
		return plan, errors.New("no store available")
	}
	dstFolder, err := cleanFolder(dstFolder)
	if err != nil {
		return plan, err
	}
	for _, key := range keys {
		srcRel, srcKey, err := relOfKey(key)
		if err != nil {
			return plan, err
		}
		_, base, _ := CleanRel(srcKey)
		ok, err := srcStore.Exists(srcRel)
		if err != nil {
			return plan, err
		}
		if !ok {
			plan.Missing++
			continue
		}
		dstKey := KeyOf(dstFolder, base)
		if sameNotebook && cut && dstKey == srcKey {
			plan.Skipped++
			continue
		}
		collides, err := dstStore.Exists(filepath.Join(DirName, dstFolder, base))
		if err != nil {
			return plan, err
		}
		if sameNotebook && !cut && collides {
			dup, err := freeDuplicateFilename(dstStore, dstFolder, stemOf(base))
			if err != nil {
				return plan, err
			}
			plan.Items = append(plan.Items, PasteItem{SrcKey: srcKey, DstKey: KeyOf(dstFolder, dup), Duplicate: true})
			continue
		}
		if collides {
			plan.Collisions++
		}
		plan.Items = append(plan.Items, PasteItem{SrcKey: srcKey, DstKey: dstKey, Collides: collides})
	}
	return plan, nil
}

// ExecutePaste runs a PastePlan, returning the grouped undo.Action and the
// first destination key created.
func ExecutePaste(srcStore, dstStore store.Store, plan PastePlan, cut bool) (undo.Action, string, error) {
	var done []undo.Action
	fail := func(err error) (undo.Action, string, error) {
		if len(done) > 0 {
			if rbErr := undo.Group("rollback", done...).Undo(); rbErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
			}
		}
		return undo.Action{}, "", err
	}

	var firstDst string
	for _, it := range plan.Items {
		srcRel := filepath.Join(DirName, it.SrcKey)
		dstRel := filepath.Join(DirName, it.DstKey)

		srcPath, err := srcStore.Path(srcRel)
		if err != nil {
			return fail(err)
		}
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return fail(err)
		}

		// If duplicating (e.g. foo.md -> foo_1.md), update the automation's name to match the new stem.
		if it.Duplicate {
			newStem := stemOf(it.DstKey)
			if renamed, ok, rErr := setNameInData(it.SrcKey, data, newStem, "", true); rErr == nil && ok {
				data = renamed
			}
		}

		if it.Collides {
			trashAct, err := dstStore.Trash(dstRel)
			if err != nil {
				return fail(err)
			}
			done = append(done, trashAct)
		}

		createAct, err := dstStore.Create(dstRel, data)
		if err != nil {
			return fail(err)
		}
		done = append(done, createAct)

		if cut {
			cutAct, err := srcStore.Trash(srcRel)
			if err != nil {
				return fail(err)
			}
			done = append(done, cutAct)
		}

		if firstDst == "" {
			firstDst = it.DstKey
		}
	}

	if len(done) == 0 {
		return undo.Action{}, "", nil
	}
	desc := "paste " + firstDst
	if len(plan.Items) > 1 {
		desc = fmt.Sprintf("paste %d automations", len(plan.Items))
	}
	return undo.Group(desc, done...), firstDst, nil
}

func freeDuplicateFilename(st store.Store, folder, stem string) (string, error) {
	for n := 1; n <= maxDuplicates; n++ {
		candidate := fmt.Sprintf("%s_%d%s", stem, n, ext)
		taken, err := st.Exists(filepath.Join(DirName, folder, candidate))
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", ErrNoFreeName
}
