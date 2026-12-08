// Package timeline counts dated things across a range of days, in bins
// wide enough that the range fits a chart: days, weeks, months or runs of
// years. It draws them as plc stat plots a range.
package timeline

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isdg/hr/internal/when"
)

// MaxBins is the most bins a range is cut into, as plc draws at most 93
// days a column each.
const MaxBins = 93

// Unit is what one bin of a timeline spans.
type Unit int

const (
	Days Unit = iota
	Weeks
	Months
	Years
)

// Timeline is the count of each bin of a range, oldest first.
type Timeline struct {
	Range  when.Range
	Unit   Unit
	Per    int // years per bin when Unit is Years, else 1
	Counts []int
}

// New bins days, each a date that falls in r, into at most MaxBins bins of
// the narrowest unit that fits: days, 7-day runs from r's first day,
// calendar months, or 1, 2, 5, 10, 20... calendar years.
func New(r when.Range, days []when.Day) Timeline {
	t := Timeline{Range: r, Unit: Days, Per: 1}
	n := ordinal(r.Last) - ordinal(r.First) + 1
	switch {
	case n <= MaxBins:
	case (n+6)/7 <= MaxBins:
		t.Unit = Weeks
	case t.months() <= MaxBins:
		t.Unit = Months
	default:
		t.Unit = Years
		for t.Per = 1; ; t.Per = nextPer(t.Per) {
			if t.index(r.Last)+1 <= MaxBins {
				break
			}
		}
	}
	t.Counts = make([]int, t.index(r.Last)+1)
	for _, d := range days {
		if !before(d, r.First) && !before(r.Last, d) {
			t.Counts[t.index(d)]++
		}
	}
	return t
}

// nextPer runs 1, 2, 5, 10, 20, 50...
func nextPer(p int) int {
	if s := strconv.Itoa(p); s[0] == '2' {
		return p / 2 * 5
	}
	return p * 2
}

func (t Timeline) months() int64 {
	return monthNumber(t.Range.Last) - monthNumber(t.Range.First) + 1
}

// index is the bin d falls in.
func (t Timeline) index(d when.Day) int {
	first := t.Range.First
	switch t.Unit {
	case Weeks:
		return int((ordinal(d) - ordinal(first)) / 7)
	case Months:
		return int(monthNumber(d) - monthNumber(first))
	case Years:
		return floorDiv(d.Year, t.Per) - floorDiv(first.Year, t.Per)
	}
	return int(ordinal(d) - ordinal(first))
}

// Start is the first day of bin i that falls in the range.
func (t Timeline) Start(i int) when.Day {
	first := t.Range.First
	var d when.Day
	switch t.Unit {
	case Days:
		d = addDays(first, i)
	case Weeks:
		d = addDays(first, 7*i)
	case Months:
		d = when.DayOf(time.Date(first.Year, first.Month+time.Month(i), 1,
			0, 0, 0, 0, time.UTC))
	case Years:
		y := (floorDiv(first.Year, t.Per) + i) * t.Per
		d = when.Day{Year: y, Month: time.January, Day: 1}
	}
	if before(d, first) {
		return first
	}
	return d
}

// What names a bin's count, for a chart's title.
func (t Timeline) What(unit string) string {
	switch t.Unit {
	case Weeks:
		return "weekly " + unit + " (7-day bins)"
	case Months:
		return "monthly " + unit
	case Years:
		if t.Per > 1 {
			return fmt.Sprintf("%s per %d years", unit, t.Per)
		}
		return "yearly " + unit
	}
	return "daily " + unit
}

// Height is how many rows a plot's line takes.
const Height = 8

// Plot is t as a line chart under a title, its bins marked beneath it,
// unit naming what it counts; or the title and a note when all are 0.
func (t Timeline) Plot(unit string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n          %s – %s — %s\n\n",
		long(t.Range.First), long(t.Range.Last), t.What(unit))
	if slices.Max(t.Counts) == 0 {
		fmt.Fprintf(&b, "          (no %s)\n", unit)
		return b.String()
	}
	for _, line := range lineChart(t.Counts, Height) {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "%s%s\n", strings.Repeat(" ", 11), t.marks())
	return b.String()
}

// mark is a label at a bin's column.
type mark struct {
	at   int
	name string
}

// marks is the line under a plot: the day of the month every 5 days for
// a whole month, else month names for days and weeks, and years for
// months and years. A label too close to the next gives way.
func (t Timeline) marks() string {
	var ms []mark
	r := t.Range
	switch {
	case t.Unit == Days && wholeMonth(r):
		for d := 1; d <= r.Last.Day; d++ {
			if d == 1 || d%5 == 0 {
				ms = append(ms, mark{d - 1, strconv.Itoa(d)})
			}
		}
	case t.Unit == Days || t.Unit == Weeks:
		for d := r.First; !before(r.Last, d); d = nextMonth(d) {
			ms = append(ms, mark{t.index(d), d.Month.String()[:3]})
		}
	default:
		every := 1
		if t.Unit == Years {
			every = 10 * t.Per
		}
		for i := range t.Counts {
			d := t.Start(i)
			if i == 0 || d.Month == time.January && d.Day == 1 &&
				d.Year%every == 0 {
				ms = append(ms, mark{i, strconv.Itoa(d.Year)})
			}
		}
	}
	var line strings.Builder
	width := 0
	for k, m := range ms {
		if k+1 < len(ms) && ms[k+1].at <= m.at+len(m.name) {
			continue
		}
		line.WriteString(strings.Repeat(" ", max(m.at-width, 0)))
		line.WriteString(m.name)
		width = max(m.at, width) + len(m.name)
	}
	return line.String()
}

func wholeMonth(r when.Range) bool {
	return r.First.Day == 1 && r.First.Year == r.Last.Year &&
		r.First.Month == r.Last.Month &&
		r.Last.Day == daysIn(r.Last.Year, r.Last.Month)
}

// nextMonth is the first day of the month after d's.
func nextMonth(d when.Day) when.Day {
	return when.DayOf(time.Date(d.Year, d.Month+1, 1, 0, 0, 0, 0,
		time.UTC))
}

// long writes d as plc titles a range: 1 Sep 2026.
func long(d when.Day) string {
	return fmt.Sprintf("%d %s %d", d.Day, d.Month.String()[:3], d.Year)
}

func before(d, e when.Day) bool { return ordinal(d) < ordinal(e) }

func addDays(d when.Day, n int) when.Day {
	return when.DayOf(time.Date(d.Year, d.Month, d.Day+n, 0, 0, 0, 0,
		time.UTC))
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func monthNumber(d when.Day) int64 {
	return int64(d.Year)*12 + int64(d.Month) - 1
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// ordinal counts days from 1970-01-01 in the proleptic Gregorian calendar,
// which time.Duration cannot do past 292 years: Hinnant's days_from_civil.
func ordinal(d when.Day) int64 {
	y, m := int64(d.Year), int64(d.Month)
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era--
	}
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + int64(d.Day) - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}
