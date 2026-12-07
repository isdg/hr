// Package emoji removes emoji as UTS #51 defines them: characters shown
// as emoji by default, characters asked to be (U+FE0F), and the
// sequences built from them. Text-style symbols such as © and ↔ stay,
// and a keycap keeps its digit. Titles and headings also drop check
// marks and crosses, which elsewhere keep a text form.
package emoji

//go:generate go run gen.go

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

const (
	vs16   = '\uFE0F'
	zwj    = '\u200D'
	keycap = '\u20E3'
)

// Strip removes the emoji and marks from a title.
func Strip(s string) string {
	if !candidate([]byte(s)) {
		return s
	}
	return string(strip([]byte(s), nil, nil, false))
}

// StripMarkdown removes the emoji from Markdown src outside code and raw
// HTML. An image or emphasis holding only emoji goes whole; a link whose
// text is only emoji becomes an autolink to its destination.
func StripMarkdown(src []byte) []byte {
	if !candidate(src) {
		return src
	}
	keep, heads := scope(src)
	return strip(src, keep, heads, true)
}

// candidate reports whether s holds a rune Strip might remove, so text
// without one skips the Markdown parse.
func candidate(s []byte) bool {
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, n := utf8.DecodeRune(s[i:])
		if r == vs16 || r == keycap || isMark(r) ||
			unicode.Is(emojiTable, r) {
			return true
		}
		i += n
	}
	return false
}

type span struct{ start, end int }

var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

// scope returns the sorted byte ranges of src that hold code or raw
// HTML, which keep their emoji, and those that hold heading text.
func scope(src []byte) (keep, heads []span) {
	add := func(segs *text.Segments) {
		for i := 0; i < segs.Len(); i++ {
			s := segs.At(i)
			keep = append(keep, span{s.Start, s.Stop})
		}
	}
	doc := md.Parser().Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			for i := 0; i < n.Lines().Len(); i++ {
				s := n.Lines().At(i)
				heads = append(heads, span{s.Start, s.Stop})
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			add(n.Lines())
			return ast.WalkSkipChildren, nil
		case *ast.HTMLBlock:
			add(n.Lines())
			if n.HasClosure() {
				c := n.ClosureLine
				keep = append(keep, span{c.Start, c.Stop})
			}
			return ast.WalkSkipChildren, nil
		case *ast.CodeSpan:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					keep = append(keep, span{t.Segment.Start, t.Segment.Stop})
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.RawHTML:
			add(n.Segments)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	sort.Slice(keep, func(i, j int) bool {
		return keep[i].start < keep[j].start
	})
	var merged []span
	for _, k := range keep {
		if n := len(merged); n > 0 && k.start <= merged[n-1].end {
			merged[n-1].end = max(merged[n-1].end, k.end)
			continue
		}
		merged = append(merged, k)
	}
	return merged, heads
}

type stripper struct {
	src   []byte
	out   []byte
	heads []span
	md    bool
}

func strip(src []byte, keep, heads []span, md bool) []byte {
	s := &stripper{
		src: src, out: make([]byte, 0, len(src)), heads: heads, md: md,
	}
	i := 0
	for _, k := range append(keep, span{len(src), len(src)}) {
		if k.start < i {
			continue
		}
		s.scan(i, k.start)
		s.out = append(s.out, src[k.start:k.end]...)
		i = k.end
	}
	return s.out
}

// scan copies src[i:limit] to out without its emoji.
func (s *stripper) scan(i, limit int) {
	for i < limit {
		if s.md {
			if j, ok := s.markup(i, limit); ok {
				i = j
				continue
			}
		}
		j, repl, invisible := s.seq(i, limit)
		switch {
		case j == i:
			_, n := utf8.DecodeRune(s.src[i:limit])
			s.out = append(s.out, s.src[i:i+n]...)
			i += n
		case repl != 0:
			s.out = utf8.AppendRune(s.out, repl)
			i = j
		case invisible:
			i = j
		default:
			i = s.removed(j, limit)
		}
	}
}

func (s *stripper) peek(i, limit int) (rune, int) {
	if i >= limit {
		return -1, 0
	}
	return utf8.DecodeRune(s.src[i:limit])
}

func isRI(r rune) bool { return 0x1F1E6 <= r && r <= 0x1F1FF }

func isKeycapBase(r rune) bool {
	return r == '#' || r == '*' || ('0' <= r && r <= '9')
}

func isMark(r rune) bool {
	switch r {
	case '✓', '✔', '✖', '✗', '✘':
		return true
	}
	return false
}

// titled reports whether i lies in a title or a heading.
func (s *stripper) titled(i int) bool {
	if !s.md {
		return true
	}
	k := sort.Search(len(s.heads), func(k int) bool {
		return s.heads[k].end > i
	})
	return k < len(s.heads) && s.heads[k].start <= i
}

// textForm maps check marks and crosses, which often carry data in
// tables and lists, to their text forms rather than dropping them.
var textForm = map[rune]rune{
	'\u2705': '✓', '\u2714': '✓', // ✅ ✔
	'\u274C': '✗', '\u274E': '✗', '\u2716': '✗', // ❌ ❎ ✖
}

// seq returns the end of the emoji sequence at i, or i when none starts
// there, and what replaces it: a keycap's base or a mark's text form. A
// stray U+FE0F is invisible and leaves no gap to close.
func (s *stripper) seq(i, limit int) (end int, repl rune, invisible bool) {
	r, n := s.peek(i, limit)
	next, _ := s.peek(i+n, limit)
	switch {
	case (isMark(r) || textForm[r] != 0) && s.titled(i):
		return s.element(i, limit), 0, false
	case isKeycapBase(r):
		j := i + n
		if next == vs16 {
			j += utf8.RuneLen(vs16)
		}
		if k, kn := s.peek(j, limit); k == keycap {
			return j + kn, r, false
		}
		return i, 0, false
	case textForm[r] != 0 && (unicode.Is(presentation, r) || next == vs16):
		return s.element(i, limit), textForm[r], false
	case isRI(r):
		if isRI(next) {
			return i + n + 4, 0, false
		}
		return i + n, 0, false
	case r == vs16:
		return i + n, 0, true
	case unicode.Is(presentation, r) || unicode.Is(modifier, r) ||
		(unicode.Is(emojiTable, r) &&
			(next == vs16 || unicode.Is(modifier, next))):
		j := s.element(i, limit)
		for {
			z, zn := s.peek(j, limit)
			e, _ := s.peek(j+zn, limit)
			if z != zwj || !unicode.Is(emojiTable, e) || isKeycapBase(e) {
				break
			}
			j = s.element(j+zn, limit)
		}
		return j, 0, false
	}
	return i, 0, false
}

// element consumes one emoji with its selector, modifier and tags.
func (s *stripper) element(i, limit int) int {
	_, n := s.peek(i, limit)
	j := i + n
	for {
		r, rn := s.peek(j, limit)
		if r != vs16 && !unicode.Is(modifier, r) {
			break
		}
		j += rn
	}
	for {
		r, rn := s.peek(j, limit)
		if r < 0xE0020 || r > 0xE007F {
			return j
		}
		j += rn
		if r == 0xE007F {
			return j
		}
	}
}

const (
	opening = "([{«„“\"'*_~>"
	closing = ")]}»”\"'.,;:!?…*_~"
)

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isBlank(r rune) bool { return r == ' ' || r == '\t' }

// bareLine matches a line left with nothing but block markers.
var bareLine = regexp.MustCompile(
	`^[ \t]*(?:[-+*]|\d{1,9}[.)]|#{1,6}|>(?:[ \t]*>)*)?[ \t]*$`)

// removed closes the gap an emoji run left before j, and returns where
// scanning resumes: no doubled, leading or trailing space, no words run
// together, and no line left holding only a list or quote marker.
func (s *stripper) removed(j, limit int) int {
	next := rune('\n')
	if j < len(s.src) {
		next, _ = utf8.DecodeRune(s.src[j:])
	}
	endTag := next == '<' && j+1 < len(s.src) && s.src[j+1] == '/'
	if next == '\n' || next == '\r' || endTag ||
		strings.ContainsRune(closing, next) {
		for n := len(s.out); n > 0 && isBlank(rune(s.out[n-1])); n-- {
			s.out = s.out[:n-1]
		}
	}
	prev := rune('\n')
	if len(s.out) > 0 {
		prev, _ = utf8.DecodeLastRune(s.out)
	}
	switch {
	case prev == '\n' || isBlank(prev) || strings.ContainsRune(opening, prev):
		for j < limit && isBlank(rune(s.src[j])) {
			j++
		}
	case isWord(prev) && isWord(next):
		s.out = append(s.out, ' ')
	}
	eol := j == len(s.src) || (j < limit &&
		(s.src[j] == '\n' || s.src[j] == '\r'))
	if !s.md || !eol {
		return j
	}
	line := len(s.out)
	for line > 0 && s.out[line-1] != '\n' {
		line--
	}
	if !bareLine.Match(s.out[line:]) {
		return j
	}
	s.out = s.out[:line]
	if j < limit && s.src[j] == '\r' {
		j++
	}
	if j < limit && s.src[j] == '\n' {
		j++
	}
	return j
}

var (
	autolink = regexp.MustCompile(`^<[A-Za-z][A-Za-z0-9+.\-]{1,31}:[^\s<>]*>`)
	absolute = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]{1,31}:[^\s<>]+$`)
)

// markup handles the Markdown around emoji at i: escapes, link
// destinations and autolinks pass through untouched, and images, links
// and emphasis holding only emoji are rewritten.
func (s *stripper) markup(i, limit int) (int, bool) {
	src := s.src
	at := func(k int, c byte) bool { return k < limit && src[k] == c }
	switch c := src[i]; {
	case c == '\\' && i+1 < limit:
		_, n := utf8.DecodeRune(src[i+1 : limit])
		s.out = append(s.out, src[i:i+1+n]...)
		return i + 1 + n, true
	case c == ']' && at(i+1, '('):
		if end, ok := s.destEnd(i+2, limit); ok {
			s.out = append(s.out, src[i:end]...)
			return end, true
		}
	case c == '<':
		if m := autolink.Find(src[i:limit]); m != nil {
			s.out = append(s.out, m...)
			return i + len(m), true
		}
	case c == '!' && at(i+1, '['):
		if end, _, ok := s.emojiLink(i+2, limit); ok {
			return s.removed(end, limit), true
		}
	case c == '[':
		if end, dest, ok := s.emojiLink(i+1, limit); ok {
			if absolute.Match(dest) {
				s.out = append(s.out, '<')
				s.out = append(s.out, dest...)
				s.out = append(s.out, '>')
				return end, true
			}
			return s.removed(end, limit), true
		}
	case c == '*' || c == '_' || c == '~':
		n := 1
		for n < 3 && at(i+n, c) {
			n++
		}
		j, ok := s.emojiOnly(i+n, limit)
		if ok && j+n <= limit && string(src[j:j+n]) == string(src[i:i+n]) &&
			!at(j+n, c) {
			return s.removed(j+n, limit), true
		}
	}
	return i, false
}

// emojiOnly consumes emoji and blanks from i, and reports whether it met
// at least one emoji before anything else.
func (s *stripper) emojiOnly(i, limit int) (int, bool) {
	seen := false
	for {
		for i < limit && isBlank(rune(s.src[i])) {
			i++
		}
		j, repl, invisible := s.seq(i, limit)
		if j == i || repl != 0 {
			return i, seen
		}
		seen = seen || !invisible
		i = j
	}
}

// emojiLink matches `<emoji>](<dest>)` from i, the text of a link or
// image that holds only emoji, and returns its end and destination.
func (s *stripper) emojiLink(i, limit int) (int, []byte, bool) {
	j, ok := s.emojiOnly(i, limit)
	if !ok || j+1 >= limit || s.src[j] != ']' || s.src[j+1] != '(' {
		return 0, nil, false
	}
	end, ok := s.destEnd(j+2, limit)
	if !ok {
		return 0, nil, false
	}
	dest := strings.TrimSpace(string(s.src[j+2 : end-1]))
	dest, _, _ = strings.Cut(dest, " ")
	dest = strings.TrimSuffix(strings.TrimPrefix(dest, "<"), ">")
	return end, []byte(dest), true
}

// destEnd returns the end of a link destination opened just before i,
// past its closing parenthesis.
func (s *stripper) destEnd(i, limit int) (int, bool) {
	depth := 0
	for k := i; k < limit; k++ {
		switch s.src[k] {
		case '\n':
			return 0, false
		case '\\':
			k++
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return k + 1, true
			}
			depth--
		}
	}
	return 0, false
}
