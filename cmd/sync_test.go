package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isdg/hr/internal/syncer"
	"github.com/isdg/hr/internal/vault"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestChangedSidecars(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+k+"_NAME", "hr test")
		t.Setenv("GIT_"+k+"_EMAIL", "hr@example.com")
	}
	v := &vault.Vault{Root: t.TempDir()}
	feed := filepath.Join(v.FeedsDir(), "x")
	if err := os.MkdirAll(feed, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(name string) string {
		p := filepath.Join(feed, name)
		if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, name := range []string{
		"edited.md", "edited.meta.toml", "gone.md", "gone.meta.toml",
		"read.md",
	} {
		put(name)
	}
	gitIn(t, v.Root, "init", "--quiet")
	gitIn(t, v.Root, "add", ".")
	gitIn(t, v.Root, "commit", "--quiet", "-m", "vault")

	edited := filepath.Join(feed, "edited.meta.toml")
	if err := os.WriteFile(edited, []byte("read = true"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(feed, "gone.meta.toml")
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	read := put("read.meta.toml")
	put("pending.md")
	put("pending.meta.toml")
	written := put("written.md")
	withWritten := put("written.meta.toml")
	put("notes.txt")

	got, err := changedSidecars(t.Context(), v, []string{written})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{edited, gone, read, withWritten}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("changedSidecars =\n%q\nwant\n%q", got, want)
	}
}

// Archived feeds are counted in the footer but not listed as due for an
// update by hand; plain manual feeds still are.
func TestPrintSyncSummaryArchived(t *testing.T) {
	r := &syncer.Result{Feeds: []syncer.FeedResult{
		{Name: "alpha", New: 2, Total: 5},
		{Name: "pg", Manual: true, Total: 18},
		{Name: "godel", Manual: true, Archived: true, Total: 9},
		{Name: "turing", Manual: true, Archived: true, Total: 4},
	}}
	var buf bytes.Buffer
	printSyncSummary(&buf, styler{}, r, time.Second)
	out := buf.String()

	if !strings.Contains(out, "update by hand") ||
		!strings.Contains(out, "    pg") {
		t.Errorf("manual feed pg not listed:\n%s", out)
	}
	for _, name := range []string{"godel", "turing"} {
		if strings.Contains(out, name) {
			t.Errorf("archived feed %s listed:\n%s", name, out)
		}
	}
	footer := "2 new · 0 feeds unchanged · 1 feed manual" +
		" · 2 archived · 0 errors"
	if !strings.Contains(out, footer) {
		t.Errorf("footer missing %q:\n%s", footer, out)
	}
}

func TestLiveLineArchived(t *testing.T) {
	fr := syncer.FeedResult{Name: "godel", Manual: true, Archived: true}
	if got := liveLine(styler{}, 5, 1, 1, 1, fr); !strings.HasSuffix(
		got, "godel  · archived") {
		t.Errorf("liveLine = %q, want it to end with the archived status", got)
	}
}

func TestSkippedCounts(t *testing.T) {
	for _, tt := range []struct {
		fr   syncer.FeedResult
		want string
	}{
		{syncer.FeedResult{Name: "tg", New: 2, Skipped: []string{"a"}},
			"tg  +2 new · 1 skipped"},
		{syncer.FeedResult{Name: "tg", Skipped: []string{"a", "b"}},
			"tg  · 2 skipped"},
	} {
		if got := liveLine(styler{}, 2, 1, 1, 1, tt.fr); !strings.HasSuffix(
			got, tt.want) {
			t.Errorf("liveLine = %q, want suffix %q", got, tt.want)
		}
	}

	r := &syncer.Result{Feeds: []syncer.FeedResult{
		{Name: "tg", Total: 7, Skipped: []string{"a", "b"}},
		{Name: "rss"},
	}}
	var buf bytes.Buffer
	printSyncSummary(&buf, styler{}, r, time.Second)
	for _, want := range []string{
		"tg  +0   (7 total, 2 skipped)",
		"0 new · 2 skipped · 1 feed unchanged · 0 errors",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("summary lacks %q:\n%s", want, buf.String())
		}
	}
}

func TestPrintPruned(t *testing.T) {
	pruned := []syncer.Pruned{
		{Feed: "datasecrets", Title: "An\n ad", Pattern: "erid"},
		{Feed: "ldt", Title: "Promo", Pattern: "#реклама"},
	}
	var buf bytes.Buffer
	printPruned(&buf, styler{}, pruned, true)
	want := "  datasecrets  An ad  (erid)\n" +
		"  ldt          Promo  (#реклама)\n" +
		"✓ would prune 2 articles\n"
	if buf.String() != want {
		t.Errorf("got\n%s\nwant\n%s", buf.String(), want)
	}
}
