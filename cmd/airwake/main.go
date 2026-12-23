// Command airwake reads the open history of aircraft flights.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/graydeon/airwake/internal/gps"
	"github.com/graydeon/airwake/internal/trace"
)

const usage = `usage: airwake health < day.tar
       airwake day DIR < day.tar

health  read one adsb.lol globe_history day and print one line:
        day, aircraft, points, points with a detail object, unreadable files
day     also look for GPS interference, and write findings.txt, evidence.txt,
        cells.txt and health.txt into DIR; a day that cannot be read in full
        writes nothing
`

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "health":
		err = health(os.Stdin, os.Stdout, os.Stderr)
	case len(args) == 2 && args[0] == "day":
		err = day(os.Stdin, os.Stdout, os.Stderr, args[1])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "airwake:", err)
		os.Exit(1)
	}
}

func health(in io.Reader, out, log io.Writer) error {
	_, line, err := read(in, log, nil)
	if err == nil {
		fmt.Fprintln(out, line)
	}
	return err
}

func day(in io.Reader, out, log io.Writer, dir string) error {
	var d gps.Day
	date, line, err := read(in, log, d.Add)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	if err := d.Write(dir, date); err != nil {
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
