package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/vault"
)

func TestCheckConfigUnknownKeys(t *testing.T) {
	cfg := &config.Config{
		Unknown: []string{"feeds.user_agent", "feeds.colour", "autocomit"},
	}
	var got []string
	checkConfig(cfg, func(sev Severity, _, format string, args ...any) {
		got = append(got, string(sev)+" "+fmt.Sprintf(format, args...))
	})
	want := []string{
		`warn "user_agent" is set inside a [[feeds]] entry, ` +
			"so it is ignored; move it above the first [[feeds]]",
		`warn unknown key "feeds.colour" is ignored`,
		`warn unknown key "autocomit" is ignored`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestCheckLegacyState(t *testing.T) {
	v := &vault.Vault{Root: t.TempDir(), State: t.TempDir()}
	var warned bool
	add := func(Severity, string, string, ...any) { warned = true }
	checkLegacyState(v, add)
	if warned {
		t.Error("warned with no legacy .hr")
	}
	if err := os.Mkdir(filepath.Join(v.Root, ".hr"), 0o755); err != nil {
		t.Fatal(err)
	}
	checkLegacyState(v, add)
	if !warned {
		t.Error("no warning for a leftover .hr in the vault")
	}
}

func TestCheckConfigArchiveNeedsManual(t *testing.T) {
	cfg := &config.Config{Feeds: []config.Feed{
		{Name: "done", Tags: []string{"manual", "archive"}, Kind: "book"},
		{Name: "polled", URL: "https://x/feed", Tags: []string{"archive"},
			Kind: "blog"},
	}}
	var got []string
	checkConfig(cfg, func(sev Severity, _, format string, args ...any) {
		got = append(got, string(sev)+" "+fmt.Sprintf(format, args...))
	})
	want := []string{
		`warn feed "polled" is tagged "archive" but not "manual", ` +
			"and only a hand-curated feed can be archived",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestCheckFeedDirAboutFile(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{vault.AboutFile, "notes.txt"} {
		err := os.WriteFile(filepath.Join(dir, name), nil, 0o644)
		if err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	checkFeedDir(dir, "a", "feeds/a", true, func(
		sev Severity, path, format string, args ...any,
	) {
		got = append(got, path+": "+fmt.Sprintf(format, args...))
	})
	want := []string{"feeds/a/notes.txt: unexpected file in feed directory"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCheckConfigKinds(t *testing.T) {
	cfg := &config.Config{Feeds: []config.Feed{
		{Name: "ok", URL: "https://x/feed", Kind: "Blog"},
		{Name: "tg", URL: "https://t.me/s/chan"},
		{Name: "typo", URL: "https://x/feed", Kind: "papers"},
		{Name: "clash", URL: "https://t.me/s/chan", Kind: "blog"},
		{Name: "bare", URL: "https://x/feed"},
	}}
	var got []string
	checkConfig(cfg, func(sev Severity, _, format string, args ...any) {
		got = append(got, string(sev)+" "+fmt.Sprintf(format, args...))
	})
	want := []string{
		`error feed "typo" has unknown kind "papers" ` +
			"(blog, tg, paper, book, aggregator)",
		`warn feed "clash" is a Telegram channel but has kind "blog"`,
		`info feed "bare" has no kind`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestCheckConfigBackfill(t *testing.T) {
	for n, want := range map[int]int{0: 0, 1000: 0, -1: 1} {
		cfg := &config.Config{Settings: config.Settings{Backfill: n}}
		var errs int
		checkConfig(cfg, func(sev Severity, _, _ string, _ ...any) {
			if sev == Error {
				errs++
			}
		})
		if errs != want {
			t.Errorf("backfill %d: %d errors, want %d", n, errs, want)
		}
	}
}

func TestCheckConfigSkip(t *testing.T) {
	cfg := &config.Config{Settings: config.Settings{
		Skip: []string{"(?i)#реклама", "erid(", "ok"},
	}}
	var got []string
	checkConfig(cfg, func(sev Severity, _, format string, args ...any) {
		got = append(got, string(sev)+" "+fmt.Sprintf(format, args...))
	})
	if len(got) != 1 || !strings.HasPrefix(got[0],
		`error skip pattern "erid(": `) {
		t.Errorf("got %q, want one error naming the bad pattern", got)
	}
}

// Emoji are a synced feed's fault; a manual feed's symbols are its own.
func TestCheckFeedDirEmoji(t *testing.T) {
	dir := t.TempDir()
	name := "2026-01-01-x-0123abcd.md"
	body := "---\ntitle: \"🔥 Hot\"\nfeed: a\n---\n\n# Hot\n\nText.\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body),
		0o644); err != nil {
		t.Fatal(err)
	}
	for _, synced := range []bool{true, false} {
		var got []string
		checkFeedDir(dir, "a", "feeds/a", synced, func(
			_ Severity, path, format string, args ...any,
		) {
			got = append(got, path+": "+fmt.Sprintf(format, args...))
		})
		var want []string
		if synced {
			want = []string{
				"feeds/a/" + name + ": has emoji: hr fmt strips them",
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("synced %v: got %q, want %q", synced, got, want)
		}
	}
}
