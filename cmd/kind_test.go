package cmd

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/isdg/hr/internal/config"
)

func TestKindFilter(t *testing.T) {
	cfg := &config.Config{Feeds: []config.Feed{
		{Name: "matklad", Kind: "blog"},
		{Name: "chan", URL: "https://t.me/s/chan"},
		{Name: "bare", URL: "https://x/feed"},
	}}
	kinds, byFeed, err := kindFilter(cfg, []string{" Blog", "tg"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"blog", "tg"}; !slices.Equal(kinds, want) {
		t.Errorf("kinds = %q, want %q", kinds, want)
	}
	want := map[string]string{"matklad": "blog", "chan": "tg", "bare": ""}
	if !maps.Equal(byFeed, want) {
		t.Errorf("by feed = %v, want %v", byFeed, want)
	}

	_, _, err = kindFilter(cfg, []string{"papers"})
	if err == nil || !strings.Contains(err.Error(), "paper") {
		t.Errorf("err = %v, want one naming the kinds", err)
	}
}
