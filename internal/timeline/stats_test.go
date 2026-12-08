package timeline

import (
	"strings"
	"testing"
	"time"

	"github.com/isdg/hr/internal/when"
)

func TestSummarize(t *testing.T) {
	r := span(on(2026, time.January, 1), on(2026, time.December, 31))
	days := []when.Day{
		on(2025, time.December, 31),
		on(2026, time.February, 2), on(2026, time.February, 2),
		on(2026, time.March, 4), on(2026, time.March, 4),
		on(2026, time.March, 5),
	}
	s := Summarize(r, days, on(2026, time.March, 10))
	want := Stats{
		Total: 5, Days: 69, DaysWith: 3,
		BestMonth: on(2026, time.March, 1), MonthMost: 3,
		BestDay: on(2026, time.February, 2), DayMost: 2,
	}
	if s != want {
		t.Errorf("Summarize = %+v, want %+v", s, want)
	}
}

// A range wholly past or ahead counts every day of it.
func TestSummarizeCutoff(t *testing.T) {
	r := span(on(2026, time.March, 1), on(2026, time.March, 31))
	for _, today := range []when.Day{
		on(2026, time.February, 28), on(2026, time.April, 1),
	} {
		if s := Summarize(r, nil, today); s.Days != 31 {
			t.Errorf("today %v: %d days, want 31", today, s.Days)
		}
	}
}

func TestBlock(t *testing.T) {
	s := Stats{Total: 5, Days: 10, DaysWith: 3,
		BestMonth: on(2026, time.March, 1), MonthMost: 3,
		BestDay: on(2026, time.February, 2), DayMost: 2}
	got := s.Block("articles")
	for _, want := range []string{
		"  Articles     : 5\n",
		"  Days with    : 3 / 10   (30%)\n",
		"  Avg / day    : 0.50\n",
		"  Best month   : March 2026   (3)\n",
		"  Best day     : 2 Feb 2026   (2)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if got := (Stats{Days: 1}).Block("articles"); strings.Contains(got,
		"Best") {
		t.Errorf("an empty range has a best:\n%s", got)
	}
}

func TestSpan(t *testing.T) {
	today := on(2026, time.December, 8)
	if _, ok := Span(nil, today); ok {
		t.Error("no days have a span")
	}
	days := []when.Day{on(2020, time.May, 1), on(-5, time.June, 2)}
	if r, _ := Span(days, today); r != span(days[1], today) {
		t.Errorf("Span = %v, want through today", r)
	}
	ahead := on(2027, time.January, 1)
	r, _ := Span([]when.Day{ahead}, today)
	if r != span(ahead, ahead) {
		t.Errorf("Span = %v, want the day ahead", r)
	}
}
