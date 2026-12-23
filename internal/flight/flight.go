// Package flight writes one line for each flight leg of a day.
package flight

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/graydeon/airwake/internal/trace"
)

const (
	minPoints = 2
	maxSpeed  = 1000.0 // knots; a faster step is a false position and adds no distance
	// Bits of the archive's dbFlags.
	military = 1
)

// Day collects one day. Its zero value is ready to use.
type Day struct {
	mu    sync.Mutex
	lines []string
}

type leg struct {
	first, last *trace.Point
	n           int
	top         float64 // highest barometric altitude, NaN if none
	path        float64 // nautical miles along the track
	turn        float64 // degrees turned, right positive, summed
	far         float64 // furthest from the first point, nautical miles
	prev        *trace.Point
}

// Add takes in one aircraft. It may be called from several goroutines at once,
// and keeps nothing of a.
func (d *Day) Add(a *trace.Aircraft) {
	if strings.HasPrefix(a.ICAO, "~") {
		return
	}
	var out []string
	var l *leg
	end := func() {
		if l != nil && l.n >= minPoints {
			out = append(out, l.line(a))
		}
		l = nil
	}
	for i := range a.Points {
		p := &a.Points[i]
		if p.Flags&trace.FlagNewLeg != 0 {
			end()
		}
		if l == nil {
			l = &leg{first: p, top: math.NaN()}
		}
		l.add(p)
	}
	end()
	d.mu.Lock()
	d.lines = append(d.lines, out...)
	d.mu.Unlock()
}

func (l *leg) add(p *trace.Point) {
	l.n++
	l.last = p
	if !(l.top >= p.Alt) && !math.IsNaN(p.Alt) {
		l.top = p.Alt
	}
	if q := l.prev; q != nil {
		step := miles(q, p)
		if dt := p.T - q.T; dt <= 0 || step/dt*3600 > maxSpeed {
			return // keep prev: the aircraft cannot have flown here
		}
		l.path += step
		if !p.Ground && !q.Ground && p.Track >= 0 && q.Track >= 0 {
			l.turn += math.Mod(p.Track-q.Track+540, 360) - 180
		}
	}
	l.far = max(l.far, miles(l.first, p))
	l.prev = p
}

func miles(a, b *trace.Point) float64 {
	rad := func(d float64) float64 { return d * math.Pi / 180 }
	h := math.Pow(math.Sin(rad(b.Lat-a.Lat)/2), 2) +
		math.Cos(rad(a.Lat))*math.Cos(rad(b.Lat))*math.Pow(math.Sin(rad(b.Lon-a.Lon)/2), 2)
	return 2 * 3440.065 * math.Asin(math.Sqrt(min(h, 1)))
}

func (l *leg) line(a *trace.Aircraft) string {
	at := func(p *trace.Point) string {
		t := time.Unix(0, int64((a.Start+p.T)*1e9)).UTC().Format("2006-01-02T15:04:05Z")
		alt := "-"
		if p.Ground {
			alt = "ground"
		} else if !math.IsNaN(p.Alt) {
			alt = fmt.Sprintf("%.0f", p.Alt)
		}
		return fmt.Sprintf("%s %.3f %.3f %s", t, p.Lat, p.Lon, alt)
	}
	kind, top, typ := "-", "-", "-"
	if a.DBFlags&military != 0 {
		kind = "mil"
	}
	if !math.IsNaN(l.top) {
		top = fmt.Sprintf("%.0f", l.top)
	}
	if a.Type != "" {
		typ = a.Type
	}
	return fmt.Sprintf("%s %s %s %s %s %s %d %.0f %.0f %.1f",
		a.ICAO, at(l.first), at(l.last), typ, kind, top, l.n, l.path, l.far, l.turn/360)
}

// Write puts flights.txt into dir, sorted by aircraft and time. The same day
// gives the same bytes.
func (d *Day) Write(dir string) error {
	slices.Sort(d.lines)
	f, err := os.Create(filepath.Join(dir, "flights.txt"))
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	for _, l := range d.lines {
		fmt.Fprintln(w, l)
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
