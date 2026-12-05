package telegram

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mmcdole/gofeed"
)

func TestChannel(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"https://t.me/cryptovalerii", "cryptovalerii"},
		{"https://t.me/s/cryptovalerii", "cryptovalerii"},
		{"https://t.me/s/cryptovalerii/?before=9", "cryptovalerii"},
		{"http://telegram.me/Durov", "Durov"},
		{"https://t.me/joinchat/AAAA", ""},
		{"https://t.me/+AbCdEf", ""},
		{"https://t.me/c/1234/5", ""},
		{"https://t.me/durov/42", ""},
		{"https://t.me/abc", ""},
	} {
		got, err := Channel(tc.in)
		if tc.want == "" {
			if err == nil {
				t.Errorf("Channel(%q) = %q, want an error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("Channel(%q) = %q, %v; want %q",
				tc.in, got, err, tc.want)
		}
	}
}

func TestMatches(t *testing.T) {
	for in, want := range map[string]bool{
		"https://t.me/s/durov":       true,
		"https://T.ME/durov":         true,
		"https://telegram.me/durov":  true,
		"https://example.com/feed":   false,
		"https://t.me.example/durov": false,
	} {
		if got := Matches(in); got != want {
			t.Errorf("Matches(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParsePage(t *testing.T) {
	f, err := os.Open("testdata/channel.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	base, _ := url.Parse("https://t.me/s/testchan")
	p, err := parsePage(f, base)
	if err != nil {
		t.Fatal(err)
	}
	if p.title != "Test Channel" || p.description != "A channel for tests" {
		t.Errorf("channel = %q, %q", p.title, p.description)
	}
	if p.prev != 10 || p.oldest != 10 {
		t.Errorf("prev = %d, oldest = %d, want 10 and 10", p.prev, p.oldest)
	}

	type want struct {
		title    string
		has, not []string
	}
	cases := map[int]want{
		11: {"First real line: bold & more", []string{
			"🎙🎙", "<b>bold</b>", "hidden", "<code>&lt;x&gt;</code>",
			`href="https://t.me/s/testchan?q=%23Tag"`,
			`href="https://example.com/a?b=1&amp;c=2"`,
			`href="https://example.com/d?e=1&amp;f=2"`,
		}, []string{"onclick", "tg-spoiler", "tg-emoji", `class="emoji"`,
			"12</span>"}},
		12: {"Caption under a photo", []string{
			`<img src="https://cdn.example/one.jpg" alt="Photo">`,
		}, nil},
		13: {"Album caption", []string{
			"https://cdn.example/a.jpg", "https://cdn.example/b.jpg",
		}, []string{"Please open Telegram", "tgme_widget_message_text"}},
		15: {"A talk, recorded", []string{
			`<a href="https://t.me/testchan/15">Video (1:12)</a>`,
		}, []string{"not supported", "Please open", "v.mp4"}},
		16: {"Forwarded words", []string{
			"Forwarded from", `href="https://t.me/otherchan/2952"`,
		}, nil},
		17: {"Following up", []string{
			`<a href="https://t.me/testchan/12">In reply to Test Channel`,
			"<p>Caption under a photo</p>",
		}, nil},
		18: {"Poll: Is this clear?", []string{
			"<b>Is this clear?</b> (Anonymous Poll)",
			"<li>Yes — 60%</li>", "<li>No — 40%</li>",
		}, nil},
		19: {"The recording, voice only", []string{
			`<a href="https://t.me/testchan/19">Audio</a>`,
		}, nil},
		20: {"Worth reading", []string{
			`<a href="https://example.org/post">example.org: A post</a>`,
			"What it says<br/>in two lines",
		}, nil},
		21: {"Post 21", []string{
			`<a href="https://t.me/testchan/21">View this post in Telegram`,
		}, []string{"Please open"}},
		22: {"This line goes on well past the length a title should " +
			"have, so it gets cut at a…", nil, nil},
	}
	if len(p.posts) != len(cases) {
		t.Fatalf("got %d posts, want %d (the service message dropped)",
			len(p.posts), len(cases))
	}
	for _, it := range p.posts {
		n, _ := strconv.Atoi(it.GUID[strings.LastIndex(it.GUID, "/")+1:])
		w, ok := cases[n]
		if !ok {
			t.Errorf("unexpected post %s", it.GUID)
			continue
		}
		link := "https://t.me/testchan/" + strconv.Itoa(n)
		if it.GUID != link || it.Link != link {
			t.Errorf("post %d: guid %q link %q", n, it.GUID, it.Link)
		}
		if it.Title != w.title {
			t.Errorf("post %d: title %q, want %q", n, it.Title, w.title)
		}
		if it.PublishedParsed == nil || it.PublishedParsed.Day() != n-9 {
			t.Errorf("post %d: published %v", n, it.PublishedParsed)
		}
		for _, s := range w.has {
			if !strings.Contains(it.Content, s) {
				t.Errorf("post %d: content lacks %q:\n%s", n, s, it.Content)
			}
		}
		for _, s := range w.not {
			if strings.Contains(it.Content, s) {
				t.Errorf("post %d: content has %q:\n%s", n, s, it.Content)
			}
		}
	}
}

// channel serves a fake t.me preview of posts 1..n, perPage to a page,
// and counts the pages it serves.
type channel struct {
	n, perPage int
	served     atomic.Int32
}

func (c *channel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/s/chan" {
		http.Redirect(w, r, "/chan", http.StatusFound)
		return
	}
	c.served.Add(1)
	before := c.n + 1
	if b := r.URL.Query().Get("before"); b != "" {
		before, _ = strconv.Atoi(b)
	}
	first := max(1, before-c.perPage)
	var b strings.Builder
	b.WriteString("<html><head>")
	if first > 1 {
		fmt.Fprintf(&b, `<link rel="prev" href="/s/chan?before=%d">`, first)
	}
	b.WriteString(`</head><body><div class="tgme_channel_info"></div>`)
	for i := first; i < before; i++ {
		fmt.Fprintf(&b, `<div class="tgme_widget_message_wrap">`+
			`<div class="tgme_widget_message" data-post="chan/%d">`+
			`<div class="tgme_widget_message_text js-message_text">`+
			`Post number %d</div><a class="tgme_widget_message_date">`+
			`<time datetime="2026-01-01T00:00:00+00:00"></time></a>`+
			`</div></div>`, i, i)
	}
	b.WriteString("</body></html>")
	_, _ = w.Write([]byte(b.String()))
}

// toServer sends every request to srv, as if srv were t.me.
type toServer struct{ srv *httptest.Server }

func (s toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "t.me" {
		return nil, fmt.Errorf("request to %s, want t.me", r.URL.Host)
	}
	u, _ := url.Parse(s.srv.URL)
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(r)
}

func fetch(t *testing.T, h http.Handler, opts Options) (*gofeed.Feed, error) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	opts.Client = &http.Client{Transport: toServer{srv}}
	return Fetch(context.Background(), "https://t.me/chan", opts)
}

func guids(f *gofeed.Feed) []string {
	var out []string
	for _, it := range f.Items {
		out = append(out, it.GUID[strings.LastIndex(it.GUID, "/")+1:])
	}
	return out
}

func TestFetchWholeHistory(t *testing.T) {
	c := &channel{n: 45, perPage: 20}
	f, err := fetch(t, c, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := guids(f)
	if len(got) != 45 || got[0] != "45" || got[44] != "1" {
		t.Errorf("guids = %v, want 45 down to 1", got)
	}
	if n := c.served.Load(); n != 3 {
		t.Errorf("served %d pages, want 3", n)
	}
	if f.Link != "https://t.me/s/chan" {
		t.Errorf("feed link = %q", f.Link)
	}
}

func TestFetchStopsAtKnownPost(t *testing.T) {
	c := &channel{n: 45, perPage: 20}
	known := func(it *gofeed.Item) bool {
		return it.GUID == "https://t.me/chan/20"
	}
	f, err := fetch(t, c, Options{Known: known})
	if err != nil {
		t.Fatal(err)
	}
	// Pages are 26..45 and 6..25: the second holds post 20.
	if got := guids(f); len(got) != 40 || got[39] != "6" {
		t.Errorf("guids = %v, want 45 down to 6", got)
	}
	if n := c.served.Load(); n != 2 {
		t.Errorf("served %d pages, want 2", n)
	}
}

func TestFetchStopsAtMax(t *testing.T) {
	c := &channel{n: 45, perPage: 20}
	f, err := fetch(t, c, Options{Max: 30})
	if err != nil {
		t.Fatal(err)
	}
	if got := guids(f); len(got) != 30 || got[0] != "45" || got[29] != "16" {
		t.Errorf("guids = %v, want 45 down to 16", got)
	}
	if n := c.served.Load(); n != 2 {
		t.Errorf("served %d pages, want 2", n)
	}
}

func TestFetchErrors(t *testing.T) {
	page := func(body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		})
	}
	stalled := `<link rel="prev" href="/s/chan?before=50">` +
		`<div class="tgme_channel_info"></div>`
	for name, tc := range map[string]struct {
		h    http.Handler
		want string
	}{
		"redirect": {http.RedirectHandler("/chan", http.StatusFound),
			"no such public channel"},
		"not found": {http.NotFoundHandler(), "HTTP 404"},
		"no preview": {page("<html><body>hello</body></html>"),
			errNoChannel.Error()},
		"no date": {page(`<div class="tgme_widget_message_wrap">` +
			`<div class="tgme_widget_message" data-post="chan/1">` +
			`</div></div>`), "chan/1: no date"},
		"no post id": {page(`<div class="tgme_widget_message_wrap">` +
			`<div class="tgme_widget_message"></div></div>`), "no data-post"},
		"stalled": {page(stalled), "paging stalled"},
		"bad prev": {page(`<link rel="prev" href="/s/chan?before=x">` +
			`<div class="tgme_channel_info"></div>`), "older page"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := fetch(t, tc.h, Options{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestFetchEmptyChannel(t *testing.T) {
	f, err := fetch(t, &channel{n: 0, perPage: 20}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Items) != 0 {
		t.Errorf("got %d items from an empty channel", len(f.Items))
	}
}

func TestFetchRejectsNonChannel(t *testing.T) {
	_, err := Fetch(context.Background(), "https://t.me/+invite", Options{})
	if err == nil {
		t.Error("Fetch of an invite link succeeded")
	}
}
