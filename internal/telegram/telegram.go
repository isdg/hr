// Package telegram reads a public Telegram channel through its web
// preview, t.me/s/<channel>, which Telegram serves without an account
// as HTML pages of 20 posts, newest last, each linking to the page
// before it.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"github.com/mmcdole/gofeed"
)

const origin = "https://t.me"

var hosts = []string{"t.me", "www.t.me", "telegram.me", "www.telegram.me"}

// Matches reports whether rawURL is on Telegram's web, and so names a
// channel for Fetch rather than a feed.
func Matches(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && slices.Contains(hosts, strings.ToLower(u.Host))
}

// Telegram usernames are 4 to 32 characters; t.me paths that are not
// usernames (joinchat, +invite, c/<id>) fail this pattern.
var username = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{3,31}$`)

// Channel returns the channel a t.me link names, given as
// t.me/<channel> or t.me/s/<channel>.
func Channel(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	path := strings.Trim(u.Path, "/")
	path = strings.TrimPrefix(path, "s/")
	if !username.MatchString(path) {
		return "", fmt.Errorf(
			"%s: not a public channel link (t.me/<channel>)", rawURL)
	}
	return path, nil
}

type Options struct {
	// Client makes the requests; nil means http.DefaultClient.
	Client    *http.Client
	UserAgent string

	// Known reports whether the vault already holds a post. Fetch pages
	// back through the channel until a page holds a known post; nil
	// fetches every post back to the first.
	Known func(*gofeed.Item) bool

	// Max, when positive, stops Fetch once it holds that many posts.
	Max int
}

// Fetch reads the channel rawURL links to, newest post first: the
// latest page, then older pages until Options.Known or Options.Max stops
// it. Service messages (pins, live stream notices) are left out.
func Fetch(
	ctx context.Context, rawURL string, opts Options,
) (*gofeed.Feed, error) {
	name, err := Channel(rawURL)
	if err != nil {
		return nil, err
	}
	client := http.DefaultClient
	if opts.Client != nil {
		client = opts.Client
	}
	// t.me answers a missing or preview-less channel with a redirect to
	// its landing page, which would parse as an empty channel.
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	next := origin + "/s/" + name
	var feed *gofeed.Feed
	before := 0
	for next != "" {
		p, err := fetchPage(ctx, &noRedirect, next, opts.UserAgent)
		if err != nil {
			return nil, err
		}
		if feed == nil {
			feed = &gofeed.Feed{
				Title:       p.title,
				Description: p.description,
				Link:        origin + "/s/" + name,
			}
		}
		for _, it := range slices.Backward(p.posts) {
			feed.Items = append(feed.Items, it)
		}
		if opts.Max > 0 && len(feed.Items) >= opts.Max {
			feed.Items = feed.Items[:opts.Max]
			break
		}
		// t.me leaves the link off some pages with older posts behind
		// them, so page on from the oldest one shown until none is left.
		older := p.prev
		if older == 0 {
			older = p.oldest
		}
		if older <= 1 || opts.Known != nil &&
			slices.ContainsFunc(p.posts, opts.Known) {
			break
		}
		if before != 0 && older >= before {
			return nil, fmt.Errorf("%s: paging stalled at before=%d",
				next, older)
		}
		before = older
		next = origin + "/s/" + name + "?before=" + strconv.Itoa(before)
	}
	return feed, nil
}

func fetchPage(
	ctx context.Context, client *http.Client, pageURL, ua string,
) (*page, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", pageURL, nil)
	if err != nil {
		return nil, err
	}
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if loc := resp.Header.Get("Location"); resp.StatusCode/100 == 3 {
		return nil, fmt.Errorf("%s redirects to %s: no such public "+
			"channel, or its web preview is off", pageURL, loc)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %s", pageURL, resp.Status)
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil, err
	}
	p, err := parsePage(resp.Body, base)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pageURL, err)
	}
	return p, nil
}

type page struct {
	title, description string
	posts              []*gofeed.Item // oldest first, as listed

	// prev is the before= of the older page, or 0 on the first page.
	prev int
	// oldest is the lowest message id shown, service messages included,
	// or 0 on an empty page.
	oldest int
}

var errNoChannel = errors.New("no channel preview on the page")

func parsePage(r io.Reader, base *url.URL) (*page, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	p := &page{
		title: text(doc.Find(".tgme_channel_info_header_title")),
		description: strings.TrimSpace(
			doc.Find(".tgme_channel_info_description").Text()),
	}
	wraps := doc.Find(".tgme_widget_message_wrap")
	if wraps.Length() == 0 && doc.Find(".tgme_channel_info").Length() == 0 {
		return nil, errNoChannel
	}
	var errs []error
	wraps.Each(func(i int, w *goquery.Selection) {
		m := w.Find(".tgme_widget_message").First()
		_, n, _ := strings.Cut(m.AttrOr("data-post", ""), "/")
		if id, err := strconv.Atoi(n); err == nil && id > 0 &&
			(p.oldest == 0 || id < p.oldest) {
			p.oldest = id
		}
		it, err := parsePost(m, base)
		if err != nil {
			errs = append(errs, fmt.Errorf("post %d: %w", i+1, err))
		} else if it != nil {
			p.posts = append(p.posts, it)
		}
	})
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if href, ok := doc.Find(`link[rel="prev"]`).Attr("href"); ok {
		u, err := url.Parse(href)
		if err == nil {
			p.prev, err = strconv.Atoi(u.Query().Get("before"))
		}
		if err != nil || p.prev <= 0 {
			return nil, fmt.Errorf("bad link to the older page: %q", href)
		}
	}
	return p, nil
}

// parsePost turns one message into an item, or nil for a service
// message. Telegram renders some posts twice, the second time inside
// .media_not_supported_cont for clients that cannot show the first.
func parsePost(
	m *goquery.Selection, base *url.URL,
) (*gofeed.Item, error) {
	post, ok := m.Attr("data-post")
	if !ok || !strings.Contains(post, "/") {
		return nil, errors.New("no data-post")
	}
	stamp, _ := m.Find(".tgme_widget_message_date time").Attr("datetime")
	published, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return nil, fmt.Errorf("%s: no date: %w", post, err)
	}
	if m.HasClass("service_message") {
		return nil, nil
	}
	m.Find(".media_not_supported_cont").Remove()
	link := origin + "/" + post

	var body, kinds []string
	if fwd := m.Find(".tgme_widget_message_forwarded_from"); fwd.Length() > 0 {
		body = append(body, "<p>"+innerHTML(fwd, base)+"</p>")
	}
	if r := m.Find(".tgme_widget_message_reply"); r.Length() > 0 {
		body = append(body, reply(r, base))
	}
	media := m.Find(strings.Join([]string{
		".tgme_widget_message_photo_wrap",
		".tgme_widget_message_video_player",
		".tgme_widget_message_document_wrap",
		".tgme_widget_message_poll",
	}, ", ")).Not(".tgme_widget_message_reply *, " +
		".tgme_widget_message_link_preview *")
	media.Each(func(_ int, s *goquery.Selection) {
		out, kind := mediaHTML(s, base, link)
		body, kinds = append(body, out), append(kinds, kind)
	})
	txt := m.Find(".tgme_widget_message_text.js-message_text").First()
	if txt.Length() > 0 {
		body = append(body, "<div>"+innerHTML(txt, base)+"</div>")
	}
	if lp := m.Find(".tgme_widget_message_link_preview"); lp.Length() > 0 {
		body = append(body, linkPreview(lp, base))
	}
	if len(body) == 0 {
		body = append(body, `<p><a href="`+link+
			`">View this post in Telegram</a></p>`)
	}

	return &gofeed.Item{
		Title:           title(txt, kinds, post),
		Link:            link,
		GUID:            link,
		Content:         strings.Join(body, "\n"),
		Published:       stamp,
		PublishedParsed: &published,
	}, nil
}

func reply(r *goquery.Selection, base *url.URL) string {
	href := resolve(base, r.AttrOr("href", ""))
	who := text(r.Find(".tgme_widget_message_author_name"))
	quote := innerHTML(r.Find(".js-message_reply_text"), base)
	return `<blockquote><p><a href="` + href + `">In reply to ` +
		html.EscapeString(who) + "</a></p><p>" + quote + "</p></blockquote>"
}

var bgImage = regexp.MustCompile(`background-image:url\('([^']+)'\)`)

func mediaHTML(s *goquery.Selection, base *url.URL, link string) (
	out, kind string,
) {
	href := resolve(base, s.AttrOr("href", link))
	switch {
	case s.HasClass("tgme_widget_message_photo_wrap"):
		m := bgImage.FindStringSubmatch(s.AttrOr("style", ""))
		if m == nil {
			return `<p><a href="` + href + `">Photo</a></p>`, "Photo"
		}
		return `<p><img src="` + resolve(base, m[1]) +
			`" alt="Photo"></p>`, "Photo"
	case s.HasClass("tgme_widget_message_video_player"):
		label := "Video"
		if d := text(s.Find(".message_video_duration")); d != "" {
			label += " (" + d + ")"
		}
		return `<p><a href="` + href + `">` + label + `</a></p>`, "Video"
	case s.HasClass("tgme_widget_message_document_wrap"):
		name := text(s.Find(".tgme_widget_message_document_title"))
		if name == "" {
			name = "File"
		}
		label := name
		if x := text(s.Find(".tgme_widget_message_document_extra")); x != "" {
			label += " (" + x + ")"
		}
		return `<p><a href="` + href + `">` + html.EscapeString(label) +
			`</a></p>`, name
	default:
		return poll(s), "Poll: " +
			text(s.Find(".tgme_widget_message_poll_question"))
	}
}

func poll(s *goquery.Selection) string {
	var b strings.Builder
	b.WriteString("<p><b>" +
		html.EscapeString(text(s.Find(".tgme_widget_message_poll_question"))) +
		"</b>")
	if t := text(s.Find(".tgme_widget_message_poll_type")); t != "" {
		b.WriteString(" (" + html.EscapeString(t) + ")")
	}
	b.WriteString("</p><ul>")
	s.Find(".tgme_widget_message_poll_option").Each(
		func(_ int, o *goquery.Selection) {
			b.WriteString("<li>" + html.EscapeString(text(o.Find(
				".tgme_widget_message_poll_option_text"))))
			if pct := text(o.Find(
				".tgme_widget_message_poll_option_percent")); pct != "" {
				b.WriteString(" — " + html.EscapeString(pct))
			}
			b.WriteString("</li>")
		})
	b.WriteString("</ul>")
	return b.String()
}

func linkPreview(lp *goquery.Selection, base *url.URL) string {
	href := resolve(base, lp.AttrOr("href", ""))
	label := text(lp.Find(".link_preview_title"))
	if site := text(lp.Find(".link_preview_site_name")); label == "" {
		label = site
	} else if site != "" {
		label = site + ": " + label
	}
	if label == "" {
		label = href
	}
	out := `<blockquote><p><a href="` + href + `">` + html.EscapeString(label) +
		"</a></p>"
	if d := lp.Find(".link_preview_description"); d.Length() > 0 {
		out += "<p>" + innerHTML(d, base) + "</p>"
	}
	return out + "</blockquote>"
}

const titleMax = 80

// title is the post's first line that has a letter or digit in it, cut
// to titleMax runes at a word boundary; a post with no such text is
// named by its media, or failing that by its number.
func title(txt *goquery.Selection, kinds []string, post string) string {
	if txt.Length() > 0 {
		c := txt.Clone()
		c.Find("br").ReplaceWithHtml("\n")
		c.Find("blockquote, pre, p, div").AppendHtml("\n")
		for line := range strings.Lines(c.Text()) {
			line = strings.Join(strings.Fields(line), " ")
			if strings.IndexFunc(line, isAlnum) >= 0 {
				return clip(line, titleMax)
			}
		}
	}
	if len(kinds) > 0 {
		return clip(kinds[0], titleMax)
	}
	_, n, _ := strings.Cut(post, "/")
	return "Post " + n
}

func clip(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndexByte(cut, ' '); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:—-") + "…"
}

// innerHTML returns s's HTML with Telegram's widget markup taken out:
// emoji images become their characters, custom emoji, spoilers and the
// text div Telegram nests in some albums their contents, and relative
// links absolute.
func innerHTML(s *goquery.Selection, base *url.URL) string {
	c := s.Clone()
	c.Find("i.emoji").Each(func(_ int, e *goquery.Selection) {
		e.ReplaceWithHtml(html.EscapeString(e.Text()))
	})
	c.Find("tg-emoji, tg-spoiler, .tgme_widget_message_text").Each(
		func(_ int, e *goquery.Selection) {
			e.ReplaceWithSelection(e.Contents())
		})
	c.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		a.SetAttr("href", resolve(base, a.AttrOr("href", "")))
		a.RemoveAttr("onclick")
		a.RemoveAttr("target")
		a.RemoveAttr("rel")
	})
	out, _ := c.Html()
	return strings.TrimSpace(out)
}

func resolve(base *url.URL, ref string) string {
	// t.me escapes & twice in some links, so they arrive as &amp;.
	ref = strings.ReplaceAll(ref, "&amp;", "&")
	u, err := base.Parse(ref)
	if err != nil {
		return ref
	}
	return u.String()
}

func text(s *goquery.Selection) string {
	return strings.Join(strings.Fields(s.First().Text()), " ")
}

func isAlnum(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
