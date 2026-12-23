package main

import (
	"bytes"
	"os"
	"testing"
)

func TestHealth(t *testing.T) {
	day, err := os.ReadFile("../../internal/trace/testdata/day.tar")
	if err != nil {
		t.Fatal(err)
	}
	var out, log bytes.Buffer
	if err := health(bytes.NewReader(day), &out, &log); err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-21 aircraft=5 points=192 detail=50 bad=0\n"; out.String() != want || log.Len() != 0 {
		t.Errorf("got %q, log %q", out.String(), log.String())
	}
	out.Reset()
	if err := health(bytes.NewReader(day[:len(day)/2]), &out, &log); err == nil || out.Len() != 0 {
		t.Errorf("cut-off day: err %v, printed %q", err, out.String())
	}
}
