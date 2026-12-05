package cmd

import (
	"strings"
	"testing"

	"github.com/isdg/hr/internal/listing"
)

// No articles print as an empty JSON list, never null, so a consumer
// can always index the result.
func TestPrintJSONEmpty(t *testing.T) {
	for _, items := range [][]listing.Item{nil, {}} {
		var out strings.Builder
		if err := printJSON(&out, items); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); got != "[]\n" {
			t.Errorf("printJSON(%#v) = %q, want []", items, got)
		}
	}
}
