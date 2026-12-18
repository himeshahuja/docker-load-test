package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

// weightedURL is one candidate URL for a request spec, picked at random in
// proportion to weight.
type weightedURL struct {
	url    string
	weight float64
}

// requestSpec describes the HTTP request a target or flow step sends. When
// there is more than one entry in urls, one is picked at random (weighted)
// on every hit.
type requestSpec struct {
	method       string
	urls         []weightedURL
	totalWeight  float64
	headers      map[string]string
	body         []byte
	expectStatus []int
}

func (s requestSpec) pickURL() string {
	if len(s.urls) == 1 {
		return s.urls[0].url
	}
	r := rand.Float64() * s.totalWeight
	for _, u := range s.urls {
		if r < u.weight {
			return u.url
		}
		r -= u.weight
	}
	return s.urls[len(s.urls)-1].url
}

func (s requestSpec) describeURLs() string {
	if len(s.urls) == 1 {
		return s.urls[0].url
	}
	return fmt.Sprintf("%d weighted URLs", len(s.urls))
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// result is the outcome of a single HTTP call.
type result struct {
	status       int
	latency      time.Duration
	err          error
	bytesLen     int64
	assertFailed bool
}

// newTransport builds each client's transport. The WebAssembly build swaps
// it for an in-page simulated server, so the rest of the engine runs as is.
var newTransport = func(insecure bool, concurrency int) http.RoundTripper {
	return &http.Transport{
		MaxIdleConns:        concurrency * 2,
		MaxIdleConnsPerHost: concurrency * 2,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: insecure},
	}
}

func newClient(insecure bool, timeout time.Duration, concurrency int) *http.Client {
	return &http.Client{
		Transport: newTransport(insecure, concurrency),
		Timeout:   timeout,
	}
}

func doRequest(ctx context.Context, client *http.Client, spec requestSpec) result {
	var bodyReader io.Reader
	if len(spec.body) > 0 {
		bodyReader = strings.NewReader(string(spec.body))
	}

	req, err := http.NewRequestWithContext(ctx, spec.method, spec.pickURL(), bodyReader)
	if err != nil {
		return result{err: err}
	}
	for k, v := range spec.headers {
		req.Header.Set(k, v)
	}

	reqStart := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return result{latency: time.Since(reqStart), err: err}
	}
	defer resp.Body.Close()

	n, _ := io.Copy(io.Discard, resp.Body)
	latency := time.Since(reqStart)

	res := result{status: resp.StatusCode, latency: latency, bytesLen: n}
	if len(spec.expectStatus) > 0 && !containsInt(spec.expectStatus, res.status) {
		res.assertFailed = true
	}
	return res
}
