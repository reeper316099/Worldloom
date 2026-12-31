package server

// The app's view of <data>/backups: list the zips, bring a world back from one, and delete old ones.
//
// A zip is either one world (backups/<slug>/, world.json at its root) or the whole library (backups/launch/,
// one <slug>/ folder per world). Restoring never writes into an existing world: if the world is still there,
// the backup comes back as a second world beside it.

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

// BackupWorld is one world held in a backup zip.
type BackupWorld struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Exists    bool   `json:"exists"` // a world with this slug is in the library now
	Encrypted bool   `json:"encrypted"`
}

// BackupEntry is one zip. ID is "<folder>/<file>" under backups/.
type BackupEntry struct {
	ID        string        `json:"id"`
	Library   bool          `json:"library"` // holds every world, not just one
	Reason    string        `json:"reason"`
	CreatedAt string        `json:"createdAt"`
	Bytes     int64         `json:"bytes"`
	Worlds    []BackupWorld `json:"worlds"`
}

// BackupList is everything under backups/, newest first. OtherBytes is the small recovery copies, which stay.
type BackupList struct {
	Backups    []BackupEntry `json:"backups"`
	TotalBytes int64         `json:"totalBytes"`
	OtherBytes int64         `json:"otherBytes"`
}

const backupStamp = "2006-01-02T15-04-05-000Z"

func (m *WorldManager) backupsDir() string { return filepath.Join(m.DataDir, "backups") }

func zipText(f *zip.File) []byte {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
	return b
}

// zipWorlds says which worlds a zip holds, from its file list. prefix is "" for a one-world zip.
func zipWorlds(file, set string) (worlds []BackupWorld, library bool) {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return nil, false
	}
	defer zr.Close()
	byName := map[string]*zip.File{}
	for _, f := range zr.File {
		byName[f.Name] = f
	}
	read := func(slug, prefix string) {
		w := BackupWorld{Slug: slug, Name: slug}
		var doc struct {
			Name  string `json:"name"`
			Label string `json:"label"`
		}
		if f := byName[prefix+CryptoFile]; f != nil {
			w.Encrypted = true // world.json is ciphertext; only the label is readable
			if json.Unmarshal(zipText(f), &doc) == nil && doc.Label != "" {
				w.Name = doc.Label
			}
		} else if json.Unmarshal(zipText(byName[prefix+"world.json"]), &doc) == nil && doc.Name != "" {
			w.Name = doc.Name
		}
		worlds = append(worlds, w)
	}
	if byName["world.json"] != nil {
		if worldSlugRe.MatchString(set) {
			read(set, "")
		}
		return worlds, false
	}
	for name := range byName {
		if slug, rest := path.Split(name); rest == "world.json" {
			if slug = strings.TrimSuffix(slug, "/"); worldSlugRe.MatchString(slug) {
				read(slug, slug+"/")
			}
		}
	}
	sort.Slice(worlds, func(i, j int) bool { return worlds[i].Name < worlds[j].Name })
	return worlds, true
}

// Backups lists every backup zip.
func (m *WorldManager) Backups() (BackupList, error) {
	out := BackupList{Backups: []BackupEntry{}, TotalBytes: dirSize(m.backupsDir())}
	have := map[string]bool{}
	for _, s := range m.Slugs() {
		have[s] = true
	}
	var zipped int64
	sets, err := os.ReadDir(m.backupsDir())
	if err != nil && !os.IsNotExist(err) {
		return out, err
	}
	for _, set := range sets {
		if !set.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(m.backupsDir(), set.Name()))
		for _, f := range files {
			info, err := f.Info()
			if err != nil || f.IsDir() || !strings.HasSuffix(f.Name(), ".zip") {
				continue
			}
			e := BackupEntry{ID: set.Name() + "/" + f.Name(), Bytes: info.Size(), Reason: "manual", CreatedAt: info.ModTime().UTC().Format(time.RFC3339)}
			if n := len(backupStamp); len(f.Name()) > n+1 {
				if t, err := time.Parse("2006-01-02T15-04-05Z", f.Name()[:19]+"Z"); err == nil {
					e.CreatedAt = t.Format(time.RFC3339)
					e.Reason = strings.TrimSuffix(f.Name()[n+1:], ".zip")
				}
			}
			e.Worlds, e.Library = zipWorlds(filepath.Join(m.backupsDir(), set.Name(), f.Name()), set.Name())
			for i := range e.Worlds {
				e.Worlds[i].Exists = have[e.Worlds[i].Slug]
			}
			if e.Worlds == nil {
				e.Worlds = []BackupWorld{}
			}
			zipped += e.Bytes
			out.Backups = append(out.Backups, e)
		}
	}
	out.OtherBytes = out.TotalBytes - zipped
	sort.Slice(out.Backups, func(i, j int) bool {
		a, b := out.Backups[i], out.Backups[j]
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt > b.CreatedAt
		}
		return a.ID > b.ID
	})
	return out, nil
}

// backupFile turns an ID from the client into a path, only ever a zip that is really in the list.
func (m *WorldManager) backupFile(id string) (BackupEntry, string, error) {
	list, err := m.Backups()
	if err != nil {
		return BackupEntry{}, "", err
	}
	for _, e := range list.Backups {
		if e.ID == id {
			return e, filepath.Join(m.backupsDir(), filepath.FromSlash(e.ID)), nil
		}
	}
	return BackupEntry{}, "", notFound("backup")
}

// RestoreBackup brings one world back out of a zip and returns its slug.
func (m *WorldManager) RestoreBackup(id, world string) (string, error) {
	lock := m.slugLock("*restore*") // not a legal slug, so it can't collide with a world's lock
	lock.Lock()
	defer lock.Unlock()
	e, file, err := m.backupFile(id)
	if err != nil {
		return "", err
	}
	var held *BackupWorld
	for i := range e.Worlds {
		if e.Worlds[i].Slug == world {
			held = &e.Worlds[i]
		}
	}
	if held == nil {
		return "", notFound("world in this backup")
	}
	prefix := ""
	if e.Library {
		prefix = world + "/"
	}
	taken := func(s string) bool { _, err := os.Stat(filepath.Join(m.worldsDir(), s)); return err == nil }
	slug := world
	if taken(slug) {
		// a copy needs its own slug written inside world.json, which needs the passphrase
		if held.Encrypted {
			return "", conflict("This encrypted world is still in your library. Delete it first, then restore the backup.")
		}
		slug = world + "-restored"
		for i := 2; taken(slug); i++ {
			slug = world + "-restored-" + strconv.Itoa(i)
		}
	}
	// unpack beside the worlds folder, then move it in whole, so a half-restored world never appears
	tmp, err := os.MkdirTemp(m.DataDir, ".restoring-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := jsonstore.RestoreZip(file, tmp, prefix); err != nil {
		return "", badRequest("this backup could not be read: %s", err.Error())
	}
	if err := os.MkdirAll(m.worldsDir(), 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(m.worldsDir(), slug)
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	if slug != world {
		repo, err := m.Get(slug)
		if err == nil {
			_, err = repo.UpdateWorld(func(w *shared.World) error {
				w.Slug, w.Name, w.SyncID = slug, w.Name+" (restored)", "" // a second world must not sync as the first
				return nil
			})
		}
		if err != nil {
			m.dropRepo(slug)
			_ = os.RemoveAll(dest)
			return "", badRequest("this backup could not be opened: %s", err.Error())
		}
	}
	return slug, nil
}

// DeleteBackup removes one zip for good.
func (m *WorldManager) DeleteBackup(id string) error {
	_, file, err := m.backupFile(id)
	if err != nil {
		return err
	}
	return os.Remove(file)
}

// PruneBackups keeps the newest `keep` zips in each backup folder and deletes the older ones. keep is at least 1,
// so it never removes the only copy of anything.
func (m *WorldManager) PruneBackups(keep int) (removed int, freed int64, err error) {
	if keep < 1 {
		return 0, 0, badRequest("keep at least one backup")
	}
	list, err := m.Backups()
	if err != nil {
		return 0, 0, err
	}
	seen := map[string]int{}
	for _, e := range list.Backups { // newest first
		set := path.Dir(e.ID)
		if seen[set]++; seen[set] <= keep {
			continue
		}
		if err := os.Remove(filepath.Join(m.backupsDir(), filepath.FromSlash(e.ID))); err != nil {
			return removed, freed, err
		}
		removed, freed = removed+1, freed+e.Bytes
	}
	return removed, freed, nil
}
