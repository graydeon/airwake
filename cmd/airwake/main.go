// Command airwake reads the open history of aircraft flights.
package main

import (
	"bufio"
	_ "embed"
	"fmt"
	"io"
	"os"
	"slices"
)

//go:embed guide.md
var guide string

const usage = `usage: airwake guide
       airwake health < day.tar
       airwake day DIR < day.tar
       airwake find WHEN [WHERE] [SIGNAL]
       airwake places WHEN [WHERE] [SIGNAL]
       airwake look HOUR SQUARE
       airwake orbits WHEN [WHERE]
       airwake circled WHEN [WHERE]

guide   print the guide for agents: what the record can answer, how to ask,
        and how to read the answers
health  read one adsb.lol globe_history day and print one line:
        day, aircraft, points, points with a detail object, unreadable files
day     also look for GPS interference, and write findings.txt, evidence.txt, flights.txt,
        cells.txt and health.txt into DIR; a day that cannot be read in full
        writes nothing

The other five read the published record. They fetch the days they need
and keep them in AIRWAKE_DAYS (default: the user's cache directory).

find    print the findings: hour, square, signal, aircraft hit, aircraft
        that could have shown it, their ICAO hex
places  print one line per square with a finding, most hours first: hours
        with a finding, hours with any aircraft seen, days, aircraft, first, last
look    print all the record holds on one square and hour: the day's health,
        the square's counts, its findings and the points behind them
orbits  print the flight legs that circled high up: at least 10 full turns,
        10,000 ft or more at the top, never over 40 nautical miles from the
        first point. Lines are those of flights.txt, then the operator when
        it is military, government or police; WHERE is the square of the
        first point
circled print one line per place orbits began from, most days first: days,
        legs, aircraft, mean full turns per leg, first and last day, types,
        operators.
        A place is the first point rounded to a tenth of a degree

WHEN    2026, 2026-09, 2026-09-10, 2026-09-10T14 or FROM..TO, in UTC
WHERE   a 2 degree square (N54E022), LAT,LON (its square) or LAT,LON,MILES
        (squares whose centre is within that many nautical miles)
SIGNAL  gps-lost, gps-low or gps-false

They say on standard error which days were read. Exit status 3 means the
answer is printed but some day asked for has no full result: nothing found
there is not the same as nothing there.
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// run does what args ask and gives the exit status.
func run(args []string, in io.Reader, out, log io.Writer) int {
	w := bufio.NewWriter(out)
	var err error
	switch {
	case wantsHelp(args):
		fmt.Fprint(w, usage)
	case len(args) == 1 && args[0] == "guide":
		fmt.Fprint(w, guide)
	case len(args) == 1 && args[0] == "health":
		err = health(in, w, log)
	case len(args) == 2 && args[0] == "day":
		err = day(in, w, log, args[1])
	case len(args) >= 2 && (args[0] == "find" || args[0] == "places" || args[0] == "look" || args[0] == "orbits" || args[0] == "circled"):
		err = query(args[0], args[1:], w, log)
	default:
		fmt.Fprint(log, usage)
		return 2
	}
	// The writer keeps its first error, so this one check covers every line.
	if werr := w.Flush(); werr != nil && (err == nil || err == errPartial) {
		err = fmt.Errorf("the answer could not be written: %w", werr)
	}
	if err == errPartial {
		return 3
	}
	if err != nil {
		fmt.Fprintln(log, "airwake:", err)
		return 1
	}
	return 0
}

func wantsHelp(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return a == "-h" || a == "-help" || a == "--help" }) ||
		len(args) == 1 && args[0] == "help"
}

func query(cmd string, args []string, out, log io.Writer) error {
	q, err := parse(args)
	if err != nil {
		return err
	}
	if q.signal != "" && cmd != "find" && cmd != "places" {
		return fmt.Errorf("%s takes no signal", cmd)
	}
	s, err := open(log)
	if err != nil {
		return err
	}
	return map[string]func(*store, question, io.Writer) error{"find": find, "places": places, "look": look, "orbits": orbits, "circled": circled}[cmd](s, q, out)
}
