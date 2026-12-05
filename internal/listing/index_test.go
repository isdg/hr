package listing

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/isdg/hr/internal/vault"
)

// indexFiles maps each file in the index to its contents.
func indexFiles(t *testing.T, v *vault.Vault) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(v.IndexDir())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(v.IndexDir(), e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(data)
	}
	return files
}

func listAll(t *testing.T, v *vault.Vault) []Item {
	t.Helper()
	items, err := List(v, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// The index has a shard per directory holding articles, named after it.
func TestIndexShardsByDirectory(t *testing.T) {
	v := testVault(t)
	listAll(t, v)
	want := []string{"books%2Fplato.json", "humans%2Farchive%2Fewd.json",
		"humans%2Fmatklad.json", "lobsters.json"}
	if got := slices.Sorted(maps.Keys(indexFiles(t, v))); !slices.Equal(got,
		want) {
		t.Errorf("shards = %v, want %v", got, want)
	}
}

// An article whose files keep their mod times is taken from the index,
// not parsed again; a new mod time parses it afresh.
func TestIndexReusesUnchangedArticles(t *testing.T) {
	v := testVault(t)
	flat := byTitle(t, v)["flat"].Path
	info, err := os.Stat(flat)
	if err != nil {
		t.Fatal(err)
	}
	retitled := "---\ntitle: \"renamed\"\nfeed: \"lobsters\"\n---\n"
	if err := os.WriteFile(flat, []byte(retitled), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(flat, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, ok := byTitle(t, v)["flat"]; !ok {
		t.Error("unchanged mod time, yet the article was parsed again")
	}
	later := info.ModTime().Add(time.Second)
	if err := os.Chtimes(flat, later, later); err != nil {
		t.Fatal(err)
	}
	if _, ok := byTitle(t, v)["renamed"]; !ok {
		t.Error("new mod time, yet the index kept the old title")
	}
}

// Marking one article read rewrites its directory's shard alone.
func TestIndexRewritesOnlyTheChangedShard(t *testing.T) {
	v := testVault(t)
	nested := byTitle(t, v)["nested"].Path
	before := indexFiles(t, v)
	sidecar := nested[:len(nested)-len(".md")] + ".meta.toml"
	if err := os.WriteFile(sidecar, []byte("read = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	listAll(t, v)
	after := indexFiles(t, v)
	var changed []string
	for name := range after {
		if after[name] != before[name] {
			changed = append(changed, name)
		}
	}
	if !slices.Equal(changed, []string{"humans%2Fmatklad.json"}) {
		t.Errorf("rewrote %v, want only humans/matklad's shard", changed)
	}
}

// A feed folder gone from the vault takes its shard with it, as does the
// single-file index of older versions.
func TestIndexPrunes(t *testing.T) {
	v := testVault(t)
	listAll(t, v)
	legacy := filepath.Join(v.MetaDir(), "index.json")
	if err := os.WriteFile(legacy, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(v.FeedsDir(), "books")); err != nil {
		t.Fatal(err)
	}
	if got := titles(listAll(t, v)); slices.Contains(got, "book") {
		t.Errorf("listed %v after its feed folder went", got)
	}
	if _, ok := indexFiles(t, v)["books%2Fplato.json"]; ok {
		t.Error("the shard of a removed folder stayed")
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("the single-file index stayed: %v", err)
	}
}

// A shard that cannot be read is rebuilt from the articles.
func TestIndexHealsACorruptShard(t *testing.T) {
	v := testVault(t)
	listAll(t, v)
	shard := filepath.Join(v.IndexDir(), "lobsters.json")
	if err := os.WriteFile(shard, []byte("{trunc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := len(listAll(t, v)); got != 4 {
		t.Errorf("listed %d articles, want 4", got)
	}
	data, err := os.ReadFile(shard)
	if err != nil || !json.Valid(data) {
		t.Errorf("shard not rewritten: %q, %v", data, err)
	}
}

func TestStatIndex(t *testing.T) {
	v := testVault(t)
	if s := StatIndex(v); s.Exists || !s.Stale() {
		t.Errorf("before any list: %+v, want missing and stale", s)
	}
	listAll(t, v)
	s := StatIndex(v)
	if !s.Exists || s.Stale() || s.Entries != 4 || s.Path != v.IndexDir() {
		t.Errorf("after a list: %+v, want 4 current entries", s)
	}
	shard := filepath.Join(v.IndexDir(), "lobsters.json")
	if err := os.WriteFile(shard, []byte("{trunc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := StatIndex(v); !s.Stale() || s.Entries != 3 {
		t.Errorf("with a corrupt shard: %+v, want stale, 3 entries", s)
	}
	if err := ClearIndex(v); err != nil {
		t.Fatal(err)
	}
	if s := StatIndex(v); s.Exists {
		t.Errorf("after clearing: %+v, want missing", s)
	}
	if n, err := RebuildIndex(v); err != nil || n != 4 {
		t.Errorf("rebuild = %d, %v; want 4", n, err)
	}
}

// Shard names are escaped paths, so no two folders, nor a folder and
// feeds/ itself, can share one.
func TestShardName(t *testing.T) {
	v := &vault.Vault{Root: "/v"}
	names := map[string]string{
		"/v/feeds":             "%2E.json",
		"/v/feeds/a":           "a.json",
		"/v/feeds/a/b":         "a%2Fb.json",
		"/v/feeds/a%2Fb":       "a%252Fb.json",
		"/v/feeds/%2E":         "%252E.json",
		"/v/feeds/with space":  "with%20space.json",
		"/v/feeds/élégant/sub": "%C3%A9l%C3%A9gant%2Fsub.json",
	}
	for dir, want := range names {
		if got := shardName(v, dir); got != want {
			t.Errorf("shardName(%s) = %q, want %q", dir, got, want)
		}
	}
}

// An article directly in feeds/ is listed like any other.
func TestIndexListsTheFeedsRoot(t *testing.T) {
	v := testVault(t)
	mkArticle(t, v, "", "rooted", false)
	if _, ok := byTitle(t, v)["rooted"]; !ok {
		t.Error("article in feeds/ not listed")
	}
	if _, ok := byTitle(t, v)["rooted"]; !ok {
		t.Error("article in feeds/ lost on a cached list")
	}
}

// BenchmarkList lists a vault of 10k articles in 50 feeds from a warm
// index, the common case of opening or refreshing a panel.
func BenchmarkList(b *testing.B) {
	v := &vault.Vault{Root: b.TempDir(), State: b.TempDir()}
	for f := range 50 {
		dir := filepath.Join(v.FeedsDir(), fmt.Sprintf("feed%02d", f))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		for a := range 200 {
			body := fmt.Sprintf("---\ntitle: \"t%d\"\nfeed: \"feed%02d\"\n"+
				"published: \"2024-01-01T00:00:00Z\"\n---\n", a, f)
			name := filepath.Join(dir, fmt.Sprintf("2024-01-01-t%d-%08x.md",
				a, a))
			if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	if _, err := List(v, Filter{}); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := List(v, Filter{}); err != nil {
			b.Fatal(err)
		}
	}
}
