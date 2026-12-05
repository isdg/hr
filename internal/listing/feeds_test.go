package listing

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/vault"
)

func TestFeeds(t *testing.T) {
	v := testVault(t)
	about := filepath.Join(v.FeedsDir(), "humans", "matklad", vault.AboutFile)
	if err := os.WriteFile(about, []byte("Alex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	declared := []config.Feed{
		{Name: "matklad", Description: "Rust\n and IDEs", Kind: "blog"},
		{Name: "ewd", Kind: "paper"},
		{Name: "lobsters"},
		{Name: "fresh", Group: "humans/new", URL: "https://t.me/s/fresh"},
	}
	feeds, err := Feeds(v, declared, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Feed{
		{Name: "lobsters", Group: "", Articles: 1, Unread: 1},
		{Name: "matklad", Group: "humans", Kind: "blog", Articles: 1,
			Unread: 1, Description: "Rust and IDEs", About: about},
		{Name: "ewd", Group: "humans/archive", Kind: "paper", Articles: 1},
		{Name: "fresh", Group: "humans/new", Kind: "tg"},
	}
	if !slices.Equal(feeds, want) {
		t.Errorf("got\n%+v\nwant\n%+v", feeds, want)
	}

	feeds, err = Feeds(v, declared, []string{"humans"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range feeds {
		names = append(names, f.Name)
	}
	if want := []string{"matklad", "ewd", "fresh"}; !slices.Equal(names, want) {
		t.Errorf("--group humans: got %q, want %q", names, want)
	}
}

func TestFeedsByKind(t *testing.T) {
	v := testVault(t)
	declared := []config.Feed{
		{Name: "matklad", Kind: "blog"},
		{Name: "ewd", Kind: "paper"},
		{Name: "lobsters"},
		{Name: "chan", URL: "https://t.me/s/chan"},
	}
	for _, tc := range []struct {
		groups, kinds, want []string
	}{
		{nil, []string{"tg"}, []string{"chan"}},
		{nil, []string{"blog", "paper"}, []string{"matklad", "ewd"}},
		{[]string{"humans/archive"}, []string{"blog", "paper"},
			[]string{"ewd"}},
		{nil, []string{"book"}, nil},
	} {
		feeds, err := Feeds(v, declared, tc.groups, tc.kinds)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range feeds {
			names = append(names, f.Name)
		}
		if !slices.Equal(names, tc.want) {
			t.Errorf("groups %v kinds %v: got %q, want %q",
				tc.groups, tc.kinds, names, tc.want)
		}
	}
}
