package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
