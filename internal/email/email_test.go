package email

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientSendInvite(t *testing.T) {
	var called bool
	client := NewClient("http://email.local/send")
	client.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("request=%s content-type=%s", r.Method, r.Header.Get("Content-Type"))
		}
		return response(http.StatusAccepted), nil
	})}
	if err := client.SendInvite(context.Background(), "user@example.com", 10); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("email service was not called")
	}
}

func TestClientErrorsAndDisabledMode(t *testing.T) {
	if err := NewClient("").SendInvite(context.Background(), "user@example.com", 1); err != nil {
		t.Fatal(err)
	}

	client := NewClient("http://email.local/send")
	client.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusInternalServerError), nil
	})}
	if err := client.SendInvite(context.Background(), "user@example.com", 1); err == nil {
		t.Fatal("non-2xx response must fail")
	}

	client = NewClient("://bad-url")
	if err := client.SendInvite(context.Background(), "user@example.com", 1); err == nil {
		t.Fatal("invalid URL must fail")
	}
}

func TestCircuitBreaker(t *testing.T) {
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	breaker := NewCircuitBreaker(2, time.Minute)
	breaker.now = func() time.Time { return now }
	failure := errors.New("failure")
	for range 2 {
		if err := breaker.Do(context.Background(), func(context.Context) error { return failure }); !errors.Is(err, failure) {
			t.Fatalf("failure=%v", err)
		}
	}
	if err := breaker.Do(context.Background(), func(context.Context) error { return nil }); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("open breaker error=%v", err)
	}

	now = now.Add(time.Minute)
	if err := breaker.Do(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("breaker must recover: %v", err)
	}
	if breaker.failures != 0 || !breaker.openUntil.IsZero() {
		t.Fatalf("breaker was not reset: %+v", breaker)
	}
}

func TestCircuitBreakerDefaultThreshold(t *testing.T) {
	if breaker := NewCircuitBreaker(0, time.Second); breaker.threshold != 3 {
		t.Fatalf("threshold=%d", breaker.threshold)
	}
}

func TestMockHandler(t *testing.T) {
	recorder := httptest.NewRecorder()
	MockHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/send", nil))
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("post status=%d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	MockHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/send", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("get status=%d", recorder.Code)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func response(status int) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader("")),
		Header:     make(http.Header),
	}
}
