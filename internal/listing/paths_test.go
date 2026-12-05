package listing

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/isdg/hr/internal/bookmark"
	"github.com/isdg/hr/internal/history"
	"github.com/isdg/hr/internal/vault"
)

// byTitle lists the whole vault and maps each title to its item.
func byTitle(t *testing.T, v *vault.Vault) map[string]Item {
	t.Helper()
	all, err := List(v, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	m := make(map[string]Item, len(all))
	for _, it := range all {
		m[it.Title] = it
	}
	return m
}

// An article named by path lists exactly as it does in the full
// listing, whatever spelling of the path was given.
func TestListPaths(t *testing.T) {
	v := testVault(t)
	all := byTitle(t, v)
	nested, deep := all["nested"], all["deep"]

	t.Chdir(filepath.Dir(nested.Path))
	items, err := List(v, Filter{Paths: []string{
		filepath.Base(nested.Path), deep.Path, nested.Path,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want nested and deep once each: %+v",
			len(items), items)
	}
	for _, it := range items {
		if want := all[it.Title]; !reflect.DeepEqual(it, want) {
			t.Errorf("by path %+v\nfull list %+v", it, want)
		}
	}
}

// The rest of the filter still decides membership, so a path that no
// longer matches lists nothing rather than failing.
func TestListPathsKeepsFilter(t *testing.T) {
	v := testVault(t)
	all := byTitle(t, v)
	paths := []string{all["nested"].Path, all["deep"].Path}

	items, err := List(v, Filter{Paths: paths, Unread: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"nested"}) {
		t.Errorf("unread of nested, deep = %v, want [nested]", got)
	}
	items, err = List(v, Filter{Paths: paths[1:], Unread: true})
	if err != nil || items == nil || len(items) != 0 {
		t.Errorf("unread of deep = %#v, %v; want an empty list", items, err)
	}
}

func TestListPathsRejects(t *testing.T) {
	v := testVault(t)
	outside := filepath.Join(t.TempDir(), "x.md")
	if err := os.WriteFile(outside, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(v.FeedsDir(), "lobsters", "missing.md"),
		outside,
	} {
		if items, err := List(v, Filter{Paths: []string{p}}); err == nil {
			t.Errorf("List(%s) = %v, want an error", p, titles(items))
		}
	}
}

// Naming articles reads their current state without touching the index,
// so the panel's per-row refresh costs no rewrite of the whole cache.
func TestListPathsLeavesIndex(t *testing.T) {
	v := testVault(t)
	nested := byTitle(t, v)["nested"]
	before, err := os.ReadFile(v.IndexPath())
	if err != nil {
		t.Fatal(err)
	}
	sidecar := nested.Path[:len(nested.Path)-len(".md")] + ".meta.toml"
	err = os.WriteFile(sidecar, []byte("read = true\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	items, err := List(v, Filter{Paths: []string{nested.Path}})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || !items[0].Read {
		t.Errorf("by path = %+v, want nested read", items)
	}
	after, err := os.ReadFile(v.IndexPath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("listing by path rewrote the index")
	}
}

func TestRecentPaths(t *testing.T) {
	v := recentVault(t)
	all := byTitle(t, v)
	hist := []history.Entry{
		opened(t, v, "hour", time.Hour),
		opened(t, v, "bc", time.Minute),
	}
	items, err := Recent(v, Filter{Paths: []string{
		all["hour"].Path, all["days3"].Path,
	}}, hist)
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"hour"}) {
		t.Fatalf("recent of hour, days3 = %v, want [hour]", got)
	}
	if items[0].Opened == nil {
		t.Error("hour lost its open time")
	}
}

func TestBookmarksPaths(t *testing.T) {
	v := recentVault(t)
	all := byTitle(t, v)
	var entries []bookmark.Entry
	for _, title := range []string{"hour", "bc"} {
		k := history.KeyFor(all[title].Feed, all[title].Path)
		entries = append(entries, bookmark.Entry{At: time.Now(),
			Feed: k.Feed, ID: k.ID, Position: bookmark.Position{Line: 3}})
	}
	items, err := Bookmarks(v, Filter{Paths: []string{
		all["bc"].Path, all["days3"].Path,
	}}, entries)
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"bc"}) {
		t.Fatalf("bookmarks of bc, days3 = %v, want [bc]", got)
	}
	if items[0].Bookmark == nil || items[0].BookmarkedAt == nil {
		t.Error("bc lost its bookmark")
	}
}
