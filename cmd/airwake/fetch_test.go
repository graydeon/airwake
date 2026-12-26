package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Some connections to GitHub crawl while a new one is fast. A crawling
// download must be given up and tried again on a new connection.
func TestFetchLeavesCrawlingConnection(t *testing.T) {
	want := bytes.Repeat([]byte("airwake\n"), 1<<18) // 2 MB
	crawling := ""
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if crawling == "" {
			crawling = r.RemoteAddr
		}
		if r.RemoteAddr != crawling {
			w.Write(want)
			return
		}
		for i := 0; i < len(want) && r.Context().Err() == nil; i += 100 {
			w.Write(want[i : i+100])
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}))
	srv.EnableHTTP2 = true // as GitHub: tries share a connection unless it is closed
	srv.StartTLS()
	defer srv.Close()
	oldClient, oldHurry := http.DefaultClient, hurry
	http.DefaultClient, hurry = srv.Client(), 300*time.Millisecond
	defer func() { http.DefaultClient, hurry = oldClient, oldHurry }()

	to := filepath.Join(t.TempDir(), "day")
	done := make(chan error, 1)
	go func() { done <- (&store{url: srv.URL, log: io.Discard}).fetch("day", to) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still on the crawling connection after 10 s")
	}
	if got, _ := os.ReadFile(to); !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
}

// A slow line is not a fault: the last try takes any speed.
func TestFetchOnSlowLine(t *testing.T) {
	want := bytes.Repeat([]byte("x"), 1000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i < len(want) && r.Context().Err() == nil; i += 100 {
			w.Write(want[i : i+100])
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer srv.Close()
	old := hurry
	hurry = 200 * time.Millisecond
	defer func() { hurry = old }()
	to := filepath.Join(t.TempDir(), "day")
	if err := (&store{url: srv.URL, log: io.Discard}).fetch("day", to); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(to); !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
}

// tryServer answers try n (from 1) with fn and gives a store that asks it.
func tryServer(t *testing.T, fn func(n int, w http.ResponseWriter, r *http.Request)) *store {
	t.Helper()
	var mu sync.Mutex
	tries := 0
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tries++
		n := tries
		mu.Unlock()
		fn(n, w, r)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	client, h, p := http.DefaultClient, hurry, patience
	http.DefaultClient, hurry, patience = srv.Client(), 50*time.Millisecond, 500*time.Millisecond
	t.Cleanup(func() {
		srv.Close()
		http.DefaultClient, hurry, patience = client, h, p
	})
	return &store{url: srv.URL, log: io.Discard}
}

// On a slow line the hurried tries are always lost, so a dropped connection
// after them must not be the end. Every try starts at the first byte: here the
// file on the server differs each time, and one whole version must arrive.
func TestFetchDropOnSlowLine(t *testing.T) {
	// Drop the first two tries that get this far. Counting requests instead
	// fails on a busy machine, where a hurried try may never reach the server.
	var drops atomic.Int32
	s := tryServer(t, func(n int, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		for i := 0; i < 10 && r.Context().Err() == nil; i++ {
			if i == 8 && drops.Add(1) <= 2 {
				panic(http.ErrAbortHandler)
			}
			w.Write(bytes.Repeat([]byte{byte('0' + n)}, 100))
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	})
	to := filepath.Join(t.TempDir(), "day")
	if err := s.fetch("day", to); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(to)
	if len(got) != 1000 || !bytes.Equal(got, bytes.Repeat(got[:1], 1000)) {
		t.Fatalf("got %d bytes: %.20q...", len(got), got)
	}
}

// A crawl belongs to the connection, so no two tries may share one, even when
// something else still keeps it busy.
func TestFetchNewConnectionEachTry(t *testing.T) {
	seen := map[string]bool{}
	busy := make(chan bool)
	s := tryServer(t, func(n int, w http.ResponseWriter, r *http.Request) {
		if n == 1 {
			w.(http.Flusher).Flush()
			<-busy
			return
		}
		if n > 2 && seen[r.RemoteAddr] {
			t.Errorf("try %d went down a connection already given up", n-1)
		}
		seen[r.RemoteAddr] = true
		if n < 4 {
			<-r.Context().Done()
			return
		}
		w.Write([]byte("day"))
	})
	resp, err := http.Get(s.url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	defer close(busy)
	if err := s.fetch("day", filepath.Join(t.TempDir(), "day")); err != nil {
		t.Fatal(err)
	}
}

func TestFetchSaysItStalled(t *testing.T) {
	s := tryServer(t, func(n int, w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	patience = 50 * time.Millisecond
	err := s.fetch("day", filepath.Join(t.TempDir(), "day"))
	if err == nil || !strings.Contains(err.Error(), "no data for 50ms") {
		t.Fatalf("err %v", err)
	}
}

// Two airwakes may fetch the same file at once. Neither may touch what the
// other has written so far.
func TestFetchTwiceAtOnce(t *testing.T) {
	half := make(chan bool)
	s := tryServer(t, func(n int, w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte{byte('0' + n)}, 500))
		w.(http.Flusher).Flush()
		if n == 1 {
			half <- true
			<-half
		}
		w.Write(bytes.Repeat([]byte{byte('0' + n)}, 500))
	})
	hurry = 10 * time.Second
	dir := t.TempDir()
	to := filepath.Join(dir, "day")
	old := filepath.Join(dir, "day.killed.part")
	os.WriteFile(old, nil, 0o666)
	os.Chtimes(old, time.Time{}, time.Now().Add(-2*time.Hour))
	first := make(chan error)
	go func() { first <- s.fetch("day", to) }()
	<-half
	second := &store{url: s.url, log: io.Discard}
	if err := second.fetch("day", to); err != nil {
		t.Fatal(err)
	}
	half <- true
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(to); !bytes.Equal(got, bytes.Repeat([]byte("1"), 1000)) {
		t.Errorf("the first download was changed: %d bytes, %.10q...", len(got), got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}
