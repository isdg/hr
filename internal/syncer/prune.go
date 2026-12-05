package syncer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/isdg/hr/internal/article"
	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/skip"
	"github.com/isdg/hr/internal/tombstone"
	"github.com/isdg/hr/internal/vault"
)

type PruneOptions struct {
	Vault    *vault.Vault
	Config   *config.Config
	FeedName string // empty = all feeds
	DryRun   bool   // report matches, delete nothing
}

// Pruned is an article that matched a skip pattern.
type Pruned struct {
	Feed    string
	Path    string
	Title   string
	Pattern string
	Marker  string // the tombstone; empty on a dry run
}

// Prune deletes, with a tombstone, each article already synced that a
// skip pattern matches: what sync skips now but wrote before. Manual
// feeds are left alone, as sync leaves them. An article that cannot be
// read is reported in the error but stops nothing.
func Prune(opts PruneOptions) ([]Pruned, error) {
	rules, err := skip.Compile(opts.Config.Skip)
	if err != nil {
		return nil, err
	}
	feeds, err := selectFeeds(opts.Config.Feeds, opts.FeedName)
	if err != nil {
		return nil, err
	}
	loc, err := opts.Vault.Locate()
	if err != nil {
		return nil, fmt.Errorf("locate feed directories: %w", err)
	}

	var out []Pruned
	var errs []error
	for _, f := range feeds {
		if f.IsManual() {
			continue
		}
		dir, err := loc.Dir(f.Name, f.Group)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
		for _, e := range entries {
			if _, ok := article.IDFromName(e.Name()); !ok {
				continue
			}
			p := filepath.Join(dir, e.Name())
			fm, body, err := article.ReadFile(p)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			pat := rules.Match(fm.Title, fm.URL, string(body))
			if pat == "" {
				continue
			}
			pr := Pruned{
				Feed: f.Name, Path: p, Title: fm.Title, Pattern: pat,
			}
			if !opts.DryRun {
				pr.Marker, err = tombstone.Delete(
					opts.Vault, p, skipReason(pat))
				if err != nil {
					errs = append(errs, err)
					continue
				}
			}
			out = append(out, pr)
		}
	}
	return out, errors.Join(errs...)
}
