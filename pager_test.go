package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestOptionChangeClearsETag(t *testing.T) {
	var lastRequestHeader http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastRequestHeader = r.Header
		w.Header().Set("ETag", `"hash123"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	pager := NewPager(server.Client())

	// 1. First request with page=1&limit=10
	req1, err := http.NewRequest("GET", server.URL+"?page=1&limit=10", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	resp1, err := pager.Do(req1)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	resp1.Body.Close()

	// 2. Second request with modified options: page=1&limit=20
	req2, err := http.NewRequest("GET", server.URL+"?page=1&limit=20", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	resp2, err := pager.Do(req2)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	resp2.Body.Close()

	// Verify that the second request did not include If-None-Match
	if lastRequestHeader.Get("If-None-Match") != "" {
		t.Errorf("Expected If-None-Match header to be empty, got %q", lastRequestHeader.Get("If-None-Match"))
	}
}

func TestUnchangedOptionsRetainsETag(t *testing.T) {
	var lastRequestHeader http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastRequestHeader = r.Header
		w.Header().Set("ETag", `"hash123"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	pager := NewPager(server.Client())

	// 1. First request with page=1&limit=10
	req1, err := http.NewRequest("GET", server.URL+"?page=1&limit=10", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	resp1, err := pager.Do(req1)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	resp1.Body.Close()

	// 2. Second request with same options: page=1&limit=10
	req2, err := http.NewRequest("GET", server.URL+"?page=1&limit=10", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	resp2, err := pager.Do(req2)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	resp2.Body.Close()

	// Verify that the second request included If-None-Match: "hash123"
	if lastRequestHeader.Get("If-None-Match") != `"hash123"` {
		t.Errorf("Expected If-None-Match header to be %q, got %q", `"hash123"`, lastRequestHeader.Get("If-None-Match"))
	}
}

func TestIntegration304Avoidance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ifNoneMatch := r.Header.Get("If-None-Match")
		limit := r.URL.Query().Get("limit")

		if limit == "10" {
			if ifNoneMatch == `"hash123"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"hash123"`)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("data-10"))
		} else if limit == "20" {
			if ifNoneMatch == `"hash123"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"hash456"`)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("data-20"))
		}
	}))
	defer server.Close()

	pager := NewPager(server.Client())

	// 1. Fetch page=1&limit=10
	req1, _ := http.NewRequest("GET", server.URL+"?page=1&limit=10", nil)
	resp1, err := pager.Do(req1)
	if err != nil {
		t.Fatalf("Request 1 failed: %v", err)
	}
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp1.StatusCode)
	}

	// 2. Fetch page=1&limit=20 (options changed)
	req2, _ := http.NewRequest("GET", server.URL+"?page=1&limit=20", nil)
	resp2, err := pager.Do(req2)
	if err != nil {
		t.Fatalf("Request 2 failed: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 (avoided 304), got %d", resp2.StatusCode)
	}
}

func TestPagerThreadSafety(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"hash123"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	pager := NewPager(server.Client())

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(val int) {
			defer wg.Done()
			req, _ := http.NewRequest("GET", server.URL+"?val=%d", nil)
			resp, err := pager.Do(req)
			if err == nil {
				resp.Body.Close()
			}
		}(i)
	}
	wg.Wait()
}
