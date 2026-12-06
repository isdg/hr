package cmd

import (
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/isdg/hr/internal/history"
	"github.com/isdg/hr/internal/listing"
)

var recentOpts listFlags

var recentCmd = &cobra.Command{
	Use:   "recent [DD MM YY]... [-- path...]",
	Short: "List articles you opened, most recent first",
	Long: `List the articles you opened, most recently opened first.

Opens are recorded by ` + "`hr opened`" + `, which hr.vim runs whenever a
vault article is loaded into a buffer. The date, filters and paths match
` + "`hr list`" + `, except that the date and --since bound when an article was
opened, not published.
The log is ~/.hr/<vault>/history.jsonl, outside the vault: it belongs
to this machine and cannot be regenerated.`,
	Args:        cobra.ArbitraryArgs,
	Annotations: map[string]string{takesDates: ""},
	RunE: func(cmd *cobra.Command, args []string) error {
		v, cfg, err := openActiveVault()
		if err != nil {
			return err
		}
		f, err := recentOpts.filter(cmd, cfg, args)
		if err != nil {
			return err
		}
		hist, err := history.Load(v.HistoryPath())
		if err != nil {
			return err
		}
		items, err := listing.Recent(v, f, hist)
		if err != nil {
			return err
		}
		return recentOpts.print(os.Stdout, items, openedTime)
	},
}

func openedTime(it listing.Item) string {
	return it.Opened.Local().Format("2006-01-02 15:04")
}

var openedCmd = &cobra.Command{
	Use:   "opened <path>...",
	Short: "Record that articles were opened (feeds hr recent)",
	Long: `Record that articles were opened, for hr recent.

Each article's vault is the one containing it, found by walking up for
hr.toml, so an editor can call this from any working directory.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		now := time.Now()
		for _, p := range args {
			if err := recordOpen(p, now); err != nil {
				return err
			}
		}
		return nil
	},
}

func recordOpen(p string, at time.Time) error {
	v, abs, err := articleVault(p)
	if err != nil {
		return err
	}
	return history.Record(v.HistoryPath(), abs, at)
}

func init() {
	recentOpts.register(recentCmd,
		"only items opened within (e.g. 7d, 24h)")
	rootCmd.AddCommand(recentCmd)
	rootCmd.AddCommand(openedCmd)
}
