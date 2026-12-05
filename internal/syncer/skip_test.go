package syncer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/isdg/hr/internal/config"
)

const eridPattern = `(?i)(^|[^\pL\pN_])erid\b\s*[:=]?\s*\w{6,}`

func TestRunSkip(t *testing.T) {
	ch := &fakeChannel{adEvery: 10}
	srv := httptest.NewServer(ch)
	defer srv.Close()
	v := newVault(t)
	cfg := &config.Config{
		Feeds:    []config.Feed{{Name: "chan", URL: "https://t.me/s/chan"}},
		Settings: config.Settings{Skip: []string{eridPattern}},
	}
	opts := Options{Vault: v, Config: cfg,
		Client: &http.Client{Transport: asTelegram{srv}}}
	ch.n.Store(30)

	res, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	fr := res.Feeds[0]
	if fr.Err != nil || fr.New != 27 || len(fr.Skipped) != 3 {
		t.Fatalf("new %d skipped %q err %v, want 27 and 3 markers",
			fr.New, fr.Skipped, fr.Err)
	}
	if got := len(res.Written()); got != 30 {
		t.Errorf("Written has %d paths, want 27 articles + 3 markers", got)
	}
	data, err := os.ReadFile(fr.Skipped[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `reason = "skip: (?i)`) {
		t.Errorf("marker lacks the reason:\n%s", data)
	}
	if subject, _, _ := strings.Cut(res.CommitMessage(0), "\n"); !strings.
		HasPrefix(subject, "sync: 27 new: ") {
		t.Errorf("subject %q", subject)
	}

	// The newest page ends in post 30, a tombstoned ad: nothing to read.
	ch.served.Store(0)
	res, err = Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if fr := res.Feeds[0]; fr.New != 0 || len(fr.Skipped) != 0 ||
		ch.served.Load() != 1 {
		t.Errorf("resync: new %d skipped %d pages %d, want 0, 0, 1",
			fr.New, len(fr.Skipped), ch.served.Load())
	}
}

func TestRunSkipBadPattern(t *testing.T) {
	cfg := &config.Config{Settings: config.Settings{Skip: []string{"(x"}}}
	_, err := Run(context.Background(), Options{Vault: newVault(t),
		Config: cfg})
	if err == nil || !strings.Contains(err.Error(), `"(x"`) {
		t.Errorf("err = %v, want one naming the bad pattern", err)
	}
}
