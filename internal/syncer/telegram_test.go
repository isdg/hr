package syncer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mmcdole/gofeed"

	"github.com/isdg/hr/internal/config"
	"github.com/isdg/hr/internal/tombstone"
)

// fakeChannel serves a t.me preview of posts 1..n, 20 to a page, and
// counts the pages it serves. Every adEvery-th post is a labelled ad,
// and the page for before=noPrev lacks its link to the older page.
type fakeChannel struct {
	n       atomic.Int32
	served  atomic.Int32
	adEvery int
	noPrev  int
}

func (c *fakeChannel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.served.Add(1)
	before := int(c.n.Load()) + 1
	if b := r.URL.Query().Get("before"); b != "" {
		before, _ = strconv.Atoi(b)
	}
	first := max(1, before-20)
	var b strings.Builder
	if first > 1 && before != c.noPrev {
		fmt.Fprintf(&b, `<link rel="prev" href="/s/chan?before=%d">`, first)
	}
	b.WriteString(`<div class="tgme_channel_info"></div>`)
	for i := first; i < before; i++ {
		ad := ""
		if c.adEvery > 0 && i%c.adEvery == 0 {
			ad = "<br>Реклама. ООО «Ромашка». erid: 2VtzqwXYZab"
		}
		fmt.Fprintf(&b, `<div class="tgme_widget_message_wrap">`+
			`<div class="tgme_widget_message" data-post="chan/%d">`+
			`<div class="tgme_widget_message_text js-message_text">`+
			`Запись %d%s</div><a class="tgme_widget_message_date">`+
			`<time datetime="2026-01-01T00:00:00+00:00"></time></a>`+
			`</div></div>`, i, i, ad)
	}
	_, _ = w.Write([]byte(b.String()))
}

// asTelegram sends every request to srv, as if srv were t.me.
type asTelegram struct{ srv *httptest.Server }

func (a asTelegram) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(a.srv.URL)
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(r)
}

func TestRunTelegram(t *testing.T) {
	ch := &fakeChannel{}
	srv := httptest.NewServer(ch)
	defer srv.Close()
	v := newVault(t)
	opts := Options{
		Vault: v,
		Config: &config.Config{Feeds: []config.Feed{
			{Name: "chan", URL: "https://t.me/s/chan"},
		}},
		Client: &http.Client{Transport: asTelegram{srv}},
	}
	run := func(n int, force bool) FeedResult {
		t.Helper()
		ch.n.Store(int32(n))
		ch.served.Store(0)
		opts.Force = force
		res, err := Run(context.Background(), opts)
		if err != nil {
			t.Fatal(err)
		}
		fr := res.Feeds[0]
		if fr.Err != nil {
			t.Fatal(fr.Err)
		}
		return fr
	}
	check := func(step string, fr FeedResult, wantNew, wantTotal int,
		wantPages int32) {
		t.Helper()
		if fr.New != wantNew || fr.Total != wantTotal {
			t.Errorf("%s: new %d total %d, want %d and %d",
				step, fr.New, fr.Total, wantNew, wantTotal)
		}
		if got := ch.served.Load(); got != wantPages {
			t.Errorf("%s: served %d pages, want %d", step, got, wantPages)
		}
	}

	check("first sync reads the whole channel", run(25, false), 25, 25, 2)
	newest := filepath.Join(v.FeedsDir(), "chan",
		"2026-01-01-zapis-25-"+idOf("https://t.me/chan/25")+".md")
	if _, err := tombstone.Delete(v, newest, ""); err != nil {
		t.Fatalf("delete %s: %v", newest, err)
	}

	// Pages 31..50 and 11..30: the second holds the deleted post 25.
	check("resync pages back to a known post", run(50, false), 25, 49, 2)
	check("--force reads every page", run(50, true), 0, 49, 3)
}

func idOf(guid string) string {
	return itemToArticle(&gofeed.Item{GUID: guid}, "", nil).ID()
}

func TestKnownIn(t *testing.T) {
	dir := t.TempDir()
	onDisk, deleted := "https://t.me/chan/1", "https://t.me/chan/2"
	name := "2026-01-01-x-" + idOf(onDisk) + ".md"
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	known := knownIn(dir, map[string]bool{idOf(deleted): true})
	for guid, want := range map[string]bool{
		onDisk: true, deleted: true, "https://t.me/chan/3": false,
	} {
		if got := known(&gofeed.Item{GUID: guid}); got != want {
			t.Errorf("known(%s) = %v, want %v", guid, got, want)
		}
	}
	if knownIn(filepath.Join(dir, "missing"), nil)(
		&gofeed.Item{GUID: onDisk}) {
		t.Error("a missing feed dir knows an item")
	}
}

func TestRunTelegramBackfill(t *testing.T) {
	ch := &fakeChannel{}
	srv := httptest.NewServer(ch)
	defer srv.Close()
	v := newVault(t)
	cfg := &config.Config{
		Feeds:    []config.Feed{{Name: "chan", URL: "https://t.me/s/chan"}},
		Settings: config.Settings{Backfill: 25},
	}
	opts := Options{Vault: v, Config: cfg,
		Client: &http.Client{Transport: asTelegram{srv}}}
	for _, step := range []struct {
		n, wantNew, wantTotal int
		wantPages             int32
	}{
		{50, 25, 25, 2}, // the newest 25 of 50
		{55, 5, 30, 1},  // only what is new
	} {
		ch.n.Store(int32(step.n))
		ch.served.Store(0)
		res, err := Run(context.Background(), opts)
		if err != nil {
			t.Fatal(err)
		}
		fr := res.Feeds[0]
		if fr.Err != nil || fr.New != step.wantNew ||
			fr.Total != step.wantTotal {
			t.Errorf("n=%d: new %d total %d err %v, want %d and %d",
				step.n, fr.New, fr.Total, fr.Err, step.wantNew, step.wantTotal)
		}
		if got := ch.served.Load(); got != step.wantPages {
			t.Errorf("n=%d: served %d pages, want %d",
				step.n, got, step.wantPages)
		}
	}
}

// t.me leaves the link to the older page off some pages; sync pages on
// from the oldest post shown, and stops at post 1 without asking for
// more.
func TestRunTelegramMissingPrev(t *testing.T) {
	ch := &fakeChannel{noPrev: 31}
	srv := httptest.NewServer(ch)
	defer srv.Close()
	ch.n.Store(50)
	res, err := Run(context.Background(), Options{
		Vault: newVault(t),
		Config: &config.Config{Feeds: []config.Feed{
			{Name: "chan", URL: "https://t.me/s/chan"},
		}},
		Client: &http.Client{Transport: asTelegram{srv}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if fr := res.Feeds[0]; fr.Err != nil || fr.New != 50 ||
		ch.served.Load() != 3 {
		t.Errorf("new %d err %v pages %d, want 50 posts in 3 pages",
			fr.New, fr.Err, ch.served.Load())
	}
}
