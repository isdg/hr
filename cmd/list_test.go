package cmd

import (
	"encoding/json"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/isdg/hr/internal/bookmark"
	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/listing"
	"github.com/isdg/hr/internal/when"
)

// No articles print as an empty JSON list, never null, so a consumer
// can always index the result.
func TestPrintJSONEmpty(t *testing.T) {
	for _, items := range [][]listing.Item{nil, {}} {
		var out strings.Builder
		if err := printJSON(&out, items); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); got != "[]\n" {
			t.Errorf("printJSON(%#v) = %q, want []", items, got)
		}
	}
}

func day(s string) listing.PubTime {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return listing.PubTime{Time: t}
}

// Items covering every flag, an alias, and a feed past the 20-character
// cap.
func rowItems() []listing.Item {
	return []listing.Item{
		{Path: "/v/feeds/m/a.md", Title: "Alpha", Feed: "matklad",
			Published: day("2024-03-01"),
			Bookmark:  &bookmark.Position{Line: 9}},
		{Path: "/v/feeds/l/b.md", Title: "Beta", Alias: "Beta, renamed",
			Feed: "lobsters", Published: day("2024-02-01"), Read: true,
			Favorite: true, Corrupt: 2},
		{Path: "/v/feeds/x/c.md", Title: "Gamma",
			Feed:      "a-very-long-feed-name-indeed",
			Published: day("2024-01-01")},
	}
}

func TestPrintPretty(t *testing.T) {
	var out strings.Builder
	if err := printPretty(&out, rowItems(), publishedDate, 0); err != nil {
		t.Fatal(err)
	}
	want := "" +
		"[  B ] 2024-03-01  matklad               Alpha\n" +
		"[RF C] 2024-02-01  lobsters              Beta, renamed\n" +
		"[    ] 2024-01-01  a-very-long-feed-nam  Gamma\n"
	if got := out.String(); got != want {
		t.Errorf("printPretty =\n%s\nwant\n%s", got, want)
	}

	out.Reset()
	if err := printPretty(&out, nil, publishedDate, 0); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "(no articles)\n" {
		t.Errorf("printPretty(none) = %q", got)
	}
}

// The feed column fits the longest feed in characters, not bytes, and
// is cut on a character boundary.
func TestFeedWidth(t *testing.T) {
	for _, tc := range []struct {
		feeds []string
		want  int
	}{
		{nil, 4},
		{[]string{"hn"}, 4},
		{[]string{"hn", "lobsters"}, 8},
		{[]string{"élégant"}, 7},
		{[]string{strings.Repeat("x", 30)}, 20},
	} {
		items := make([]listing.Item, len(tc.feeds))
		for i, f := range tc.feeds {
			items[i].Feed = f
		}
		if got := feedWidth(items); got != tc.want {
			t.Errorf("feedWidth(%q) = %d, want %d", tc.feeds, got, tc.want)
		}
	}
	it := listing.Item{Feed: strings.Repeat("é", 25), Title: "t",
		Published: day("2024-01-01")}
	want := "[    ] 2024-01-01  " + strings.Repeat("é", 20) + "  t"
	if got := row(it, publishedDate, 20); got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
}

func decodePanel(t *testing.T, items []listing.Item, feedW int) panel {
	t.Helper()
	var out strings.Builder
	if err := printPanel(&out, items, publishedDate, feedW); err != nil {
		t.Fatal(err)
	}
	var p panel
	if err := json.Unmarshal([]byte(out.String()), &p); err != nil {
		t.Fatalf("%v in %s", err, out.String())
	}
	return p
}

// The panel holds printPretty's rows, and beside each its path, feed,
// sort time and read state.
func TestPrintPanel(t *testing.T) {
	items := rowItems()
	opened := time.Date(2024, 5, 6, 7, 8, 9, 10, time.UTC)
	items[2].Opened = &opened

	got := decodePanel(t, items, 0)
	var pretty strings.Builder
	if err := printPretty(&pretty, items, publishedDate, 0); err != nil {
		t.Fatal(err)
	}
	want := panel{
		FeedWidth: 20,
		Rows:      strings.Split(strings.TrimSuffix(pretty.String(), "\n"), "\n"),
		Paths:     []string{"/v/feeds/m/a.md", "/v/feeds/l/b.md", "/v/feeds/x/c.md"},
		Feeds:     []string{"matklad", "lobsters", "a-very-long-feed-name-indeed"},
		Times: []string{"2024-03-01T00:00:00Z", "2024-02-01T00:00:00Z",
			"2024-05-06T07:08:09.00000001Z"},
		Read: []bool{false, true, false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("panel =\n%+v\nwant\n%+v", got, want)
	}
}

// A width given keeps one row the same as among many, so a client can
// redraw a single row in place.
func TestPrintPanelFeedWidth(t *testing.T) {
	items := rowItems()
	all := decodePanel(t, items, 0)
	one := decodePanel(t, items[1:2], all.FeedWidth)
	if one.FeedWidth != 20 || len(one.Rows) != 1 || one.Rows[0] != all.Rows[1] {
		t.Errorf("alone at width %d: %+v, want row %q", all.FeedWidth, one,
			all.Rows[1])
	}
	if fit := decodePanel(t, items[1:2], 0); fit.Rows[0] != "[RF C] "+
		"2024-02-01  lobsters  Beta, renamed" {
		t.Errorf("fitted alone: %q", fit.Rows[0])
	}
}

func TestPrintPanelEmpty(t *testing.T) {
	var out strings.Builder
	if err := printPanel(&out, nil, publishedDate, 0); err != nil {
		t.Fatal(err)
	}
	want := `{"feed_width":4,"rows":[],"paths":[],"feeds":[],"times":[],` +
		`"read":[]}` + "\n"
	if got := out.String(); got != want {
		t.Errorf("empty panel = %q, want %q", got, want)
	}
}

// filterOf parses args as a listing command does and builds its filter.
func filterOf(t *testing.T, args ...string) (listing.Filter, error) {
	t.Helper()
	var lf listFlags
	var f listing.Filter
	var ferr error
	c := &cobra.Command{Use: "list", Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			f, ferr = lf.filter(c, &config.Config{}, args)
			return nil
		}}
	lf.register(c, "")
	c.SetArgs(args)
	c.SetOut(io.Discard)
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	return f, ferr
}

// Article paths come after --, as git log takes them.
func TestFilterPathsAfterDash(t *testing.T) {
	f, err := filterOf(t, "--unread", "--", "a.md", "b.md")
	if err != nil || !f.Unread || !slices.Equal(f.Paths, []string{"a.md",
		"b.md"}) {
		t.Errorf("filter = %+v, %v; want unread a.md b.md", f, err)
	}
	f, err = filterOf(t, "--unread")
	if err != nil || f.Paths != nil {
		t.Errorf("no paths: %+v, %v", f, err)
	}
	if _, err := filterOf(t, "a.md"); err == nil ||
		!strings.Contains(err.Error(), "after --") {
		t.Errorf("a path before --: %v, want one saying it goes after --",
			err)
	}
}

// Arguments before -- are a date, read as plc reads it.
func TestFilterDates(t *testing.T) {
	f, err := filterOf(t, "-", "09", "25", "..", "-", "11", "25",
		"--unread", "--", "a.md")
	want := when.Range{First: when.Day{Year: 2025, Month: 9, Day: 1},
		Last: when.Day{Year: 2025, Month: 11, Day: 30}}
	if err != nil || f.Dates == nil || *f.Dates != want || !f.Unread ||
		len(f.Paths) != 1 {
		t.Errorf("filter = %+v, %v; want Sep-Nov 2025, unread, a.md", f,
			err)
	}
	if f, err := filterOf(t, "--unread"); err != nil || f.Dates != nil {
		t.Errorf("no date: %+v, %v; want every date", f, err)
	}
	if _, err := filterOf(t, "30", "02", "26"); err == nil ||
		err.Error() != "no such day: 30 02 2026" {
		t.Errorf("a bad date: %v, want plc's reason", err)
	}
}

// -n keeps the first N items in the listing's order; 0 keeps them all.
func TestLimit(t *testing.T) {
	items := rowItems()
	for _, tc := range []struct {
		limit int
		want  []string
	}{
		{0, []string{"Alpha", "Beta, renamed", "Gamma"}},
		{2, []string{"Alpha", "Beta, renamed"}},
		{5, []string{"Alpha", "Beta, renamed", "Gamma"}},
	} {
		lf := listFlags{limit: tc.limit, tsv: true}
		var out strings.Builder
		if err := lf.print(&out, items, publishedDate); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, line := range strings.Split(strings.TrimSpace(out.String()),
			"\n") {
			got = append(got, strings.Split(line, "\t")[5])
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("-n %d = %v, want %v", tc.limit, got, tc.want)
		}
	}
	lf := listFlags{limit: -1}
	if err := lf.print(io.Discard, items, publishedDate); err == nil {
		t.Error("-n -1 listed, want an error")
	}
	lf = listFlags{limit: 1, panel: true}
	var out strings.Builder
	if err := lf.print(&out, items, publishedDate); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"feed_width":7`) {
		t.Errorf("the panel's feed column fits all items, not the first: %s",
			out.String())
	}
}
