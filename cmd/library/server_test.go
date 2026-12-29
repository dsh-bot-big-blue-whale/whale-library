// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

//go:build !desktop

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestListenLoopbackRejectsPublicAddresses(t *testing.T) {
	listener, err := listenLoopback("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	for _, address := range []string{"0.0.0.0:0", "[::]:0"} {
		listener, err := listenLoopback(address)
		if err == nil {
			listener.Close()
			t.Fatalf("public address accepted: %s", address)
		}
	}
}

type blockingDownloadWriter struct {
	header  http.Header
	code    int
	started chan struct{}
	release chan struct{}
}

func (w *blockingDownloadWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}
func (w *blockingDownloadWriter) WriteHeader(code int) { w.code = code }
func (w *blockingDownloadWriter) Write(p []byte) (int, error) {
	if w.code == http.StatusServiceUnavailable {
		return len(p), nil
	}
	w.started <- struct{}{}
	<-w.release
	return len(p), nil
}

func TestSlowDownloadsCannotStarveOtherRoutes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.pdf")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := limitConcurrency(testServer(t, &stubCatalog{path: path}), 8)
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	finished := make(chan struct{}, 2)
	for range 2 {
		go func() {
			h.ServeHTTP(&blockingDownloadWriter{started: started, release: release}, func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/api/file?id=0123456789abcdef01234567", nil)
				r.Host = "127.0.0.1:16882"
				return r
			}())
			finished <- struct{}{}
		}()
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("download did not start")
		}
	}
	extraDone := make(chan int, 6)
	for range 6 {
		go func() {
			w := &blockingDownloadWriter{started: make(chan struct{}, 1), release: release}
			r := httptest.NewRequest(http.MethodGet, "/api/file?id=0123456789abcdef01234567", nil)
			r.Host = "127.0.0.1:16882"
			h.ServeHTTP(w, r)
			extraDone <- w.code
		}()
	}
	for range 6 {
		select {
		case code := <-extraDone:
			if code != http.StatusServiceUnavailable {
				close(release)
				t.Fatalf("excess download status = %d, want 503", code)
			}
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("excess downloads occupied the global request queue")
		}
	}
	if w := request(t, h, http.MethodGet, "/api/health"); w.Code != 200 {
		t.Fatalf("health starved by downloads: %d", w.Code)
	}
	close(release)
	for range 2 {
		<-finished
	}
}

func TestConcurrencyLimitIsCancellable(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 2)
	handler := limitConcurrency(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
	}), 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		}()
	}
	for i := 0; i < 2; i++ {
		<-entered
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	request := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestTimeout {
		t.Fatalf("status = %d", recorder.Code)
	}
	close(release)
	wg.Wait()
}
