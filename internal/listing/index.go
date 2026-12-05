package listing

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/isdg/hr/internal/meta"
	"github.com/isdg/hr/internal/vault"
)

// indexVersion bumps whenever the cached Item shape changes, forcing a
// full rebuild on the next list.
const indexVersion = 5

type indexEntry struct {
	MDMod   int64 `json:"md"`   // .md mod time, UnixNano
	MetaMod int64 `json:"meta"` // .meta.toml mod time (0 if absent)
	Item    Item  `json:"item"`
}

// A shard caches the articles directly in one directory under feeds/,
// keyed by file name: their paths are the directory's, so not stored.
type shard struct {
	Version int                   `json:"version"`
	Entries map[string]indexEntry `json:"entries"`
}

// feedDir is a directory under feeds/ and the files directly in it.
type feedDir struct {
	path  string
	files []fs.DirEntry
}

// loadAll returns every article in the vault as an Item, reusing cached
// entries whose .md and .meta.toml are both unchanged since the last
// list. Results are unfiltered and unsorted. Directories are scanned in
// parallel, each against its own shard of the index, which is rewritten
// only when something in it was added, refreshed, or dropped.
func loadAll(v *vault.Vault) ([]Item, error) {
	dirs, err := feedDirs(v.FeedsDir())
	if err != nil {
		return nil, err
	}
	found := make([][]Item, len(dirs))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(dirs)) {
		wg.Go(func() {
			for i := range next {
				found[i] = scanDir(v, dirs[i])
			}
		})
	}
	for i := range dirs {
		next <- i
	}
	close(next)
	wg.Wait()
	pruneShards(v, dirs)
	return slices.Concat(found...), nil
}

// feedDirs walks root, gathering each directory with the files directly
// in it. It only reads directories: stat calls are left to scanDir, which
// makes them in parallel.
func feedDirs(root string) ([]feedDir, error) {
	var dirs []feedDir
	at := map[string]int{}
	err := filepath.WalkDir(root,
		func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				at[path] = len(dirs)
				dirs = append(dirs, feedDir{path: path})
				return nil
			}
			i := at[filepath.Dir(path)]
			dirs[i].files = append(dirs[i].files, d)
			return nil
		})
	return dirs, err
}

// scanDir returns the articles directly in d, reusing the entries of its
// shard whose files are unchanged. An unreadable article is skipped.
func scanDir(v *vault.Vault, d feedDir) []Item {
	mod := make(map[string]int64, len(d.files))
	var names []string
	for _, f := range d.files {
		info, err := f.Info()
		if err != nil {
			continue
		}
		mod[f.Name()] = info.ModTime().UnixNano()
		if strings.HasSuffix(f.Name(), ".md") {
			names = append(names, f.Name())
		}
	}

	path := shardPath(v, d.path)
	old := loadShard(path)
	next := shard{
		Version: indexVersion,
		Entries: make(map[string]indexEntry, len(names)),
	}
	items := make([]Item, 0, len(names))
	dirty := len(old.Entries) != len(names)
	group := v.GroupOf(d.path)
	for _, name := range names {
		mdMod, metaMod := mod[name], mod[meta.Path(name)]
		e, ok := old.Entries[name]
		if !ok || e.MDMod != mdMod || e.MetaMod != metaMod {
			it, err := loadItem(filepath.Join(d.path, name), group,
				metaMod != 0)
			if err != nil {
				dirty = true
				continue
			}
			e = indexEntry{MDMod: mdMod, MetaMod: metaMod, Item: it}
			dirty = true
		}
		e.Item.Path = ""
		next.Entries[name] = e
		e.Item.Path = filepath.Join(d.path, name)
		items = append(items, e.Item)
	}
	if dirty {
		// Best effort: a failed write just rebuilds next time.
		_ = saveShard(path, next)
	}
	return items
}

// shardPath is where the index keeps the shard of directory dir.
func shardPath(v *vault.Vault, dir string) string {
	return filepath.Join(v.IndexDir(), shardName(v, dir))
}

// shardName escapes dir, relative to feeds/, into one file name; "." is
// unreserved in URLs, so feeds/ itself gets an escape no directory can.
func shardName(v *vault.Vault, dir string) string {
	rel, err := filepath.Rel(v.FeedsDir(), dir)
	if err != nil || rel == "." {
		return "%2E.json"
	}
	return url.PathEscape(filepath.ToSlash(rel)) + ".json"
}

// pruneShards removes every file in the index but the shards of dirs,
// and the single-file index hr kept before shards.
func pruneShards(v *vault.Vault, dirs []feedDir) {
	keep := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		keep[shardName(v, d.path)] = true
	}
	entries, _ := os.ReadDir(v.IndexDir())
	for _, e := range entries {
		if !keep[e.Name()] {
			_ = os.Remove(filepath.Join(v.IndexDir(), e.Name()))
		}
	}
	_ = os.Remove(legacyIndexPath(v))
}

func legacyIndexPath(v *vault.Vault) string {
	return filepath.Join(v.MetaDir(), "index.json")
}

// loadShard reads the shard at path, returning an empty one if it is
// missing, unreadable, corrupt, or from another version.
func loadShard(path string) shard {
	empty := shard{Version: indexVersion, Entries: map[string]indexEntry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var s shard
	if json.Unmarshal(data, &s) != nil || s.Version != indexVersion {
		return empty
	}
	if s.Entries == nil {
		s.Entries = map[string]indexEntry{}
	}
	return s
}

// saveShard writes s to path, or removes the shard when s is empty.
func saveShard(path string, s shard) error {
	if len(s.Entries) == 0 {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Stat summarizes the on-disk listing cache for `hr index`. It never
// modifies the index.
type Stat struct {
	Path        string // index directory
	Exists      bool   // the index holds a shard
	Version     int    // oldest shard version (0 if one is corrupt)
	WantVersion int    // version the current binary expects
	Entries     int    // cached article count
}

// Stale reports whether the next list will discard and rebuild some of
// the cache (missing, corrupt, or a version the binary no longer accepts).
func (s Stat) Stale() bool { return !s.Exists || s.Version != s.WantVersion }

// StatIndex reports the state of the on-disk listing index without
// touching it.
func StatIndex(v *vault.Vault) Stat {
	s := Stat{Path: v.IndexDir(), WantVersion: indexVersion}
	entries, _ := os.ReadDir(s.Path)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var sh shard
		data, err := os.ReadFile(filepath.Join(s.Path, e.Name()))
		if err != nil || json.Unmarshal(data, &sh) != nil {
			sh = shard{}
		}
		if !s.Exists || sh.Version < s.Version {
			s.Version = sh.Version
		}
		s.Exists = true
		s.Entries += len(sh.Entries)
	}
	return s
}

// ClearIndex removes the on-disk listing cache. A missing one is not an
// error.
func ClearIndex(v *vault.Vault) error {
	if err := os.RemoveAll(v.IndexDir()); err != nil {
		return err
	}
	err := os.Remove(legacyIndexPath(v))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// RebuildIndex discards the cache and re-parses every article from disk,
// returning the number of articles indexed.
func RebuildIndex(v *vault.Vault) (int, error) {
	if err := ClearIndex(v); err != nil {
		return 0, err
	}
	items, err := loadAll(v)
	if err != nil {
		return 0, err
	}
	return len(items), nil
}
