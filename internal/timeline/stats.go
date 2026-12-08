package timeline

import (
	"fmt"
	"strings"

	"github.com/isdg/hr/internal/when"
)

// Stats sums the days of a range that things fell on.
type Stats struct {
	Total     int
	Days      int64 // days of the range through today, or all ahead
	DaysWith  int   // days with at least one
	BestMonth when.Day
	MonthMost int
	BestDay   when.Day
	DayMost   int
}

// Summarize is the Stats of days, each a date, over r; days outside it
// are left out. A range under way counts its days through today, as plc
// does. Of equal months or days the earliest is best.
func Summarize(r when.Range, days []when.Day, today when.Day) Stats {
	last := r.Last
	if !before(today, r.First) && before(today, last) {
		last = today
	}
	s := Stats{Days: ordinal(last) - ordinal(r.First) + 1}
	byDay := map[when.Day]int{}
	byMonth := map[when.Day]int{}
	for _, d := range days {
		if before(d, r.First) || before(r.Last, d) {
			continue
		}
		s.Total++
		byDay[d]++
		byMonth[when.Day{Year: d.Year, Month: d.Month, Day: 1}]++
	}
	s.DaysWith = len(byDay)
	s.BestDay, s.DayMost = most(byDay)
	s.BestMonth, s.MonthMost = most(byMonth)
	return s
}

func most(counts map[when.Day]int) (when.Day, int) {
	var best when.Day
	n := 0
	for d, c := range counts {
		if c > n || c == n && before(d, best) {
			best, n = d, c
		}
	}
	return best, n
}

// Block is s as plc stat closes a chart, unit naming what it counts.
func (s Stats) Block(unit string) string {
	var b strings.Builder
	b.WriteString("\n  ── Stats ─────────────────────────\n")
	fmt.Fprintf(&b, "  %-12s : %d\n", capital(unit), s.Total)
	fmt.Fprintf(&b, "  Days with    : %d / %d   (%d%%)\n",
		s.DaysWith, s.Days, int64(s.DaysWith)*100/s.Days)
	fmt.Fprintf(&b, "  Avg / day    : %.2f\n",
		float64(s.Total)/float64(s.Days))
	if s.Total > 0 {
		fmt.Fprintf(&b, "  Best month   : %s %d   (%d)\n",
			s.BestMonth.Month, s.BestMonth.Year, s.MonthMost)
		fmt.Fprintf(&b, "  Best day     : %s   (%d)\n",
			long(s.BestDay), s.DayMost)
	}
	return b.String()
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Span is the range from the earliest of days through the latest or
// today, whichever is later; ok is false when there are none.
func Span(days []when.Day, today when.Day) (r when.Range, ok bool) {
	if len(days) == 0 {
		return when.Range{}, false
	}
	r = when.Range{First: days[0], Last: today}
	for _, d := range days {
		if before(d, r.First) {
			r.First = d
		}
		if before(r.Last, d) {
			r.Last = d
		}
	}
	return r, true
}
