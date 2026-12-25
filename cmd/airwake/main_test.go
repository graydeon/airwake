package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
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

// operators/update must leave the good list alone when the source is wrong.
func TestOperatorsUpdateKeepsGoodList(t *testing.T) {
	script, err := os.ReadFile("../../operators/update")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	list := filepath.Join(dir, "cmd/airwake/operators.txt")
	os.MkdirAll(filepath.Dir(list), 0o777)
	os.MkdirAll(filepath.Join(dir, "operators"), 0o777)
	os.WriteFile(filepath.Join(dir, "operators/update"), script, 0o777)
	os.WriteFile(filepath.Join(dir, "short.csv"), []byte("ICAO,Reg,Op,T,T2,CMPG\nae0001,x,USAF,a,b,Mil\n"), 0o666)
	os.WriteFile(list, []byte("good\n"), 0o666)
	if err := exec.Command("sh", filepath.Join(dir, "operators/update"), filepath.Join(dir, "short.csv")).Run(); err == nil {
		t.Error("a source with one aircraft was accepted")
	}
	if got, _ := os.ReadFile(list); string(got) != "good\n" {
		t.Errorf("the list was overwritten: %q", got)
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// An answer that could not be written must not end in status 0: an empty file
// would read as "nothing found".
func TestAnswerNotWritten(t *testing.T) {
	serveDays(t, map[string][2]string{"2026-09-10": {"aircraft=7", "2026-09-10T14Z N52E010 gps-low 2 30 706064,706132\n"}})
	day, err := os.ReadFile("../../internal/trace/testdata/day.tar")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{"find 2026-09-10", "places 2026-09-10", "look 2026-09-10T14 N52E010", "guide", "health", "day " + t.TempDir()} {
		var log bytes.Buffer
		if code := run(strings.Fields(args), bytes.NewReader(day), fullDisk{}, &log); code != 1 || !strings.Contains(log.String(), "no space left") {
			t.Errorf("%s: status %d, log %q", args, code, log.String())
		}
	}
}
