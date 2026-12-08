package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/isdg/hr/internal/listing"
	"github.com/isdg/hr/internal/when"
)

// With no date the chart runs from the oldest dated article to today,
// and the undated ones are counted apart.
func TestPrintStatAll(t *testing.T) {
	items := append(rowItems(), listing.Item{Title: "undated"})
	today := when.Day{Year: 2024, Month: time.March, Day: 31}
	var out strings.Builder
	if err := printStat(&out, items, nil, today); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1 Jan 2024 – 31 Mar 2024 — daily articles",
		"  Articles     : 3\n",
		"  Undated      : 1\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}

// A date bounds the chart, whatever the articles' own span.
func TestPrintStatDates(t *testing.T) {
	r := &when.Range{First: when.Day{Year: 2023, Month: time.January,
		Day: 1}, Last: when.Day{Year: 2023, Month: time.December, Day: 31}}
	var out strings.Builder
	if err := printStat(&out, nil, r, when.Today()); err != nil {
		t.Fatal(err)
	}
	want := "1 Jan 2023 – 31 Dec 2023 — weekly articles (7-day bins)"
	if !strings.Contains(out.String(), want) ||
		!strings.Contains(out.String(), "(no articles)") {
		t.Errorf("no %q and no articles in\n%s", want, out.String())
	}
}

func TestPrintStatNone(t *testing.T) {
	var out strings.Builder
	items := []listing.Item{{Title: "undated"}}
	if err := printStat(&out, items, nil, when.Today()); err != nil {
		t.Fatal(err)
	}
	if out.String() != "(no articles)\n" {
		t.Errorf("printStat = %q, want (no articles)", out.String())
	}
}
