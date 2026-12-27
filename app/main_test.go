package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthyReleaseReturns200(t *testing.T) {
	pub, _ := newHandlers(config{})
	for range 20 {
		if rec := get(pub, "/work"); rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	}
}

func TestBrokenReleaseIsCountedAs500(t *testing.T) {
	pub, in := newHandlers(config{errorRate: 1})
	if rec := get(pub, "/work"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", rec.Code)
	}
	want := `http_request_duration_seconds_count{code="500"} 1`
	if body := get(in, "/metrics").Body.String(); !strings.Contains(body, want) {
		t.Fatalf("metrics do not contain %s", want)
	}
}

func TestSlowReleaseMissesTheLatencyBucket(t *testing.T) {
	pub, in := newHandlers(config{extraLatency: 310 * time.Millisecond})
	get(pub, "/work")
	want := `http_request_duration_seconds_bucket{code="200",le="0.3"} 0`
	if body := get(in, "/metrics").Body.String(); !strings.Contains(body, want) {
		t.Fatalf("metrics do not contain %s", want)
	}
}

func TestLoadConfigRejectsBadValues(t *testing.T) {
	for _, env := range []map[string]string{
		{"ERROR_RATE": "1.5"}, {"ERROR_RATE": "-1"}, {"ERROR_RATE": "NaN"}, {"ERROR_RATE": "x"},
		{"EXTRA_LATENCY": "-1s"}, {"EXTRA_LATENCY": "300"},
	} {
		if _, err := loadConfig(func(k string) string { return env[k] }); err == nil {
			t.Errorf("%v was accepted", env)
		}
	}
}
