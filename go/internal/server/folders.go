package server

// Virtual folders for worlds. Worlds stay flat on disk (worlds/<slug>); which folder a world sits in, and
// the folder tree itself, live in config/folders.json. Moving or deleting a folder never touches world files.

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

const maxFolderDepth = 8

// Folder is one node of the world folder tree.
type Folder struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID string  `json:"parentId,omitempty"`
	Order    float64 `json:"order"`
}

// FoldersFile is config/folders.json.
type FoldersFile struct {
	SchemaVersion float64           `json:"schemaVersion"`
	Folders       []Folder          `json:"folders"`
	Worlds        map[string]string `json:"worlds"` // world slug -> folder id
}

var folderIDRe = regexp.MustCompile(`^f_[a-z0-9]{4,32}$`)

func (f *FoldersFile) Normalize() {
	if f.SchemaVersion == 0 {
		f.SchemaVersion = 1
	}
	if f.Folders == nil {
		f.Folders = []Folder{}
	}
	if f.Worlds == nil {
		f.Worlds = map[string]string{}
	}
	for i := range f.Folders {
		f.Folders[i].Name = strings.TrimSpace(f.Folders[i].Name)
	}
}

func (f *FoldersFile) Validate() error {
	verr := func(path, format string, a ...any) error {
		return &shared.ValidationError{Path: path, Message: fmt.Sprintf(format, a...)}
	}
	byID := map[string]*Folder{}
	for i := range f.Folders {
		fo := &f.Folders[i]
		if !folderIDRe.MatchString(fo.ID) {
			return verr(fmt.Sprintf("folders.%d.id", i), "invalid folder id %q", fo.ID)
		}
		if byID[fo.ID] != nil {
			return verr(fmt.Sprintf("folders.%d.id", i), "duplicate folder id %q", fo.ID)
		}
		if fo.Name == "" || utf8.RuneCountInString(fo.Name) > 80 {
			return verr(fmt.Sprintf("folders.%d.name", i), "a folder name needs 1 to 80 characters")
		}
		byID[fo.ID] = fo
	}
	for _, fo := range f.Folders {
		depth := 0
		for p := fo.ParentID; p != ""; p = byID[p].ParentID {
			if byID[p] == nil {
				return verr("folders", "folder %q has an unknown parent %q", fo.Name, p)
			}
			if p == fo.ID || depth >= maxFolderDepth {
				return verr("folders", "folder %q would be nested inside itself or deeper than %d levels", fo.Name, maxFolderDepth)
			}
			depth++
		}
	}
	for slug, id := range f.Worlds {
		if byID[id] == nil {
			return verr("worlds."+slug, "unknown folder %q", id)
		}
	}
	return nil
}

func (m *WorldManager) initFolders() error {
	m.folders = jsonstore.NewJSONFile(filepath.Join(m.DataDir, "config", "folders.json"), jsonstore.Options[FoldersFile]{
		Decode: shared.Decode[FoldersFile], Version: 1, BackupDir: filepath.Join(m.DataDir, "backups", "files", "config"),
		Defaults: func() FoldersFile { f := FoldersFile{}; f.Normalize(); return f },
	})
	_, err := m.folders.Load()
	return err
}

func (m *WorldManager) currentFolders() FoldersFile {
	if m.folders == nil {
		return FoldersFile{Folders: []Folder{}, Worlds: map[string]string{}}
	}
	if f := m.folders.Get(); f != nil {
		return *f
	}
	return FoldersFile{Folders: []Folder{}, Worlds: map[string]string{}}
}

func (m *WorldManager) folderOf(slug string) string { return m.currentFolders().Worlds[slug] }

// forgetFolder drops a deleted world from the folder map.
func (m *WorldManager) forgetFolder(slug string) {
	if m.folders == nil {
		return
	}
	_, _ = m.folders.Update(func(f *FoldersFile) error {
		delete(f.Worlds, slug)
		return nil
	})
}

// FoldersView is GET /folders: the tree plus world placements, with stale entries (worlds deleted outside
// the app) left out.
func (m *WorldManager) FoldersView() FoldersFile {
	f := m.currentFolders()
	live := map[string]bool{}
	for _, s := range m.Slugs() {
		live[s] = true
	}
	worlds := map[string]string{}
	for slug, id := range f.Worlds {
		if live[slug] {
			worlds[slug] = id
		}
	}
	folders := append([]Folder{}, f.Folders...)
	sort.SliceStable(folders, func(i, j int) bool {
		if folders[i].Order != folders[j].Order {
			return folders[i].Order < folders[j].Order
		}
		return localeLess(folders[i].Name, folders[j].Name)
	})
	return FoldersFile{SchemaVersion: 1, Folders: folders, Worlds: worlds}
}

func (m *WorldManager) updateFolders(fn func(f *FoldersFile) error) (FoldersFile, error) {
	m.folderMu.Lock()
	defer m.folderMu.Unlock()
	out, err := m.folders.Update(fn)
	if err != nil {
		var ve *shared.ValidationError
		if errors.As(err, &ve) {
			return out, badRequest("%s", ve.Message)
		}
		return out, err
	}
	m.Emit(map[string]any{"type": "folders-changed"})
	return out, nil
}

func findFolder(f *FoldersFile, id string) *Folder {
	for i := range f.Folders {
		if f.Folders[i].ID == id {
			return &f.Folders[i]
		}
	}
	return nil
}

// FolderInput is the body of POST/PATCH /folders. Pointers: absent = unchanged; ParentID "" = top level.
type FolderInput struct {
	Name     *string  `json:"name"`
	ParentID *string  `json:"parentId"`
	Order    *float64 `json:"order"`
}

func (m *WorldManager) CreateFolder(in FolderInput) (Folder, error) {
	if in.Name == nil {
		return Folder{}, badRequest("name is required")
	}
	fo := Folder{ID: "f_" + randHex(6), Name: strings.TrimSpace(*in.Name)}
	if in.ParentID != nil {
		fo.ParentID = *in.ParentID
	}
	_, err := m.updateFolders(func(f *FoldersFile) error {
		if fo.ParentID != "" && findFolder(f, fo.ParentID) == nil {
			return notFound("parent folder")
		}
		if in.Order != nil {
			fo.Order = *in.Order
		} else { // new folders go last among their siblings
			for _, x := range f.Folders {
				if x.ParentID == fo.ParentID && x.Order >= fo.Order {
					fo.Order = x.Order + 1
				}
			}
		}
		f.Folders = append(f.Folders, fo)
		return nil
	})
	return fo, err
}

func (m *WorldManager) UpdateFolder(id string, in FolderInput) (Folder, error) {
	var out Folder
	_, err := m.updateFolders(func(f *FoldersFile) error {
		fo := findFolder(f, id)
		if fo == nil {
			return notFound("folder")
		}
		if in.Name != nil {
			fo.Name = strings.TrimSpace(*in.Name)
		}
		if in.ParentID != nil {
			if *in.ParentID != "" && findFolder(f, *in.ParentID) == nil {
				return notFound("parent folder")
			}
			fo.ParentID = *in.ParentID
		}
		if in.Order != nil {
			fo.Order = *in.Order
		}
		out = *fo
		return nil // Validate (run by the store) rejects cycles and too-deep nesting
	})
	return out, err
}

// DeleteFolder removes a folder; its worlds and subfolders move up to its parent. Worlds are never deleted.
func (m *WorldManager) DeleteFolder(id string) error {
	_, err := m.updateFolders(func(f *FoldersFile) error {
		fo := findFolder(f, id)
		if fo == nil {
			return notFound("folder")
		}
		parent := fo.ParentID
		kept := f.Folders[:0]
		for _, x := range f.Folders {
			if x.ID == id {
				continue
			}
			if x.ParentID == id {
				x.ParentID = parent
			}
			kept = append(kept, x)
		}
		f.Folders = kept
		for slug, fid := range f.Worlds {
			if fid == id {
				if parent == "" {
					delete(f.Worlds, slug)
				} else {
					f.Worlds[slug] = parent
				}
			}
		}
		return nil
	})
	return err
}

// MoveWorld puts a world into a folder ("" = top level).
func (m *WorldManager) MoveWorld(slug, folderID string) error {
	if !worldSlugRe.MatchString(slug) || !shared.Contains(m.Slugs(), slug) {
		return notFound("world")
	}
	_, err := m.updateFolders(func(f *FoldersFile) error {
		if folderID == "" {
			delete(f.Worlds, slug)
			return nil
		}
		if findFolder(f, folderID) == nil {
			return notFound("folder")
		}
		f.Worlds[slug] = folderID
		return nil
	})
	return err
}
