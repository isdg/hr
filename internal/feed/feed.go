// Package feed wraps gofeed with conditional-GET caching, and reads a
// t.me channel link through package telegram.
package feed

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/isdg/hr/internal/telegram"
)

type Result struct {
	NotModified  bool
	ETag         string
	LastModified string
	Feed         *gofeed.Feed
}

type Options struct {
	UserAgent    string
	ETag         string
	LastModified string

	// Client makes the requests; nil means one with a 30s timeout.
	Client *http.Client

	// Known reports whether the vault already holds an item. A source
	// that pages back through history, a Telegram channel, stops at the
	// first page holding a known item; nil reads the whole history.
	Known func(*gofeed.Item) bool

	// Max, when positive, bounds how many items a paging source reads.
	Max int
}

func Fetch(
	ctx context.Context, url string, opts Options,
) (*Result, error) {
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if telegram.Matches(url) {
		f, err := telegram.Fetch(ctx, url, telegram.Options{
			Client: client, UserAgent: opts.UserAgent, Known: opts.Known,
			Max: opts.Max,
		})
		if err != nil {
			return nil, err
		}
		return &Result{Feed: f}, nil
	}

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	if opts.UserAgent != "" {
		req.Header.Set("User-Agent", opts.UserAgent)
	}
	if opts.ETag != "" {
		req.Header.Set("If-None-Match", opts.ETag)
	}
	if opts.LastModified != "" {
		req.Header.Set("If-Modified-Since", opts.LastModified)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return &Result{NotModified: true}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	parsed, err := gofeed.NewParser().ParseString(string(body))
	if err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}

	return &Result{
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		Feed:         parsed,
	}, nil
}
