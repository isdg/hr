package listing

import (
	"slices"
	"testing"
	"time"

	"github.com/isdg/hr/internal/bookmark"
	"github.com/isdg/hr/internal/history"
	"github.com/isdg/hr/internal/when"
)

// daysAgo is the range of local days from first through last days ago.
func daysAgo(first, last int) *when.Range {
	now := time.Now()
	return &when.Range{First: when.DayOf(now.AddDate(0, 0, -first)),
		Last: when.DayOf(now.AddDate(0, 0, -last))}
}

// Dates keep the items published on their days; undated ones never.
func TestFilterDates(t *testing.T) {
	v := recentVault(t)
	items, err := List(v, Filter{Dates: daysAgo(4, 2)})
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"days3"}) {
		t.Errorf("published 2 to 4 days ago = %v, want [days3]", got)
	}
	bc := &when.Range{First: when.Day{Year: 1}, Last: when.Today()}
	items, err = List(v, Filter{Dates: bc})
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); slices.Contains(got, "undated") {
		t.Errorf("an undated article fell in a range: %v", got)
	}
}

// In hr recent, dates bound when an article was opened.
func TestRecentDates(t *testing.T) {
	v := recentVault(t)
	hist := []history.Entry{
		opened(t, v, "days30", 5*day),
		opened(t, v, "bc", 30*time.Minute),
	}
	items, err := Recent(v, Filter{Dates: daysAgo(2, 0)}, hist)
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"bc"}) {
		t.Errorf("opened within two days = %v, want [bc]", got)
	}
}

// In hr bookmarks, dates bound when the bookmark was set.
func TestBookmarksDates(t *testing.T) {
	v := recentVault(t)
	all := byTitle(t, v)
	mark := func(title string, ago time.Duration) bookmark.Entry {
		k := history.KeyFor(all[title].Feed, all[title].Path)
		return bookmark.Entry{At: time.Now().Add(-ago), Feed: k.Feed,
			ID: k.ID, Position: bookmark.Position{Line: 1}}
	}
	entries := []bookmark.Entry{mark("hour", 5*day), mark("bc", time.Hour)}
	items, err := Bookmarks(v, Filter{Dates: daysAgo(7, 3)}, entries)
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"hour"}) {
		t.Errorf("bookmarked 3 to 7 days ago = %v, want [hour]", got)
	}
}
