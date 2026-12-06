package cmd

import (
	"slices"
	"testing"
)

// A lone -N is marked as a date only among a listing's arguments: never
// as a flag's value, after --, or for another command.
func TestMarkNegatives(t *testing.T) {
	n := func(a string) string { return negative + a }
	for _, tc := range []struct{ args, want []string }{
		{[]string{"list", "-1"}, []string{"list", n("-1")}},
		{[]string{"recent", "-7", "..", "-1", "--unread"},
			[]string{"recent", n("-7"), "..", n("-1"), "--unread"}},
		{[]string{"-C", "v", "bookmarks", "-30", ".."},
			[]string{"-C", "v", "bookmarks", n("-30"), ".."}},
		{[]string{"list", "--feed-width", "-1", "-2"},
			[]string{"list", "--feed-width", "-1", n("-2")}},
		{[]string{"list", "--feed-width=-1", "-2"},
			[]string{"list", "--feed-width=-1", n("-2")}},
		{[]string{"list", "--unread", "-2"},
			[]string{"list", "--unread", n("-2")}},
		{[]string{"list", "--", "-1"}, []string{"list", "--", "-1"}},
		{[]string{"list", "-", "09"}, []string{"list", "-", "09"}},
		{[]string{"list", "-x1"}, []string{"list", "-x1"}},
		{[]string{"read", "-1"}, []string{"read", "-1"}},
	} {
		got := markNegatives(rootCmd, tc.args)
		if !slices.Equal(got, tc.want) {
			t.Errorf("markNegatives(%q) = %q, want %q", tc.args, got,
				tc.want)
		}
		if back := unmarkNegatives(got); !slices.Equal(back, tc.args) {
			t.Errorf("unmarked %q, want %q", back, tc.args)
		}
	}
}
