package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/listing"
	"github.com/isdg/hr/internal/when"
)

// listFlags is the filter and output vocabulary shared by `hr list` and
// `hr recent`, so hr.vim and the shell pickers can forward either.
type listFlags struct {
	unread    bool
	favorite  bool
	marked    bool
	feeds     []string
	groups    []string
	kinds     []string
	tag       string
	since     string
	corrupted bool
	tsv       bool
	json      bool
	panel     bool
	feedWidth int
	limit     int
}

var (
	listOpts   listFlags
	feedGroups []string
	feedFeeds  []string
	feedKinds  []string
)

var listCmd = &cobra.Command{
	Use:   "list [DD MM YY]... [-- path...]",
	Short: "List articles, newest first",
	Long: `List articles, newest first.

A date, read as plc stat reads it, keeps the articles published then:
DD [MM [YY]], today's for any field left off; - for a whole field, a
month (- MM YY) or a year (- - YY); +N or -N, N days from today. FROM ..
TO is a range, each end a date or an amount back from today (3m, 2w,
30d), either left off: 3m.. is the last three months. Each article falls
on the date its row shows.

Given paths after --, as git log takes them, list only the articles there
that the flags match, read straight from disk: the cheap way to ask for
one article's state.`,
	Args:        cobra.ArbitraryArgs,
	Annotations: map[string]string{takesDates: ""},
	RunE: func(cmd *cobra.Command, args []string) error {
		v, cfg, err := openActiveVault()
		if err != nil {
			return err
		}
		f, err := listOpts.filter(cmd, cfg, args)
		if err != nil {
			return err
		}
		items, err := listing.List(v, f)
		if err != nil {
			return err
		}
		return listOpts.print(os.Stdout, items, publishedDate)
	},
}

var feedCmd = &cobra.Command{
	Use:   "feed",
	Short: "TSV of unread items, newest first (nvim-friendly)",
	RunE: func(cmd *cobra.Command, args []string) error {
		v, cfg, err := openActiveVault()
		if err != nil {
			return err
		}
		kinds, byFeed, err := kindFilter(cfg, feedKinds)
		if err != nil {
			return err
		}
		items, err := listing.List(v, listing.Filter{
			Unread:    true,
			Groups:    feedGroups,
			Feeds:     feedFeeds,
			Kinds:     kinds,
			FeedKinds: byFeed,
		})
		if err != nil {
			return err
		}
		return printTSV(os.Stdout, items)
	},
}

func (lf *listFlags) register(c *cobra.Command, sinceHelp string) {
	lf.registerFilters(c, sinceHelp)
	fl := c.Flags()
	fl.BoolVar(&lf.tsv, "tsv", false,
		"tab-separated output (machine-friendly)")
	fl.BoolVar(&lf.json, "json", false, "JSON output")
	fl.BoolVar(&lf.panel, "panel", false,
		"JSON of the rows and each one's path, feed, sort time and read "+
			"state, for a display client such as hr.vim")
	fl.IntVar(&lf.feedWidth, "feed-width", 0,
		"feed column width of the rows (default: the longest feed, 4-20)")
	fl.IntVarP(&lf.limit, "limit", "n", 0,
		"only the first N items, in the listing's order (0 = all)")
	c.MarkFlagsMutuallyExclusive("json", "tsv", "panel")
}

// registerFilters adds the flags that choose which articles, without
// those that choose how a listing prints them.
func (lf *listFlags) registerFilters(c *cobra.Command, sinceHelp string) {
	fl := c.Flags()
	fl.BoolVar(&lf.unread, "unread", false, "only unread items")
	fl.BoolVar(&lf.favorite, "fav", false, "only favorite items")
	fl.BoolVar(&lf.marked, "bookmarked", false,
		"only items with a reading place (hr bookmark)")
	fl.StringSliceVar(&lf.feeds, "feed", nil,
		"filter to a feed (repeatable; exact name match)")
	fl.StringSliceVar(&lf.groups, "group", nil,
		"filter to a folder under feeds/ "+
			"(repeatable; subtree match; \"/\" = top level only)")
	fl.StringSliceVar(&lf.kinds, "kind", nil, kindHelp)
	fl.StringVar(&lf.tag, "tag", "", "filter by tag")
	fl.StringVar(&lf.since, "since", "", sinceHelp)
	fl.BoolVar(&lf.corrupted, "corrupted", false,
		"only items with corruption marks")
}

// filter builds the listing filter from the flags and c's arguments,
// scoped to the articles at the paths after -- when there are any.
func (lf *listFlags) filter(
	c *cobra.Command, cfg *config.Config, args []string,
) (listing.Filter, error) {
	args = unmarkNegatives(args)
	var paths []string
	if at := c.ArgsLenAtDash(); at >= 0 {
		args, paths = args[:at], args[at:]
	}
	kinds, byFeed, err := kindFilter(cfg, lf.kinds)
	if err != nil {
		return listing.Filter{}, err
	}
	f := listing.Filter{
		Kinds:      kinds,
		FeedKinds:  byFeed,
		Feeds:      lf.feeds,
		Groups:     lf.groups,
		Tag:        lf.tag,
		Unread:     lf.unread,
		Favorite:   lf.favorite,
		Bookmarked: lf.marked,
		Corrupted:  lf.corrupted,
		Paths:      paths,
	}
	if len(args) > 0 {
		for _, a := range args {
			if strings.ContainsRune(a, filepath.Separator) ||
				strings.HasSuffix(a, ".md") {
				return f, fmt.Errorf(
					"unexpected argument %q: article paths go after --", a)
			}
		}
		dates, err := when.Parse(args, when.Today())
		if err != nil {
			return f, err
		}
		f.Dates = &dates
	}
	if lf.since != "" {
		d, err := listing.ParseSince(lf.since)
		if err != nil {
			return f, fmt.Errorf("invalid --since: %w", err)
		}
		f.Since = d
	}
	return f, nil
}

// dateFunc picks the time the human-readable listing shows per item.
type dateFunc func(listing.Item) string

// print writes the first --limit items to w in the chosen format.
func (lf *listFlags) print(
	w io.Writer, items []listing.Item, date dateFunc,
) error {
	if lf.feedWidth < 0 {
		return fmt.Errorf("invalid --feed-width: %d", lf.feedWidth)
	}
	if lf.limit < 0 {
		return fmt.Errorf("invalid --limit: %d", lf.limit)
	}
	if lf.limit > 0 && len(items) > lf.limit {
		items = items[:lf.limit]
	}
	switch {
	case lf.json:
		return printJSON(w, items)
	case lf.tsv:
		return printTSV(w, items)
	case lf.panel:
		return printPanel(w, items, date, lf.feedWidth)
	default:
		return printPretty(w, items, date, lf.feedWidth)
	}
}

func publishedDate(it listing.Item) string {
	return it.Published.Format("2006-01-02")
}

func printTSV(w io.Writer, items []listing.Item) error {
	for _, it := range items {
		// Group and Opened are appended, not inserted: existing
		// consumers index fields 1-6 and must keep working.
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s",
			it.Path,
			it.Feed,
			it.Published.Format("2006-01-02"),
			boolBit(it.Read),
			boolBit(it.Favorite),
			tabSafe(it.Label()),
			it.Group,
		)
		if it.Opened != nil {
			fmt.Fprintf(w, "\t%s", it.Opened.Format(time.RFC3339))
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return nil
}

func boolBit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func tabSafe(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func printJSON(w io.Writer, items []listing.Item) error {
	if items == nil {
		items = []listing.Item{} // [], not null, for no articles
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(items)
}

// printPretty writes one row per item, the feed column feedW wide, or
// fitted to the items when feedW is 0.
func printPretty(
	w io.Writer, items []listing.Item, date dateFunc, feedW int,
) error {
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "(no articles)")
		return err
	}
	if feedW == 0 {
		feedW = feedWidth(items)
	}
	for _, it := range items {
		if _, err := fmt.Fprintln(w, row(it, date, feedW)); err != nil {
			return err
		}
	}
	return nil
}

// feedWidth fits the feed column to the longest feed, in characters,
// between 4 and 20.
func feedWidth(items []listing.Item) int {
	w := 4
	for _, it := range items {
		w = max(w, utf8.RuneCountInString(it.Feed))
	}
	return min(w, 20)
}

// row is it as printPretty shows it, its feed cut or padded to feedW
// characters.
func row(it listing.Item, date dateFunc, feedW int) string {
	feed := []rune(it.Feed)
	if len(feed) > feedW {
		feed = feed[:feedW]
	}
	return fmt.Sprintf("[%s%s%s%s] %s  %-*s  %s",
		stateChar(it.Read, "R"),
		stateChar(it.Favorite, "F"),
		stateChar(it.Bookmark != nil, "B"),
		stateChar(it.Corrupt > 0, "C"),
		date(it),
		feedW, string(feed),
		it.Label(),
	)
}

// panel is a listing as a display client takes it: printPretty's rows,
// and beside each what acting on it needs. Every list holds one entry
// per row, in order.
type panel struct {
	FeedWidth int      `json:"feed_width"`
	Rows      []string `json:"rows"`
	Paths     []string `json:"paths"`
	Feeds     []string `json:"feeds"`
	Times     []string `json:"times"`
	Read      []bool   `json:"read"`
}

// printPanel writes items as a panel, in columns rather than one object
// per item: a client takes the rows and paths whole, with no per-item
// work. Times are what the listing orders each row by.
func printPanel(
	w io.Writer, items []listing.Item, date dateFunc, feedW int,
) error {
	if feedW == 0 {
		feedW = feedWidth(items)
	}
	p := panel{
		FeedWidth: feedW,
		Rows:      make([]string, len(items)),
		Paths:     make([]string, len(items)),
		Feeds:     make([]string, len(items)),
		Times:     make([]string, len(items)),
		Read:      make([]bool, len(items)),
	}
	for i, it := range items {
		p.Rows[i] = row(it, date, feedW)
		p.Paths[i] = it.Path
		p.Feeds[i] = it.Feed
		p.Times[i] = sortTime(it).Format(time.RFC3339Nano)
		p.Read[i] = it.Read
	}
	return json.NewEncoder(w).Encode(p)
}

// sortTime is the time a listing orders it by: when it was opened in hr
// recent, bookmarked in hr bookmarks, else published.
func sortTime(it listing.Item) time.Time {
	switch {
	case it.Opened != nil:
		return *it.Opened
	case it.BookmarkedAt != nil:
		return *it.BookmarkedAt
	}
	return it.Published.Time
}

func stateChar(set bool, ch string) string {
	if set {
		return ch
	}
	return " "
}

func init() {
	listOpts.register(listCmd, "only items newer than (e.g. 7d, 24h)")
	feedCmd.Flags().StringSliceVar(&feedGroups, "group", nil,
		"filter to a folder under feeds/ (repeatable; subtree match)")
	feedCmd.Flags().StringSliceVar(&feedFeeds, "feed", nil,
		"filter to a feed (repeatable; exact name match)")
	feedCmd.Flags().StringSliceVar(&feedKinds, "kind", nil, kindHelp)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(feedCmd)
}
