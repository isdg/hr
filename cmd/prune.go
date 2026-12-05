package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/isdg/hr/internal/syncer"
)

var (
	pruneFeed   string
	pruneDryRun bool
)

var pruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Delete synced articles that match a skip pattern",
	Long: `Delete synced articles that match a skip pattern.

Sync tombstones an item matching one of hr.toml's skip patterns instead
of writing it, but leaves alone articles synced before the pattern was
added. prune deletes those the way ` + "`hr delete`" + ` does, recording the
pattern in the tombstone. Manual feeds are never pruned. Nothing is
committed.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		v, cfg, err := openActiveVault()
		if err != nil {
			return err
		}
		if len(cfg.Skip) == 0 {
			return errors.New("hr.toml sets no skip patterns")
		}
		pruned, err := syncer.Prune(syncer.PruneOptions{
			Vault: v, Config: cfg, FeedName: pruneFeed, DryRun: pruneDryRun,
		})
		printPruned(os.Stdout, newStyler(os.Stdout), pruned, pruneDryRun)
		return err
	},
}

func printPruned(w io.Writer, st styler, pruned []syncer.Pruned, dry bool) {
	nameW := 0
	for _, p := range pruned {
		nameW = max(nameW, len(p.Feed))
	}
	for _, p := range pruned {
		title := strings.Join(strings.Fields(p.Title), " ")
		fmt.Fprintf(w, "  %-*s  %s  %s\n", nameW, p.Feed, title,
			st.dim("("+p.Pattern+")"))
	}
	verb := "pruned"
	if dry {
		verb = "would prune"
	}
	fmt.Fprintf(w, "%s %s %s\n", st.bold("✓"), verb,
		plural(len(pruned), "article"))
}

func init() {
	pruneCmd.Flags().StringVar(&pruneFeed, "feed", "",
		"prune only this feed name")
	pruneCmd.Flags().BoolVarP(&pruneDryRun, "dry-run", "n", false,
		"list the matching articles without deleting them")
	rootCmd.AddCommand(pruneCmd)
}
