package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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

func TestDay(t *testing.T) {
	tar, err := os.ReadFile("../../internal/gps/testdata/day.tar")
	if err != nil {
		t.Fatal(err)
	}
	var out, log bytes.Buffer
	dir := filepath.Join(t.TempDir(), "new")
	if err := day(bytes.NewReader(tar[:len(tar)/2]), &out, &log, dir); err == nil || out.Len() != 0 {
		t.Errorf("cut-off day: err %v, printed %q", err, out.String())
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("cut-off day left files")
	}
	if err := day(bytes.NewReader(tar), &out, &log, dir); err != nil {
		t.Fatal(err)
	}
	health, err := os.ReadFile(filepath.Join(dir, "health.txt"))
	if want := "2026-12-21 aircraft=7 points=2217 detail=556 bad=0\n"; err != nil || out.String() != want || string(health) != want {
		t.Errorf("printed %q, health.txt %q, %v", out.String(), health, err)
	}
	for _, name := range []string{"findings.txt", "evidence.txt", "cells.txt", "flights.txt"} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The guide must name every command and signal the program takes.
func TestGuide(t *testing.T) {
	for _, w := range []string{"airwake places", "airwake find", "airwake look", "airwake orbits", "airwake circled", "airwake day", "gps-lost", "gps-low", "gps-false", "AIRWAKE_DAYS"} {
		if !strings.Contains(guide, w) {
			t.Errorf("guide does not mention %q", w)
		}
	}
}

func TestWantsHelp(t *testing.T) {
	for args, want := range map[string]bool{"--help": true, "help": true, "find --help": true, "find -h": true, "": false, "find 2026": false, "day help": false} {
		if got := wantsHelp(strings.Fields(args)); got != want {
			t.Errorf("%q: %v, want %v", args, got, want)
		}
	}
}
