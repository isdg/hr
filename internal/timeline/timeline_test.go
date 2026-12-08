package timeline

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isdg/hr/internal/when"
)

func on(y int, m time.Month, d int) when.Day {
	return when.Day{Year: y, Month: m, Day: d}
}

func span(first, last when.Day) when.Range {
	return when.Range{First: first, Last: last}
}

// A range takes the narrowest unit that fits it in MaxBins columns.
func TestNewUnit(t *testing.T) {
	jan1 := on(2025, time.January, 1)
	tests := []struct {
		last  when.Day
		unit  Unit
		per   int
		count int
	}{
		{jan1, Days, 1, 1},
		{addDays(jan1, MaxBins-1), Days, 1, MaxBins},
		{addDays(jan1, MaxBins), Weeks, 1, 14},
		{addDays(jan1, 7*MaxBins-1), Weeks, 1, MaxBins},
		{addDays(jan1, 7*MaxBins), Months, 1, 22},
		{on(2032, time.September, 30), Months, 1, MaxBins},
		{on(2032, time.October, 1), Years, 1, 8},
		{on(2117, time.December, 31), Years, 1, MaxBins},
		{on(2118, time.January, 1), Years, 2, 48},
		{on(2600, time.January, 1), Years, 10, 59},
	}
	for _, tt := range tests {
		got := New(span(jan1, tt.last), nil)
		if got.Unit != tt.unit || got.Per != tt.per ||
			len(got.Counts) != tt.count {
			t.Errorf("through %v: unit %d per %d bins %d, "+
				"want %d per %d bins %d", tt.last, got.Unit, got.Per,
				len(got.Counts), tt.unit, tt.per, tt.count)
		}
	}
}

func TestNextPer(t *testing.T) {
	var got []int
	for p := 1; p <= 1000; p = nextPer(p) {
		got = append(got, p)
	}
	want := []int{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000}
	if !slices.Equal(got, want) {
		t.Errorf("per = %v, want %v", got, want)
	}
}

// Each day lands in its bin; one outside the range in none.
func TestNewCounts(t *testing.T) {
	r := span(on(2025, time.January, 1), on(2025, time.December, 31))
	days := []when.Day{
		on(2024, time.December, 31),
		on(2025, time.January, 1), on(2025, time.January, 7),
		on(2025, time.January, 8),
		on(2025, time.December, 31),
		on(2026, time.January, 1),
	}
	tl := New(r, days)
	if tl.Unit != Weeks || len(tl.Counts) != 53 {
		t.Fatalf("unit %d, %d bins; want weeks, 53", tl.Unit, len(tl.Counts))
	}
	if tl.Counts[0] != 2 || tl.Counts[1] != 1 || tl.Counts[52] != 1 {
		t.Errorf("counts = %v", tl.Counts)
	}
	if sum := sumOf(tl.Counts); sum != 4 {
		t.Errorf("counted %d, want the 4 in range", sum)
	}
}

func sumOf(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

// Year bins line up on multiples of their width, BC years included.
func TestNewYearsBC(t *testing.T) {
	r := span(on(-380, time.November, 11), on(2026, time.December, 8))
	days := []when.Day{on(-380, time.November, 11), on(-351, time.May, 1),
		on(-350, time.January, 1), on(1999, time.June, 1)}
	tl := New(r, days)
	if tl.Unit != Years || tl.Per != 50 {
		t.Fatalf("unit %d per %d, want years per 50", tl.Unit, tl.Per)
	}
	if tl.Counts[0] != 2 || tl.Counts[1] != 1 {
		t.Errorf("first bins = %v, want [2 1 ...]", tl.Counts[:2])
	}
	if got := tl.Start(1); got != on(-350, time.January, 1) {
		t.Errorf("bin 1 starts %v, want -350-01-01", got)
	}
	if got := tl.Start(0); got != r.First {
		t.Errorf("bin 0 starts %v, want the range's first day", got)
	}
	if i := tl.index(on(1999, time.June, 1)); tl.Counts[i] != 1 {
		t.Errorf("1999 not counted: %v", tl.Counts)
	}
}

// ordinal agrees with time on days from 1970, before it and BC.
func TestOrdinal(t *testing.T) {
	for _, d := range []when.Day{
		on(1970, time.January, 1), on(2000, time.February, 29),
		on(2000, time.March, 1), on(1900, time.March, 1),
		on(1, time.January, 1), on(0, time.December, 31),
		on(-1, time.March, 1), on(-380, time.November, 11),
		on(-400, time.February, 29),
	} {
		u := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
		if got, want := ordinal(d), u.Unix()/86400; got != want {
			t.Errorf("ordinal(%v) = %d, want %d", d, got, want)
		}
	}
}

// A whole month is marked by day of the month, as plc marks one.
func TestPlotMonth(t *testing.T) {
	r := span(on(2026, time.September, 1), on(2026, time.September, 30))
	got := New(r, []when.Day{on(2026, time.September, 3)}).Plot("articles")
	lines := strings.Split(got, "\n")
	if !strings.Contains(lines[1],
		"1 Sep 2026 – 30 Sep 2026 — daily articles") {
		t.Errorf("title = %q", lines[1])
	}
	axis := strings.Repeat(" ", 11) + "1   5    10   15   20   25   30"
	if !slices.Contains(lines, axis) {
		t.Errorf("no day axis %q in\n%s", axis, got)
	}
	if !strings.Contains(got, "        1 ┼  ╭╮") {
		t.Errorf("no peak on day 3 in\n%s", got)
	}
}

// Days and weeks are marked by month, a mark too close to the next
// giving way.
func TestPlotMonthMarks(t *testing.T) {
	r := span(on(2026, time.August, 30), on(2026, time.October, 15))
	got := New(r, []when.Day{on(2026, time.September, 3)}).marks()
	want := "  Sep                           Oct"
	if got != want {
		t.Errorf("marks = %q, want %q", got, want)
	}
}

// Months and years are marked by year.
func TestPlotYearMarks(t *testing.T) {
	r := span(on(2023, time.March, 1), on(2026, time.December, 8))
	got := New(r, nil).marks()
	want := "2023      2024        2025        2026"
	if got != want {
		t.Errorf("marks = %q, want %q", got, want)
	}
}

func TestPlotEmpty(t *testing.T) {
	r := span(on(2026, time.September, 1), on(2026, time.September, 2))
	got := New(r, nil).Plot("articles")
	if !strings.HasSuffix(got, "          (no articles)\n") {
		t.Errorf("empty plot = %q", got)
	}
}

// A V over three columns, three rows high: plc's own chart test.
func TestLineChart(t *testing.T) {
	lines := lineChart([]int{0, 100, 0}, 3)
	if len(lines) != 4 {
		t.Fatalf("%d lines, want 3 rows and the axis", len(lines))
	}
	for i, want := range []string{
		"      100 ┼ ╭╮", "       50 ┤ ││", "        0 ┤●╯╰",
		"        0 └───",
	} {
		if lines[i] != want {
			t.Errorf("line %d = %q, want %q", i, lines[i], want)
		}
	}
	if lineChart(nil, 8) != nil || lineChart([]int{1}, 1) != nil {
		t.Error("a chart with no columns or one row is drawn")
	}
}
