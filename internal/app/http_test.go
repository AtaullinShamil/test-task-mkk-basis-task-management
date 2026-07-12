package app

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shamil/test-task-mkk-basis-task-management/internal/auth"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/config"
)

func TestEndpointMiddleware(t *testing.T) {
	cfg := config.Default()
	cfg.RateLimitPerMinute = 1
	api := New(cfg, nil, nil)
	okHandler := api.endpoint("test", false, map[string]apiHandler{
		http.MethodGet: func(w http.ResponseWriter, _ *http.Request) error {
			return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		},
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	recorder := httptest.NewRecorder()
	okHandler(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	okHandler(recorder, request)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit status=%d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	okHandler(recorder, httptest.NewRequest(http.MethodPost, "/", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method status=%d", recorder.Code)
	}
}

func TestEndpointErrorsAndAuthentication(t *testing.T) {
	cfg := config.Default()
	api := New(cfg, nil, nil)

	for _, tc := range []struct {
		name    string
		handler apiHandler
		status  int
	}{
		{"api error", func(http.ResponseWriter, *http.Request) error { return NewAPIError(http.StatusTeapot, "teapot") }, http.StatusTeapot},
		{"internal error", func(http.ResponseWriter, *http.Request) error { return errors.New("failure") }, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := api.endpoint(tc.name, false, map[string]apiHandler{http.MethodGet: tc.handler})
			recorder := httptest.NewRecorder()
			handler(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
			if recorder.Code != tc.status {
				t.Fatalf("status=%d", recorder.Code)
			}
		})
	}

	protected := api.endpoint("protected", true, map[string]apiHandler{
		http.MethodGet: func(w http.ResponseWriter, r *http.Request) error {
			return writeJSON(w, http.StatusOK, map[string]int64{"user_id": currentUserID(r)})
		},
	})
	recorder := httptest.NewRecorder()
	protected(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status=%d", recorder.Code)
	}

	token, err := auth.SignToken(cfg.JWTSecret, 7, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder = httptest.NewRecorder()
	protected(recorder, request)
	if recorder.Code != http.StatusOK || !bytes.Contains(recorder.Body.Bytes(), []byte(`"user_id":7`)) {
		t.Fatalf("response=%d %s", recorder.Code, recorder.Body.String())
	}
}

func TestHTTPHelpers(t *testing.T) {
	var payload struct {
		Name string `json:"name"`
	}
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"name":"team"}`))
	if err := readJSON(request, &payload); err != nil || payload.Name != "team" {
		t.Fatalf("payload=%+v err=%v", payload, err)
	}
	for _, body := range []string{`{"unknown":1}`, `{"name":"a"}{"name":"b"}`, ``} {
		if err := readJSON(httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body)), &payload); err == nil {
			t.Fatalf("body %q must fail", body)
		}
	}

	err := NewAPIError(http.StatusBadRequest, "bad")
	if err.Error() != "bad" {
		t.Fatalf("error=%s", err)
	}

	recorder := httptest.NewRecorder()
	w := &statusWriter{ResponseWriter: recorder, status: http.StatusOK}
	w.WriteHeader(http.StatusCreated)
	w.WriteHeader(http.StatusNoContent)
	if recorder.Code != http.StatusCreated || w.status != http.StatusCreated {
		t.Fatalf("status=%d", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("X-Forwarded-For", "10.0.0.1, 10.0.0.2")
	if got := clientIP(request); got != "10.0.0.1" {
		t.Fatalf("forwarded ip=%s", got)
	}
	request.Header.Del("X-Forwarded-For")
	request.RemoteAddr = "localhost"
	if got := clientIP(request); got != "localhost" {
		t.Fatalf("remote ip=%s", got)
	}

	request = request.WithContext(context.WithValue(request.Context(), userIDKey, int64(9)))
	if currentUserID(request) != 9 {
		t.Fatal("context user id mismatch")
	}
}
