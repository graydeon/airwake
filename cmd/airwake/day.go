package main

// The engine: what the days workflow runs. days/engine takes its id from this
// file and internal/, so a change here redoes every published day.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/graydeon/airwake/internal/flight"
	"github.com/graydeon/airwake/internal/gps"
	"github.com/graydeon/airwake/internal/trace"
)

func health(in io.Reader, out, log io.Writer) error {
	_, line, err := read(in, log, nil)
	if err == nil {
		fmt.Fprintln(out, line)
	}
	return err
}

func day(in io.Reader, out, log io.Writer, dir string) error {
	var d gps.Day
	var fl flight.Day
	date, line, err := read(in, log, func(a *trace.Aircraft) { d.Add(a); fl.Add(a) })
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	if err := d.Write(dir, date); err != nil {
		return err
	}
	if err := fl.Write(dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "health.txt"), []byte(line+"\n"), 0o666); err != nil {
		return err
	}
	fmt.Fprintln(out, line)
	return nil
}

// read streams a whole day through fn and returns its date and health line. It
// gives neither unless the day was read to the end, so a cut-off download
// cannot pass for a quiet day.
func read(in io.Reader, log io.Writer, fn func(*trace.Aircraft)) (date, line string, err error) {
	st, err := trace.Read(in, runtime.GOMAXPROCS(0), fn)
	for _, b := range st.Bad {
		fmt.Fprintln(log, "bad file:", b)
	}
	counts := fmt.Sprintf("aircraft=%d points=%d detail=%d bad=%d", st.Aircraft, st.Points, st.Detail, len(st.Bad))
	if err != nil {
		return "", "", fmt.Errorf("%w (read before that: %s)", err, counts)
	}
	if len(st.Starts) != 1 {
		return "", "", fmt.Errorf("want one day in the tar, found %d (%s)", len(st.Starts), counts)
	}
	for start := range st.Starts {
		date = time.Unix(int64(start), 0).UTC().Format(time.DateOnly)
	}
	return date, date + " " + counts, nil
}
