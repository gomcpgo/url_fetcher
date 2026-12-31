package fetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gomcpgo/url_fetcher/pkg/config"
	"github.com/gomcpgo/url_fetcher/pkg/types"
)

// checkFetchEndsWithContext fetches a page that does not answer, cancels the
// fetch and checks that it ends soon after.
func checkFetchEndsWithContext(t *testing.T, engine string, status int) {
	t.Helper()
	asked := make(chan struct{}, 10)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	f := NewFetcher(&config.Config{ChromePoolSize: 1, Timeout: 20 * time.Second})
	defer f.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, err := f.Fetch(ctx, &types.FetchRequest{URL: server.URL, Engine: engine})
		ended <- err
	}()

	select {
	case <-asked:
	case <-time.After(15 * time.Second):
		t.Fatal("the page was not asked for")
	}
	cancel()
	start := time.Now()
	select {
	case err := <-ended:
		if err == nil {
			t.Error("the cancelled fetch gave no error")
		}
		if took := time.Since(start); took > 900*time.Millisecond {
			t.Errorf("the fetch ended %s after the cancel", took)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the fetch went on after the cancel")
	}
}

func TestHTTPFetchEndsWhenCancelled(t *testing.T) {
	checkFetchEndsWithContext(t, types.EngineHTTP, 0)
}

// A server error is tried again after a pause of a second.
func TestHTTPFetchEndsWhenCancelledBetweenTries(t *testing.T) {
	checkFetchEndsWithContext(t, types.EngineHTTP, http.StatusInternalServerError)
}

func TestChromeFetchEndsWhenCancelled(t *testing.T) {
	requireChrome(t)
	useTempRoot(t)
	checkFetchEndsWithContext(t, types.EngineChrome, 0)
}

func TestPoolStopsWaitingWhenCancelled(t *testing.T) {
	pool := newBrowserPool(1, 0)
	defer pool.Close()
	pool.slots <- struct{}{} // the only browser is in use

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pool.acquire(ctx); err != context.Canceled {
		t.Errorf("acquire returned %v, want context.Canceled", err)
	}
	<-pool.slots
}
