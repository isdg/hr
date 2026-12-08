package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/isdg/hr/internal/listing"
	"github.com/isdg/hr/internal/timeline"
	"github.com/isdg/hr/internal/when"
)

var statOpts listFlags

var statCmd = &cobra.Command{
	Use:   "stat [DD MM YY]... [-- path...]",
	Short: "Plot how many articles were published over time",
	Long: `Plot how many articles were published over time, then sum them up.

The date is hr list's, read as plc stat reads it: - 09 25 is September
2025, - - 25 the year, 3m.. the last three months. With none, the chart
runs from the oldest dated article to today. A range up to 93 days is
drawn a day a column, up to 93 weeks a 7-day bin a column, then a month,
then 1, 2, 5, 10... years. The filters are hr list's.`,
	Args:        cobra.ArbitraryArgs,
	Annotations: map[string]string{takesDates: ""},
	RunE: func(cmd *cobra.Command, args []string) error {
		v, cfg, err := openActiveVault()
		if err != nil {
			return err
		}
		f, err := statOpts.filter(cmd, cfg, args)
		if err != nil {
			return err
		}
		items, err := listing.List(v, f)
		if err != nil {
			return err
		}
		return printStat(os.Stdout, items, f.Dates, when.Today())
	},
}

// printStat plots items over dates, or over every dated one through
// today when dates is nil.
func printStat(
	w io.Writer, items []listing.Item, dates *when.Range, today when.Day,
) error {
	days := make([]when.Day, 0, len(items))
	for _, it := range items {
		if !it.Published.IsZero() {
			days = append(days, when.DayOf(it.Published.Time))
		}
	}
	var r when.Range
	if dates != nil {
		r = *dates
	} else if span, ok := timeline.Span(days, today); ok {
		r = span
	} else {
		_, err := fmt.Fprintln(w, "(no articles)")
		return err
	}
	out := timeline.New(r, days).Plot("articles") +
		timeline.Summarize(r, days, today).Block("articles")
	if undated := len(items) - len(days); undated > 0 {
		out += fmt.Sprintf("  Undated      : %d\n", undated)
	}
	_, err := fmt.Fprint(w, out)
	return err
}

func init() {
	statOpts.registerFilters(statCmd, "only items newer than (e.g. 7d, 24h)")
	rootCmd.AddCommand(statCmd)
}
