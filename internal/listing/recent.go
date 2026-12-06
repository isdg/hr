package listing

import (
	"slices"
	"strings"
	"time"

	"github.com/isdg/hr/internal/bookmark"
	"github.com/isdg/hr/internal/history"
	"github.com/isdg/hr/internal/vault"
)

// Recent lists the opened articles matching f, most recently opened
// first. Here f.Since and f.Dates bound the open time, not the
// publication date.
// Open times are local, so consumers can show them without converting.
func Recent(v *vault.Vault, f Filter, hist []history.Entry) ([]Item, error) {
	latest := history.Latest(hist)
	if len(latest) == 0 {
		return nil, nil
	}
	all, err := loadMarked(v, f.Paths)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	since, dates := f.Since, f.Dates
	f.Since, f.Dates = 0, nil
	var items []Item
	for _, it := range all {
		at, ok := latest[history.KeyFor(it.Feed, it.Path)]
		if !ok || !f.match(it, now) {
			continue
		}
		local := at.Local()
		if since > 0 && at.Before(now.Add(-since)) ||
			dates != nil && !dates.Contains(local) {
			continue
		}
		it.Opened = &local
		items = append(items, it)
	}

	slices.SortFunc(items, func(a, b Item) int {
		if c := b.Opened.Compare(*a.Opened); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return items, nil
}

// Bookmarks lists the articles with a reading place matching f, most
// recently bookmarked first; like Recent, f.Since and f.Dates bound that
// time rather than publication, and the times are local.
func Bookmarks(
	v *vault.Vault, f Filter, entries []bookmark.Entry,
) ([]Item, error) {
	newest := bookmark.Newest(entries)
	if len(newest) == 0 {
		return nil, nil
	}
	set := make(map[history.Key]bookmark.Entry, len(newest))
	for _, e := range newest {
		set[e.Key()] = e
	}
	all, err := load(v, f.Paths)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	since, dates := f.Since, f.Dates
	f.Since, f.Dates = 0, nil
	var items []Item
	for _, it := range all {
		e, ok := set[history.KeyFor(it.Feed, it.Path)]
		if !ok {
			continue
		}
		pos := e.Position
		it.Bookmark = &pos
		local := e.At.Local()
		if !f.match(it, now) ||
			since > 0 && e.At.Before(now.Add(-since)) ||
			dates != nil && !dates.Contains(local) {
			continue
		}
		it.BookmarkedAt = &local
		items = append(items, it)
	}

	slices.SortFunc(items, func(a, b Item) int {
		if c := b.BookmarkedAt.Compare(*a.BookmarkedAt); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return items, nil
}
