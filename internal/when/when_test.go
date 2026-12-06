package when

import (
	"testing"
	"time"
)

// These port plc's when.rs tests, case for case, so both read a date
// alike.

var today = Day{2026, time.November, 14}

func at(y int, m time.Month, d int) Day { return Day{y, m, d} }

func days(first, last Day) Range { return Range{first, last} }

func day(y int, m time.Month, d int) Range {
	return days(at(y, m, d),
		at(y, m, d))
}

func month(y int, m time.Month) Range {
	return days(at(y, m, 1), at(y, m, daysIn(y, m)))
}

func year(y int) Range { return days(at(y, 1, 1), at(y, 12, 31)) }

func check(t *testing.T, fields []string, want Range) {
	t.Helper()
	got, err := Parse(fields, today)
	if err != nil || got != want {
		t.Errorf("Parse(%q) = %v, %v; want %v", fields, got, err, want)
	}
}

func checkErr(t *testing.T, fields []string, want string) {
	t.Helper()
	got, err := Parse(fields, today)
	if err == nil || err.Error() != want {
		t.Errorf("Parse(%q) = %v, %v; want error %q", fields, got, err, want)
	}
}

func TestNoDateIsToday(t *testing.T) {
	check(t, nil, day(2026, 11, 14))
}

func TestADayFillsWhatIsLeftOffFromToday(t *testing.T) {
	check(t, []string{"27"}, day(2026, 11, 27))
	check(t, []string{"27", "09"}, day(2026, 9, 27))
	check(t, []string{"27", "09", "25"}, day(2025, 9, 27))
	check(t, []string{"7", "9", "2025"}, day(2025, 9, 7))
}

func TestWholeFieldsWidenToAMonthOrAYear(t *testing.T) {
	check(t, []string{"-"}, month(2026, 11))
	check(t, []string{"-", "09"}, month(2026, 9))
	check(t, []string{"-", "09", "25"}, month(2025, 9))
	check(t, []string{"-", "-"}, year(2026))
	check(t, []string{"-", "-", "25"}, year(2025))
}

func TestAScopeSpansItsDays(t *testing.T) {
	check(t, []string{"29", "02", "2024"}, day(2024, 2, 29))
	check(t, []string{"-", "02", "2024"}, days(at(2024, 2, 1),
		at(2024, 2, 29)))
	check(t, []string{"-", "-", "2024"}, days(at(2024, 1, 1),
		at(2024, 12, 31)))
}

func TestBadDatesSayWhy(t *testing.T) {
	checkErr(t, []string{"30", "02", "26"}, "no such day: 30 02 2026")
	whole := "a whole month needs a whole day: - - YY"
	checkErr(t, []string{"27", "-", "25"}, whole)
	checkErr(t, []string{"-", "-", "-"}, "a year cannot be whole")
	checkErr(t, []string{"1", "2", "3", "4"}, "a date is at most DD MM YY")
	checkErr(t, []string{"-", "13"}, "invalid month: 13")
	checkErr(t, []string{"x"}, "invalid day: x")
}

func TestAnOffsetCountsDaysFromToday(t *testing.T) {
	check(t, []string{"+1"}, day(2026, 11, 15))
	check(t, []string{"-1"}, day(2026, 11, 13))
	check(t, []string{"+0"}, day(2026, 11, 14))
	check(t, []string{"-0"}, day(2026, 11, 14))
	check(t, []string{" +17 "}, day(2026, 12, 1))
	check(t, []string{"-366"}, day(2025, 11, 13))
}

func TestARangeRunsFromItsLeftEndsFirstDayToItsRightsLast(t *testing.T) {
	check(t, []string{"-", "09", "..", "-", "11"},
		days(at(2026, 9, 1), at(2026, 11, 30)))
	check(t, []string{"15", "08", "..", "10", "11"},
		days(at(2026, 8, 15), at(2026, 11, 10)))
	check(t, []string{"-", "11", "25", "..", "-", "02"},
		days(at(2025, 11, 1), at(2026, 2, 28)))
	check(t, []string{"-", "09", ".."}, days(at(2026, 9, 1), today))
	check(t, []string{"..", "-", "03"}, days(at(2026, 1, 1),
		at(2026, 3, 31)))
	check(t, []string{"..", "-", "03", "25"}, days(at(2025, 1, 1),
		at(2025, 3, 31)))
}

func TestARangeEndsAtAmountsFromToday(t *testing.T) {
	back := func(first Day) Range { return days(first, today) }
	check(t, []string{"3m", ".."}, back(at(2026, 8, 14)))
	check(t, []string{"2w", ".."}, back(at(2026, 10, 31)))
	check(t, []string{"30d", ".."}, back(at(2026, 10, 15)))
	check(t, []string{"-30", ".."}, back(at(2026, 10, 15)))
	check(t, []string{"-3m", ".."}, back(at(2026, 8, 14)))
	check(t, []string{"-0", "..", "+2m"}, days(today, at(2027, 1, 14)))
	check(t, []string{"..", "+2m"}, days(at(2027, 1, 1), at(2027, 1, 14)))
	check(t, []string{"3m.."}, back(at(2026, 8, 14)))
	got, err := amount("1m", at(2026, 5, 31))
	if err != nil || got != at(2026, 4, 30) {
		t.Errorf("a month back from May 31 = %v, %v; want 2026-04-30",
			got, err)
	}
}

func TestARangeThatIsOneScopeCoversIt(t *testing.T) {
	check(t, []string{"5", "..", "5"}, day(2026, 11, 5))
	check(t, []string{"-", "09", "..", "-", "09"}, month(2026, 9))
	check(t, []string{"-", "01", "25", "..", "-", "12", "25"}, year(2025))
	check(t, []string{"-", "-"}, year(2026))
}

func TestABadRangeSaysWhy(t *testing.T) {
	checkErr(t, []string{"-", "11", "..", "-", "09"},
		"a range runs forward: 2026-11-01 is after 2026-09-30")
	checkErr(t, []string{"1", "..", "2", "..", "3"},
		"a range has one ..: FROM .. TO")
	checkErr(t, []string{"3x", ".."}, "invalid day: 3x")
	bad := "invalid amount: 3x (+N, -N, or N with d, w or m)"
	if _, err := amount("3x", today); err == nil || err.Error() != bad {
		t.Errorf("amount(3x) = %v, want %q", err, bad)
	}
	checkErr(t, []string{"99999999999m", ".."},
		"amount out of range: 99999999999m")
}

func TestAnOffsetStandsAloneAndSaysWhyNot(t *testing.T) {
	alone := "an offset stands alone: +N or -N"
	checkErr(t, []string{"+1", "12"}, alone)
	checkErr(t, []string{"05", "-1"}, alone)
	checkErr(t, []string{"-", "+1"}, alone)
	checkErr(t, []string{"+"}, "invalid offset: + (+N or -N)")
	checkErr(t, []string{"-x"}, "invalid offset: -x (+N or -N)")
	checkErr(t, []string{"+-1"}, "invalid offset: +-1 (+N or -N)")
	big := "+99999999999999999999"
	checkErr(t, []string{big}, "offset out of range: "+big)
	checkErr(t, []string{"+9223372036854775807"},
		"offset out of range: +9223372036854775807")
	checkErr(t, []string{"-9223372036854775808"},
		"offset out of range: -9223372036854775808")
}

// hr's own: an instant falls on the date it shows in its own zone, and
// an undated one in no range.
func TestContains(t *testing.T) {
	sep := month(2026, 9)
	paris := time.FixedZone("CEST", 2*3600)
	for _, tc := range []struct {
		t    time.Time
		want bool
	}{
		{time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), true},
		{time.Date(2026, 9, 30, 23, 59, 59, 0, time.UTC), true},
		{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), false},
		{time.Date(2026, 8, 31, 23, 59, 59, 0, time.UTC), false},
		{time.Date(2026, 10, 1, 0, 30, 0, 0, paris), false},
		{time.Time{}, false},
	} {
		if got := sep.Contains(tc.t); got != tc.want {
			t.Errorf("September contains %v = %v, want %v", tc.t, got,
				tc.want)
		}
	}
}
