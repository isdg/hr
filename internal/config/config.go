// Package config loads and saves the vault's hr.toml.
package config

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/isdg/hr/internal/telegram"
)

type Config struct {
	Name  string `toml:"name"`
	Feeds []Feed `toml:"feeds"`
	Settings

	// Unknown lists the dotted keys Load did not recognise, which are
	// otherwise ignored, e.g. "feeds.ordering".
	Unknown []string `toml:"-"`
}

// Settings are the keys a vault's hr.toml shares with the user's
// ~/.hr/.hrrc. A key the vault sets wins; otherwise the user's
// value holds.
type Settings struct {
	AutoRead  bool   `toml:"autoread"`
	ShowRead  bool   `toml:"showread"`
	Ordering  string `toml:"ordering"`
	UserAgent string `toml:"user_agent"`

	// AutoCommit makes `hr sync` commit the files it writes, and the
	// sidecars changed since the last commit, to the git repository
	// holding the vault.
	AutoCommit bool `toml:"autocommit"`

	// Backfill, when positive, bounds how many posts one sync reads from
	// a feed that pages back through history, a Telegram channel.
	Backfill int `toml:"backfill"`

	// Skip holds regular expressions (Go RE2 syntax). Sync tombstones an
	// item whose title, url or body matches one instead of writing it.
	Skip []string `toml:"skip"`
}

// TagManual marks a hand-curated feed: one with nothing to poll, whose
// articles are written by hand (or by a build script) instead of fetched.
// `hr sync` reports such feeds as needing a manual update rather than
// trying to fetch them.
const TagManual = "manual"

// TagArchive marks a hand-curated feed as complete: nothing more will be
// added, so `hr sync` counts it instead of listing it as due for an
// update. It only takes effect alongside TagManual.
const TagArchive = "archive"

// Kinds are what a feed's articles can be, whatever group shelves it:
// blog posts, Telegram posts, papers, books, or an aggregator's links.
var Kinds = []string{"blog", KindTG, "paper", "book", "aggregator"}

// KindTG is the kind of a Telegram channel, which needs no declaring:
// a t.me url implies it.
const KindTG = "tg"

// IsKind reports whether k is one of Kinds.
func IsKind(k string) bool { return slices.Contains(Kinds, k) }

type Feed struct {
	// URL is the feed to poll. Required unless the feed is tagged
	// TagManual, in which case there is nothing to poll.
	URL  string   `toml:"url"`
	Name string   `toml:"name"`
	Tags []string `toml:"tags"`

	// Group is the folder under feeds/ this feed belongs to, e.g.
	// "humans" or "sites/aggregators". It only decides where a feed
	// with no directory yet is created: once the directory exists, its
	// location on disk is authoritative and moving it (with `hr mv`,
	// `mv`, or `git mv`) is what regroups the feed.
	Group string `toml:"group"`

	// Description says in one line what the feed is, for listings such
	// as `hr feeds`. A longer note belongs in the feed directory's
	// README.txt.
	Description string `toml:"description"`

	// Kind says what the feed's articles are, one of Kinds; read it
	// through EffectiveKind.
	Kind string `toml:"kind"`
}

// EffectiveKind returns the feed's kind, lowercased: the declared one,
// else KindTG for a Telegram url, else "".
func (f Feed) EffectiveKind() string {
	if k := strings.ToLower(strings.TrimSpace(f.Kind)); k != "" {
		return k
	}
	if telegram.Matches(f.URL) {
		return KindTG
	}
	return ""
}

// HasTag reports whether the feed carries tag, ignoring case and
// surrounding whitespace.
func (f Feed) HasTag(tag string) bool {
	for _, t := range f.Tags {
		if strings.EqualFold(strings.TrimSpace(t), tag) {
			return true
		}
	}
	return false
}

// IsManual reports whether the feed is hand-curated, i.e. carries the
// TagManual tag.
func (f Feed) IsManual() bool { return f.HasTag(TagManual) }

// Synced returns the names of the feeds sync writes: those declared and
// not hand-curated.
func (c *Config) Synced() map[string]bool {
	names := make(map[string]bool, len(c.Feeds))
	for _, f := range c.Feeds {
		if !f.IsManual() {
			names[f.Name] = true
		}
	}
	return names
}

// IsArchived reports whether the feed is a complete hand-curated one:
// tagged both TagManual and TagArchive.
func (f Feed) IsArchived() bool {
	return f.IsManual() && f.HasTag(TagArchive)
}

// Load reads the hr.toml at path over base, the user's settings: only
// the keys the file sets replace base's values.
func Load(path string, base Settings) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	c := Config{Settings: base}
	md, err := toml.Decode(string(data), &c)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	for _, k := range md.Undecoded() {
		c.Unknown = append(c.Unknown, k.String())
	}
	return &c, nil
}

// IsSetting reports whether key names one of the Settings, such as
// "ordering". Below a [[feeds]] header TOML gives such a key to that
// feed, which is the usual way one goes unrecognised.
func IsSetting(key string) bool {
	for _, f := range reflect.VisibleFields(reflect.TypeFor[Settings]()) {
		if name, _, _ := strings.Cut(f.Tag.Get("toml"), ","); name == key {
			return true
		}
	}
	return false
}
