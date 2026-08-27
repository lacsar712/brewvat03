package brew

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// slowHandler holds the response open until the release channel fires. It
// never returns on its own, so a request that ignores context cancellation
// would block until client.Timeout (3s).
func slowHandler(release <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.WriteHeader(http.StatusOK)
	})
}

// TestPostOutbound_HonorsContextCancellation reproduces entry 788: the tank-temp
// and CIP-circuit outbound HTTP call must return as soon as the request context
// is cancelled, not stall until the read timeout. Before binding ctx to the
// request (http.NewRequest vs http.NewRequestWithContext), cancellation was
// ignored and the call dragged on to the 3s client timeout.
func TestPostOutbound_HonorsContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(slowHandler(release))
	// t.Cleanup runs in LIFO order: register the server close first so that
	// close(release) runs before it, draining any handler blocked on release.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel almost immediately, long before client.Timeout (3s) fires.
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := PostOutbound(ctx, srv.URL, []byte("brew"))
	elapsed := time.Since(start)

	if err == nil {
		t.Fatalf("PostOutbound: want error from cancelled context, got nil")
	}
	// The returned error wraps the underlying transport error (context
	// canceled) as retryable, matching the existing outbound error shape.
	if !IsRetryable(err) && !errors.Is(err, context.Canceled) {
		t.Fatalf("PostOutbound error shape: want retryable/context.Canceled, got %v", err)
	}
	if elapsed >= 1*time.Second {
		t.Fatalf("PostOutbound ignored context cancellation: elapsed=%v (>=1s, near read timeout)", elapsed)
	}
}

// TestPostOutbound_Success is the happy-path guard so the ctx binding does not
// break a normal 2xx dispatch.
func TestPostOutbound_Success(t *testing.T) {
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method: want POST, got %s", r.Method)
		}
		if got := r.Header.Get("X-brewvat-Entity"); got != "Brew" {
			t.Errorf("X-brewvat-Entity: want Brew, got %q", got)
		}
		got.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	if err := PostOutbound(context.Background(), srv.URL, []byte("ok")); err != nil {
		t.Fatalf("PostOutbound: want nil, got %v", err)
	}
	if got.Load() != 1 {
		t.Fatalf("server hit count: want 1, got %d", got.Load())
	}
}
