package article

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// After `hr edit` renames an article (new date/slug, same id), a
// subsequent sync of the same feed item must dedup by id and not write a
// duplicate under the original name.
func TestWriteDedupByID(t *testing.T) {
	// Write now takes the feed directory itself: the caller (sync) is
	// what resolves where a feed lives under feeds/.
	dir := filepath.Join(t.TempDir(), "demo")
	a := &Article{
		Title:     "Old Title",
		URL:       "http://example.com/x",
		Published: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		FeedName:  "demo",
		GUID:      "http://example.com/x",
		Body:      "hi",
	}

	created, path, err := Write(dir, a)
	if err != nil || !created {
		t.Fatalf("first write: created=%v err=%v", created, err)
	}

	// Simulate `hr edit`: rename to a different date/slug, same id.
	id, ok := IDFromName(filepath.Base(path))
	if !ok {
		t.Fatalf("could not extract id from %q", path)
	}
	newName := NameFor("New Title", time.Date(-350, 1, 1, 0, 0, 0, 0, time.UTC), id)
	renamed := filepath.Join(dir, newName)
	if err := os.Rename(path, renamed); err != nil {
		t.Fatal(err)
	}

	// Re-sync the same feed item: must skip, returning the renamed file.
	created2, p2, err := Write(dir, a)
	if err != nil {
		t.Fatal(err)
	}
	if created2 {
		t.Fatal("re-wrote article after rename; dedup is not id-based")
	}
	if p2 != renamed {
		t.Fatalf("dedup returned %q, want %q", p2, renamed)
	}
	hits, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(hits) != 1 {
		t.Fatalf("want exactly 1 article file, got %d: %v", len(hits), hits)
	}
}

func TestSlugify(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Ironies of Automation", "ironies-of-automation"},
		{"Don't panic: a guide", "don-t-panic-a-guide"},
		{"Время Валеры", "vremia-valery"},
		{"Gödel’s proof", "godel-s-proof"},
		{"中文", "zhong-wen"},
		{"🎙🎙", "untitled"},
		{"", "untitled"},
		{strings.Repeat("ab ", 40), strings.TrimRight(
			strings.Repeat("ab-", 20), "-")},
	} {
		if got := slugify(tc.in); got != tc.want {
			t.Errorf("slugify(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// A synced article loses its emoji when written, but keeps the id its
// source gives it, and Fmt strips an old file the same way.
func TestEmoji(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "demo")
	a := &Article{
		Title:     "🔥 Новость",
		Published: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		FeedName:  "demo",
		Body:      "🔥 Новость\n\nТекст 🚀 и `код 😊`.",
	}
	id := a.ID()
	_, path, err := Write(dir, a)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := IDFromName(filepath.Base(path)); got != id {
		t.Errorf("id %s, want the raw title's %s", got, id)
	}
	fm, body, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if fm.Title != "Новость" || HasEmoji(fm, body) ||
		!strings.Contains(string(body), "`код 😊`") {
		t.Errorf("title %q, body:\n%s", fm.Title, body)
	}

	old := filepath.Join(dir, "2026-01-02-old-89abcdef.md")
	raw := "---\ntitle: \"🔥 Old\"\n---\n\n# 🔥 Old\n\nText 🚀\n"
	for _, strip := range []bool{false, true} {
		if err := os.WriteFile(old, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		changed, err := Fmt(old, strip)
		if err != nil || changed != strip {
			t.Fatalf("Fmt(strip %v) = %v, %v", strip, changed, err)
		}
		fm, body, _ := ReadFile(old)
		if HasEmoji(fm, body) == strip {
			t.Errorf("strip %v: title %q, body %q", strip, fm.Title, body)
		}
	}
	if fm, body, _ := ReadFile(old); fm.Title != "Old" ||
		string(body) != "# Old\n\nText\n" {
		t.Errorf("Fmt wrote title %q, body %q", fm.Title, body)
	}
}

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]string{
		"🔥 Hot  news\n": "Hot news", "🔥🔥": "(untitled)", "": "",
	} {
		if got := CleanTitle(in); got != want {
			t.Errorf("CleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
