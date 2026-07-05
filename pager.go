package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"sort"
	"sync"
)

type Pager struct {
	mu              sync.Mutex
	client          *http.Client
	etagCache       map[string]string
	lastRequestHash string
}

func NewPager(client *http.Client) *Pager {
	if client == nil {
		client = http.DefaultClient
	}
	return &Pager{
		client:    client,
		etagCache: make(map[string]string),
	}
}

func computeRequestHash(req *http.Request) (string, error) {
	h := sha256.New()
	// 1. Method
	h.Write([]byte(req.Method))
	h.Write([]byte{0})

	// 2. URL Path and Query
	if req.URL != nil {
		h.Write([]byte(req.URL.Path))
		h.Write([]byte{0})
		// Sort query parameters
		h.Write([]byte(req.URL.Query().Encode()))
		h.Write([]byte{0})
	}

	// 3. Headers (excluding If-None-Match)
	var headerKeys []string
	for k := range req.Header {
		if req.Header.Get(k) != "" && k != "If-None-Match" {
			headerKeys = append(headerKeys, k)
		}
	}
	sort.Strings(headerKeys)
	for _, k := range headerKeys {
		h.Write([]byte(k))
		h.Write([]byte(":"))
		h.Write([]byte(req.Header.Get(k)))
		h.Write([]byte{0})
	}

	// 4. Body
	if req.Body != nil {
		bodyBytes, err := io.ReadAll(req.Body)
		if err != nil {
			return "", err
		}
		h.Write(bodyBytes)
		// Restore body
		req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func (p *Pager) Do(req *http.Request) (*http.Response, error) {
	p.mu.Lock()
	hash, err := computeRequestHash(req)
	if err != nil {
		p.mu.Unlock()
		return nil, err
	}

	if p.lastRequestHash != "" && p.lastRequestHash != hash {
		delete(p.etagCache, p.lastRequestHash)
	}
	p.lastRequestHash = hash

	if etag, exists := p.etagCache[hash]; exists {
		req.Header.Set("If-None-Match", etag)
	} else {
		req.Header.Del("If-None-Match")
	}
	p.mu.Unlock()

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusOK {
		if etag := resp.Header.Get("ETag"); etag != "" {
			p.mu.Lock()
			p.etagCache[hash] = etag
			p.mu.Unlock()
		}
	}

	return resp, nil
}
