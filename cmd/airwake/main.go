// Command airwake reads the open history of aircraft flights.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/graydeon/airwake/internal/trace"
)

const usage = `usage: airwake health < day.tar

health  read one adsb.lol globe_history day and print one line:
        day, aircraft, points, points with a detail object, unreadable files
`

func main() {
	if len(os.Args) != 2 || os.Args[1] != "health" {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := health(os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "airwake:", err)
		os.Exit(1)
	}
}

// health prints the line on out only when the whole day was read, so a cut-off
// download cannot pass for a quiet day.
func health(in io.Reader, out, log io.Writer) error {
	st, err := trace.Read(in, runtime.GOMAXPROCS(0), nil)
	for _, b := range st.Bad {
		fmt.Fprintln(log, "bad file:", b)
	}
	counts := fmt.Sprintf("aircraft=%d points=%d detail=%d bad=%d", st.Aircraft, st.Points, st.Detail, len(st.Bad))
	if err != nil {
		return fmt.Errorf("%w (read before that: %s)", err, counts)
	}
	if len(st.Starts) != 1 {
		return fmt.Errorf("want one day in the tar, found %d (%s)", len(st.Starts), counts)
	}
	for start := range st.Starts {
		day := time.Unix(int64(start), 0).UTC().Format(time.DateOnly)
		fmt.Fprintln(out, day, counts)
	}
	return nil
}
