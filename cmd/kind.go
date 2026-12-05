package cmd

import (
	"fmt"
	"strings"

	"github.com/isdg/hr/internal/config"
)

var kindHelp = "filter to a feed kind (repeatable): " +
	strings.Join(config.Kinds, ", ")

// kindFilter normalises and checks the --kind values, and maps each
// feed in cfg to its kind for listing.Filter.
func kindFilter(cfg *config.Config, raw []string) (
	kinds []string, byFeed map[string]string, err error,
) {
	for _, k := range raw {
		k = strings.ToLower(strings.TrimSpace(k))
		if !config.IsKind(k) {
			return nil, nil, fmt.Errorf("unknown --kind %q (%s)",
				k, strings.Join(config.Kinds, ", "))
		}
		kinds = append(kinds, k)
	}
	byFeed = make(map[string]string, len(cfg.Feeds))
	for _, f := range cfg.Feeds {
		byFeed[f.Name] = f.EffectiveKind()
	}
	return kinds, byFeed, nil
}
