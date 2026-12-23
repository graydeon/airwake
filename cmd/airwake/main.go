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
       airwake find WHEN [WHERE] [SIGNAL]
       airwake places WHEN [WHERE] [SIGNAL]
       airwake look HOUR SQUARE

health  read one adsb.lol globe_history day and print one line:
        day, aircraft, points, points with a detail object, unreadable files
day     also look for GPS interference, and write findings.txt, evidence.txt,
        cells.txt and health.txt into DIR; a day that cannot be read in full
        writes nothing

The other three read the published record. They fetch the days they need
and keep them in AIRWAKE_DAYS (default: the user's cache directory).

find    print the findings: hour, square, signal, aircraft hit, aircraft
        that could have shown it, their ICAO hex
places  print one line per square with a finding, most hours first: hours
        with a finding, hours with any aircraft seen, days, aircraft, first, last
look    print all the record holds on one square and hour: the day's health,
        the square's counts, its findings and the points behind them

WHEN    2026, 2026-09, 2026-09-10, 2026-09-10T14 or FROM..TO, in UTC
WHERE   a 2 degree square (N54E022), LAT,LON (its square) or LAT,LON,MILES
        (squares whose centre is within that many nautical miles)
SIGNAL  gps-lost or gps-low

They say on standard error which days were read. Exit status 3 means the
answer is printed but some day asked for has no full result: nothing found
there is not the same as nothing there.
`

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "health":
		err = health(os.Stdin, os.Stdout, os.Stderr)
	case len(args) == 2 && args[0] == "day":
		err = day(os.Stdin, os.Stdout, os.Stderr, args[1])
	case len(args) >= 2 && (args[0] == "find" || args[0] == "places" || args[0] == "look"):
		err = query(args[0], args[1:], os.Stdout, os.Stderr)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err == errPartial {
		os.Exit(3)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "airwake:", err)
		os.Exit(1)
	}
}

func query(cmd string, args []string, out, log io.Writer) error {
	q, err := parse(args)
	if err != nil {
		return err
	}
	s, err := open(log)
	if err != nil {
		return err
	}
	return map[string]func(*store, question, io.Writer) error{"find": find, "places": places, "look": look}[cmd](s, q, out)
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
