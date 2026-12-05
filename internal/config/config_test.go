package config

import (
	"reflect"
	"slices"
	"testing"
)

func TestLoadUnknown(t *testing.T) {
	p := writeConfig(t, `name = "blog"
autocomit = true

[[feeds]]
url  = "https://example.com/feed"
name = "a"
ordering = "desc"
`)
	cfg, err := Load(p, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"autocomit", "feeds.ordering"}
	if !slices.Equal(cfg.Unknown, want) {
		t.Errorf("Unknown = %q, want %q", cfg.Unknown, want)
	}
	if cfg.Ordering != "" {
		t.Errorf("Ordering = %q: a key below [[feeds]] leaked", cfg.Ordering)
	}
}

func TestIsSetting(t *testing.T) {
	for key, want := range map[string]bool{
		"ordering":   true,
		"autocommit": true,
		"user_agent": true,
		"name":       false,
		"feeds":      false,
		"url":        false,
		"Unknown":    false,
	} {
		if got := IsSetting(key); got != want {
			t.Errorf("IsSetting(%q) = %v, want %v", key, got, want)
		}
	}
}

// A vault's hr.toml overrides the user's settings key by key: a key it
// sets wins even when false, and a key it leaves out keeps base's value.
func TestLoadOverBase(t *testing.T) {
	p := writeConfig(t, `name = "blog"
autoread = false
ordering = "asc"
`)
	base := Settings{
		AutoRead: true, Ordering: "desc", UserAgent: "hrb/0.1",
	}
	cfg, err := Load(p, base)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{Ordering: "asc", UserAgent: "hrb/0.1"}
	if !reflect.DeepEqual(cfg.Settings, want) {
		t.Errorf("Settings = %+v, want %+v", cfg.Settings, want)
	}
	if len(cfg.Unknown) > 0 {
		t.Errorf("Unknown = %q", cfg.Unknown)
	}
}

func TestLoadDescription(t *testing.T) {
	p := writeConfig(t, `name = "blog"

[[feeds]]
url  = "https://example.com/feed"
name = "a"
description = "Ann on compilers"
`)
	cfg, err := Load(p, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Unknown) > 0 {
		t.Errorf("Unknown = %q, want none", cfg.Unknown)
	}
	if got := cfg.Feeds[0].Description; got != "Ann on compilers" {
		t.Errorf("Description = %q", got)
	}
}

func TestEffectiveKind(t *testing.T) {
	for _, tc := range []struct {
		f    Feed
		want string
	}{
		{Feed{URL: "https://example.com/feed", Kind: "blog"}, "blog"},
		{Feed{URL: "https://example.com/feed"}, ""},
		{Feed{URL: "https://t.me/s/durov"}, KindTG},
		{Feed{URL: "https://t.me/s/durov", Kind: " TG "}, KindTG},
		{Feed{URL: "https://t.me/s/durov", Kind: "blog"}, "blog"},
		{Feed{Tags: []string{TagManual}, Kind: "Paper"}, "paper"},
	} {
		if got := tc.f.EffectiveKind(); got != tc.want {
			t.Errorf("%+v: EffectiveKind() = %q, want %q", tc.f, got, tc.want)
		}
	}
}

func TestIsKind(t *testing.T) {
	for _, k := range Kinds {
		if !IsKind(k) {
			t.Errorf("IsKind(%q) = false", k)
		}
	}
	for _, k := range []string{"", "papers", "Blog", "telegram"} {
		if IsKind(k) {
			t.Errorf("IsKind(%q) = true", k)
		}
	}
}

func TestLoadKind(t *testing.T) {
	p := writeConfig(t, `name = "v"

[[feeds]]
url  = "https://example.com/feed"
name = "a"
kind = "paper"
`)
	cfg, err := Load(p, Settings{})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Unknown) != 0 || cfg.Feeds[0].Kind != "paper" {
		t.Errorf("kind = %q, unknown %q", cfg.Feeds[0].Kind, cfg.Unknown)
	}
}

// skip patterns are a setting: a vault's list replaces the user's.
func TestLoadSkip(t *testing.T) {
	p := writeConfig(t, `name = "blog"
skip = ['(?i)#реклама', 'erid']
`)
	cfg, err := Load(p, Settings{Skip: []string{"from-hrrc"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"(?i)#реклама", "erid"}
	if !slices.Equal(cfg.Skip, want) || len(cfg.Unknown) > 0 {
		t.Errorf("Skip = %q, Unknown = %q; want %q", cfg.Skip,
			cfg.Unknown, want)
	}
}

func TestSynced(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{Name: "blog", URL: "https://x/feed"},
		{Name: "book", Tags: []string{TagManual}},
	}}
	if got := cfg.Synced(); !got["blog"] || got["book"] || len(got) != 1 {
		t.Errorf("Synced() = %v, want only blog", got)
	}
}
