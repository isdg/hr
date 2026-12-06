// Package skip matches articles against the vault's skip patterns:
// regular expressions for what should never land in the vault, such as
// ads, checked against an article's title, url and body.
package skip

import (
	"fmt"
	"regexp"
)

type Rules struct {
	res []*regexp.Regexp
}

// Compile parses patterns, Go regular expressions (RE2 syntax).
func Compile(patterns []string) (*Rules, error) {
	r := &Rules{}
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("skip pattern %q: %w", p, err)
		}
		r.res = append(r.res, re)
	}
	return r, nil
}

// Match returns the first pattern found in the title, url or body, or
// "" if none is. The body's quoted lines, such as a link preview or the
// post replied to, are someone else's words and are not matched. A nil
// *Rules matches nothing.
func (r *Rules) Match(title, url, body string) string {
	if r == nil {
		return ""
	}
	own := quoted.ReplaceAllString(body, "")
	for _, re := range r.res {
		if re.MatchString(title) || re.MatchString(url) ||
			re.MatchString(own) {
			return re.String()
		}
	}
	return ""
}

// quoted matches a Markdown blockquote line.
var quoted = regexp.MustCompile(`(?m)^ {0,3}>.*\n?`)
