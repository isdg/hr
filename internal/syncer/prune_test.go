package syncer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/tombstone"
)

// Sync never deletes an article a new pattern matches; prune does.
func TestPrune(t *testing.T) {
	ch := &fakeChannel{adEvery: 10}
	srv := httptest.NewServer(ch)
	defer srv.Close()
	v := newVault(t)
	cfg := &config.Config{Feeds: []config.Feed{
		{Name: "chan", URL: "https://t.me/s/chan"},
		{Name: "book", Tags: []string{config.TagManual}},
	}}
	opts := Options{Vault: v, Config: cfg, FeedName: "chan",
		Client: &http.Client{Transport: asTelegram{srv}}}
	ch.n.Store(30)
	if _, err := Run(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(v.FeedsDir(), "book")
	writeFile(t, filepath.Join(book, "2026-01-01-ad-0123abcd.md"),
		"---\ntitle: ad\n---\n\nerid: 2VtzqwXYZab\n")
	writeFile(t, filepath.Join(v.FeedsDir(), "chan", "README.md"),
		"erid: 2VtzqwXYZab\n")

	cfg.Skip = []string{eridPattern}
	res, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if fr := res.Feeds[0]; fr.New != 0 || len(fr.Skipped) != 0 {
		t.Fatalf("sync after adding a pattern: new %d skipped %d",
			fr.New, len(fr.Skipped))
	}

	popts := PruneOptions{Vault: v, Config: cfg, DryRun: true}
	pruned, err := Prune(popts)
	if err != nil || len(pruned) != 3 || pruned[0].Marker != "" {
		t.Fatalf("dry run: %+v, err %v; want 3 unmarked", pruned, err)
	}
	if n := countArticles(filepath.Dir(pruned[0].Path)); n != 31 {
		t.Errorf("dry run left %d .md files, want 30 and the README", n)
	}

	popts.DryRun = false
	pruned, err = Prune(popts)
	if err != nil || len(pruned) != 3 {
		t.Fatalf("prune: %+v, err %v", pruned, err)
	}
	dir := filepath.Dir(pruned[0].Path)
	if n := countArticles(dir); n != 28 { // 27 posts and the README
		t.Errorf("prune left %d .md files, want 28", n)
	}
	if ids, _ := tombstone.DeletedIDs(dir); len(ids) != 3 {
		t.Errorf("tombstones %v, want 3", ids)
	}
	if n := countArticles(book); n != 1 {
		t.Error("prune touched a manual feed")
	}
	if pruned, err := Prune(popts); err != nil || len(pruned) != 0 {
		t.Errorf("second prune: %+v, err %v; want nothing", pruned, err)
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}
