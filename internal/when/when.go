// Package when reads the dates hr's listings take, as plc's stat reads
// them: `DD [MM [YY]]`, a field left off being today's, so no date is
// today, and `-` for a whole field, which widens it: `- MM YY` is a month,
// `- - YY` a year. A lone `+N` or `-N` is the day N days after or before
// today. A range `FROM .. TO` runs between two of those, or amounts back
// from today: see Parse.
package when

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Day is a calendar date.
type Day struct {
	Year  int
	Month time.Month
	Day   int
}

// DayOf is the date t falls on in its own location.
func DayOf(t time.Time) Day {
	y, m, d := t.Date()
	return Day{y, m, d}
}

// Today is the local date.
func Today() Day { return DayOf(time.Now()) }

func (d Day) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

func (d Day) before(e Day) bool {
	if d.Year != e.Year {
		return d.Year < e.Year
	}
	if d.Month != e.Month {
		return d.Month < e.Month
	}
	return d.Day < e.Day
}

// Range is the days from First through Last, both included.
type Range struct {
	First, Last Day
}

// Contains reports whether t falls in r, by the date it shows in its own
// location. An undated (zero) t falls in no range.
func (r Range) Contains(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	d := DayOf(t)
	return !d.before(r.First) && !r.Last.before(d)
}

const (
	whole = "-"
	to    = ".."
)

// The days chrono, which plc counts in, can name.
const minYear, maxYear = -262143, 262142

// Parse reads fields against today: a date, or a range FROM .. TO. An end
// is a date, standing for its first day on the left and its last on the
// right, or an amount from today (see amount); a left end left off is
// January 1 of the right end's year, a right one today.
func Parse(fields []string, today Day) (Range, error) {
	words := splitTo(fields)
	at := slices.Index(words, to)
	if at < 0 {
		return scope(fields, today)
	}
	from, upto := words[:at], words[at+1:]
	if slices.Contains(upto, to) {
		return Range{}, errors.New("a range has one ..: FROM .. TO")
	}
	last := today
	if len(upto) > 0 {
		r, err := end(upto, today)
		if err != nil {
			return Range{}, err
		}
		last = r.Last
	}
	first := Day{last.Year, time.January, 1}
	if len(from) > 0 {
		r, err := end(from, today)
		if err != nil {
			return Range{}, err
		}
		first = r.First
	}
	if last.before(first) {
		return Range{}, fmt.Errorf("a range runs forward: %s is after %s",
			first, last)
	}
	return Range{first, last}, nil
}

// splitTo is fields with each .. its own word, so 3m.. reads as 3m ..
func splitTo(fields []string) []string {
	var words []string
	for _, field := range fields {
		parts := strings.Split(strings.TrimSpace(field), to)
		for i, part := range parts {
			if part != "" {
				words = append(words, part)
			}
			if i < len(parts)-1 {
				words = append(words, to)
			}
		}
	}
	return words
}

// end is the days a range end names.
func end(fields []string, today Day) (Range, error) {
	if len(fields) == 1 && isAmount(fields[0]) {
		d, err := amount(fields[0], today)
		return Range{d, d}, err
	}
	return scope(fields, today)
}

// scope reads fields as a date, or a lone offset, for the days it names.
func scope(fields []string, today Day) (Range, error) {
	switch {
	case len(fields) == 1 && isOffset(fields[0]):
		n, err := offset(fields[0])
		if err != nil {
			return Range{}, err
		}
		d, err := shift(today, n)
		return Range{d, d}, err
	case slices.ContainsFunc(fields, isOffset):
		return Range{}, errors.New("an offset stands alone: +N or -N")
	}
	return parseDate(fields, today)
}

func parseDate(fields []string, today Day) (Range, error) {
	field := func(i int) (string, bool) {
		if i >= len(fields) {
			return "", false
		}
		return strings.TrimSpace(fields[i]), true
	}
	year := today.Year
	if y, ok := field(2); ok {
		if y == whole {
			return Range{}, errors.New("a year cannot be whole")
		}
		var err error
		if year, err = parseYear(y); err != nil {
			return Range{}, err
		}
	}
	month, wholeMonth := today.Month, false
	if m, ok := field(1); ok {
		if m == whole {
			wholeMonth = true
		} else {
			var err error
			if month, err = parseMonth(m); err != nil {
				return Range{}, err
			}
		}
	}
	d, _ := field(0)
	switch {
	case len(fields) == 0:
		return Range{today, today}, nil
	case len(fields) >= 4:
		return Range{}, errors.New("a date is at most DD MM YY")
	case d == whole && wholeMonth:
		return Range{Day{year, time.January, 1},
			Day{year, time.December, 31}}, nil
	case d == whole:
		return Range{Day{year, month, 1},
			Day{year, month, daysIn(year, month)}}, nil
	case wholeMonth:
		return Range{}, errors.New("a whole month needs a whole day: - - YY")
	}
	n, err := strconv.ParseUint(d, 10, 32)
	if err != nil {
		return Range{}, fmt.Errorf("invalid day: %s", d)
	}
	if n < 1 || n > uint64(daysIn(year, month)) {
		return Range{}, fmt.Errorf("no such day: %02d %02d %d", n, month,
			year)
	}
	day := Day{year, month, int(n)}
	return Range{day, day}, nil
}

func parseMonth(s string) (time.Month, error) {
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil || n < 1 || n > 12 {
		return 0, fmt.Errorf("invalid month: %s", s)
	}
	return time.Month(n), nil
}

// parseYear reads a year as written, or 20YY for two digits.
func parseYear(s string) (int, error) {
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid year: %s", s)
	}
	if len(s) == 2 && strings.Trim(s, "0123456789") == "" {
		n += 2000
	}
	return int(n), nil
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// isOffset reports whether field is written as an offset, +N or -N,
// rather than a date field.
func isOffset(field string) bool {
	field = strings.TrimSpace(field)
	return strings.HasPrefix(field, "+") ||
		strings.HasPrefix(field, "-") && field != whole
}

// isAmount reports whether field is written as an amount: an offset, or
// a count with a unit.
func isAmount(field string) bool {
	field = strings.TrimSpace(field)
	return isOffset(field) || field != "" &&
		field[0] >= '0' && field[0] <= '9' &&
		strings.ContainsAny(field[len(field)-1:], "dwm")
}

// amount is the day s names: +N or -N days from today as for a date, or
// a count of days, weeks or months, 30d, 2w, 3m, back from today, or
// ahead with a +. A month back from May 31 is April 30.
func amount(s string, today Day) (Day, error) {
	s = strings.TrimSpace(s)
	bad := fmt.Errorf("invalid amount: %s (+N, -N, or N with d, w or m)", s)
	count, unit := s, byte(0)
	if strings.ContainsAny(s[len(s)-1:], "dwm") {
		count, unit = s[:len(s)-1], s[len(s)-1]
	}
	signed := count
	if !strings.HasPrefix(count, "+") && !strings.HasPrefix(count, "-") {
		if unit == 0 {
			return Day{}, bad
		}
		signed = "-" + count
	}
	n, err := offset(signed)
	if err != nil {
		return Day{}, bad
	}
	far := fmt.Errorf("amount out of range: %s", s)
	switch unit {
	case 'w':
		if n > math.MaxInt64/7 || n < math.MinInt64/7 {
			return Day{}, far
		}
		return shift(today, n*7)
	case 'm':
		if n > math.MaxUint32 || n < -math.MaxUint32 {
			return Day{}, far
		}
		d, ok := addMonths(today, n)
		if !ok {
			return Day{}, far
		}
		return d, nil
	}
	return shift(today, n)
}

// offset reads a signed count, written +N or -N.
func offset(s string) (int64, error) {
	s = strings.TrimSpace(s)
	digits, signed := strings.CutPrefix(s, "+")
	if !signed {
		digits, signed = strings.CutPrefix(s, "-")
	}
	if !signed || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, fmt.Errorf("invalid offset: %s (+N or -N)", s)
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("offset out of range: %s", s)
	}
	return n, nil
}

// shift is the day days after d, or before it when negative.
func shift(d Day, days int64) (Day, error) {
	far := fmt.Errorf("offset out of range: %+d", days)
	if days > int64(maxYear-minYear)*366 || days < -int64(maxYear-minYear)*366 {
		return Day{}, far
	}
	t := time.Date(d.Year, d.Month, d.Day+int(days), 0, 0, 0, 0, time.UTC)
	out := DayOf(t)
	if out.Year < minYear || out.Year > maxYear {
		return Day{}, far
	}
	return out, nil
}

// addMonths is the day months after d, or before it when negative, on
// the same day of the month or the month's last when it has fewer.
func addMonths(d Day, months int64) (Day, bool) {
	total := int64(d.Year)*12 + int64(d.Month) - 1 + months
	y := total / 12
	if total%12 < 0 {
		y--
	}
	if y < minYear || y > maxYear {
		return Day{}, false
	}
	m := time.Month(total - y*12 + 1)
	return Day{int(y), m, min(d.Day, daysIn(int(y), m))}, true
}
