package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoRequestSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("X-Test"); got != "yes" {
			t.Errorf("header X-Test = %q, want yes", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "payload" {
			t.Errorf("body = %q, want payload", body)
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	spec := requestSpec{
		method:  http.MethodPost,
		urls:    []weightedURL{{url: srv.URL, weight: 1}},
		headers: map[string]string{"X-Test": "yes"},
		body:    []byte("payload"),
	}

	res := doRequest(context.Background(), srv.Client(), spec)
	if res.err != nil {
		t.Fatalf("unexpected error: %v", res.err)
	}
	if res.status != http.StatusCreated {
		t.Errorf("status = %d, want 201", res.status)
	}
	if res.bytesLen != 2 {
		t.Errorf("bytesLen = %d, want 2", res.bytesLen)
	}
	if res.assertFailed {
		t.Error("assertFailed = true, want false (no expect_status set)")
	}
}

func TestDoRequestAssertionFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	spec := requestSpec{
		method:       http.MethodGet,
		urls:         []weightedURL{{url: srv.URL, weight: 1}},
		expectStatus: []int{201, 202},
	}

	res := doRequest(context.Background(), srv.Client(), spec)
	if res.err != nil {
		t.Fatalf("unexpected error: %v", res.err)
	}
	if !res.assertFailed {
		t.Error("assertFailed = false, want true (200 not in expect_status)")
	}
}

func TestDoRequestExpectStatusMatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	spec := requestSpec{
		method:       http.MethodGet,
		urls:         []weightedURL{{url: srv.URL, weight: 1}},
		expectStatus: []int{200},
	}

	res := doRequest(context.Background(), srv.Client(), spec)
	if res.assertFailed {
		t.Error("assertFailed = true, want false (200 is in expect_status)")
	}
}

func TestDoRequestTransportError(t *testing.T) {
	spec := requestSpec{
		method: http.MethodGet,
		urls:   []weightedURL{{url: "http://127.0.0.1:0/unreachable", weight: 1}},
	}
	res := doRequest(context.Background(), http.DefaultClient, spec)
	if res.err == nil {
		t.Fatal("expected a transport error")
	}
}

func TestPickURLWeighting(t *testing.T) {
	spec := requestSpec{
		urls: []weightedURL{
			{url: "only", weight: 1},
		},
	}
	for i := 0; i < 10; i++ {
		if got := spec.pickURL(); got != "only" {
			t.Fatalf("pickURL() = %q, want %q", got, "only")
		}
	}

	weighted := requestSpec{
		urls: []weightedURL{
			{url: "a", weight: 1},
			{url: "b", weight: 1},
		},
		totalWeight: 2,
	}
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		seen[weighted.pickURL()] = true
	}
	if !seen["a"] || !seen["b"] {
		t.Errorf("pickURL() over 200 draws only produced %v, want both a and b", seen)
	}
}

func TestContainsInt(t *testing.T) {
	if !containsInt([]int{200, 301}, 301) {
		t.Error("expected 301 to be found")
	}
	if containsInt([]int{200, 301}, 404) {
		t.Error("expected 404 to not be found")
	}
	if containsInt(nil, 200) {
		t.Error("expected nil list to contain nothing")
	}
}
