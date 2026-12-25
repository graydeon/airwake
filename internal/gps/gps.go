// Package gps finds GPS interference in one archive day: places and hours where
// several aircraft at once lose their broadcast position, or report that its
// accuracy collapsed.
//
// Three signals are built, all from the main (prod) series alone: the
// broadcast position stops while the aircraft is still measured ("lost"), its
// accuracy collapses ("low"), or it jumps far away and later comes back to
// where the aircraft can have flown to ("false").
package gps

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/graydeon/airwake/internal/trace"
)

// The thresholds were chosen on 2026-12-21, except the three for turns. Those
// were chosen on 2026-10-18 to 2026-12-14, after the first score against the
// FAA test windows in truth/ failed, so those days cannot score them again.
const (
	minAircraft = 2 // in one cell-hour, for a finding; one alone may be a faulty unit

	minAlt = 10000 // feet; lower down, receivers lose aircraft for ordinary reasons

	lostMin    = 60   // seconds without a broadcast position
	lostMax    = 3600 // longer than this is more likely another flight or a coverage gap
	lostPoints = 3    // measured points in the gap, and in the cell-hour, for an aircraft to count

	nicGood   = 7    // accuracy (NIC) of a working receiver: position within 0.2 nm
	nicLow    = 5    // below this the position is not known to within 1 nm
	lowWithin = 1800 // seconds since the last good NIC; later, the aircraft may have carried the fault away from its cause
	lowPoints = 2    // low NIC reports in the cell-hour for an aircraft to count

	turnBank  = 30  // degrees; airliners seldom lean more, and the antenna on the roof then loses satellites
	turnLeg   = 30  // seconds at most between two reports of the track, to tell a turn from them
	turnQuiet = 120 // seconds after a hard turn in which a low NIC says nothing about interference

	maxSpeed = 0.4 // km a second, about 780 kt; a faster jump means a false position

	// Chosen on 2026-12-21, like the first thresholds.
	falseFar    = 50   // km at least from where the aircraft last was; nearer jumps are ordinary glitches
	falsePoints = 5    // broadcast positions in a row over there; two aircraft sharing an address give one or two at a time
	slowest     = 0.05 // km a second, about 100 kt; a measured track slower than this at height is stuck, not flying

	pad = 60 // seconds of evidence before and after what was seen
)

// Signal is one of the ways an aircraft shows interference.
type Signal int

const (
	Lost Signal = iota
	Low
	False
	signals
)

var names = [signals]string{"gps-lost", "gps-low", "gps-false"}

// Cell is a 2 degree square, named by its south-west corner, in one UTC hour.
type Cell struct{ Hour, Lat, Lon int }

// cellOf is the cell-hour of second t at the position of p.
func cellOf(t float64, p *trace.Point) Cell {
	even := func(x float64) int { return 2 * int(math.Floor(x/2)) }
	return Cell{min(int(t/3600), 23), even(p.Lat), even(p.Lon)}
}

func (c Cell) String() string {
	ns, ew := 'N', 'E'
	if c.Lat < 0 {
		ns, c.Lat = 'S', -c.Lat
	}
	if c.Lon < 0 {
		ew, c.Lon = 'W', -c.Lon
	}
	return fmt.Sprintf("%c%02d%c%03d", ns, c.Lat, ew, c.Lon)
}

// count holds numbers of aircraft in one cell-hour, at minAlt and above.
type count struct {
	seen      int          // any position
	broadcast int          // a position the aircraft sent itself
	able      [signals]int // could have shown the signal
	hit       [signals]int // did show it
}

// flagged is the rule that turns a cell-hour into a finding.
func (c *count) flagged(s Signal) bool { return c.hit[s] >= minAircraft }

// Day collects one day. Its zero value is ready to use.
type Day struct {
	mu    sync.Mutex
	cells map[Cell]*count
	hits  []hit
}

// hit is one aircraft that showed a signal somewhere, with the points to prove
// it. Whether they are published depends on the other aircraft of the day.
type hit struct {
	icao  string
	spans []span
	lines []string // evidence lines, "" where no span needs one
}

type span struct {
	sig      Signal
	cell     Cell
	from, to int // lines[from:to]
}

// mine is what one aircraft did in one cell-hour.
type mine struct {
	broadcast            bool
	mlat, lost, nic, low int
	away                 int                 // broadcast positions far from where the aircraft was
	span                 [signals][2]float64 // first and last second of evidence
}

func (m *mine) widen(s Signal, from, to float64) {
	if w := &m.span[s]; w[1] == 0 {
		*w = [2]float64{from, to}
	} else {
		w[0], w[1] = min(w[0], from), max(w[1], to)
	}
}

// Add takes in one aircraft. It may be called from several goroutines at once,
// and keeps nothing of a.
func (d *Day) Add(a *trace.Aircraft) {
	if strings.HasPrefix(a.ICAO, "~") {
		return // not an ICAO address, so not one known aircraft
	}
	cells := map[Cell]*mine{}
	at := func(t float64, p *trace.Point) *mine {
		c := cellOf(t, p)
		if cells[c] == nil {
			cells[c] = &mine{}
		}
		return cells[c]
	}
	last := math.Inf(-1)      // time of the last broadcast position
	good := math.Inf(-1)      // time of the last good NIC
	turned := math.Inf(-1)    // time of the last hard turn
	lean := 0.0               // bank on the last leg, negative to the left
	var way *trace.Point      // end of that leg: the last broadcast point with speed and track
	var real *trace.Point     // last point the aircraft can have flown to
	var gap []*trace.Point    // measured points since last
	var home *trace.Point     // where the aircraft last was: a broadcast point, or a measured one on a moving track
	var away []*trace.Point   // broadcast points far from home that follow each other, not yet counted
	var far *trace.Point      // the last of them
	var run int               // how many there have been since the jump away
	var left float64          // time of home at the jump
	var measured *trace.Point // last measured point
	for i := range a.Points {
		p := &a.Points[i]
		broadcast := strings.HasPrefix(p.Src, "adsb")
		if broadcast && p.NIC >= nicGood {
			good = p.T
		}
		if broadcast && p.GS >= 0 && p.Track >= 0 {
			if way == nil || p.T-way.T > turnLeg {
				way, lean = p, 0
			} else if p.T > way.T {
				// Two legs the same way: jamming also makes the track jump, but not twice alike.
				was := lean
				lean = bank(way, p)
				if min(was, lean) >= turnBank || max(was, lean) <= -turnBank {
					turned = p.T
				}
				way = p
			}
		}
		if real == nil || reachable(real, p) {
			real = p
		}
		// A false position is a run of broadcast points far from where the
		// aircraft is, shown either by the broadcast position coming back to
		// where it can have flown to, or by measured points that go on along
		// its way meanwhile. A trace that starts at the false place, with
		// nothing measured, shows nothing.
		proven := func(until float64) {
			if run >= falsePoints && home.Alt >= minAlt {
				m := at(home.T, home)
				m.away += len(away)
				m.widen(False, left, until)
				away = away[:0]
			}
		}
		switch {
		case broadcast && (home == nil || p.T-home.T > lostMax):
			home, away, run = p, away[:0], 0
		case broadcast && run > 0 && reachable(far, p):
			away, far, run = append(away, p), p, run+1
		case broadcast && reachable(home, p):
			proven(p.T)
			home, away, run = p, away[:0], 0
		case broadcast && km(home, p) >= falseFar:
			away, far, run, left = append(away[:0], p), p, 1, home.T
		case broadcast:
			home, away, run = p, away[:0], 0
		case p.Src == "mlat":
			// A measured track that stands still is a known fault of the
			// measuring, so only one that moves says where the aircraft is.
			moves := measured != nil && reachable(measured, p) && km(measured, p) >= slowest*(p.T-measured.T)
			measured = p
			if moves && (home == nil || reachable(home, p)) {
				home = p
				proven(p.T)
			}
		}
		if !(p.Alt >= minAlt) {
			continue
		}
		switch {
		case broadcast:
			fell := p.NIC < nicLow && p.T-good <= lowWithin
			low := fell && p.T-turned > turnQuiet
			where := p
			if fell {
				where = real // a false position must not place a finding
			}
			m := at(p.T, where)
			m.broadcast = true
			if p.NIC >= 0 {
				m.nic++
			}
			if low {
				m.low++
				m.widen(Low, good, p.T)
			}
			if dt := p.T - last; dt > lostMin && dt < lostMax && len(gap) >= lostPoints {
				for _, q := range gap {
					m := at(q.T, q)
					m.lost++
					m.widen(Lost, last, p.T)
				}
			}
			gap, last = gap[:0], p.T
		case p.Src == "mlat":
			at(p.T, p).mlat++
			gap = append(gap, p)
		default:
			at(p.T, p)
		}
	}

	h := hit{icao: a.ICAO}
	index := func(t float64) int {
		i, _ := slices.BinarySearchFunc(a.Points, t, func(p trace.Point, t float64) int {
			if p.T < t {
				return -1
			}
			return 1
		})
		return i
	}
	for c, m := range cells {
		for s, ok := range [signals]bool{Lost: m.lost >= lostPoints, Low: m.low >= lowPoints, False: m.away >= falsePoints} {
			if ok {
				h.spans = append(h.spans, span{Signal(s), c, index(m.span[s][0] - pad), index(m.span[s][1] + pad + 0.001)})
			}
		}
	}
	if len(h.spans) > 0 {
		first := len(a.Points)
		for _, s := range h.spans {
			first = min(first, s.from)
		}
		for i := range h.spans {
			s := &h.spans[i]
			s.from, s.to = s.from-first, s.to-first
			for len(h.lines) < s.to {
				h.lines = append(h.lines, "")
			}
			for j := s.from; j < s.to; j++ {
				if h.lines[j] == "" {
					h.lines[j] = line(a, &a.Points[first+j])
				}
			}
		}
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cells == nil {
		d.cells = map[Cell]*count{}
	}
	for c, m := range cells {
		n := d.cells[c]
		if n == nil {
			n = &count{}
			d.cells[c] = n
		}
		n.seen++
		add(&n.broadcast, m.broadcast)
		add(&n.able[Lost], m.mlat >= lostPoints)
		add(&n.able[Low], m.nic >= lowPoints)
		add(&n.hit[Lost], m.lost >= lostPoints)
		add(&n.hit[Low], m.low >= lowPoints)
		add(&n.able[False], true) // any aircraft seen can show it
		add(&n.hit[False], m.away >= falsePoints)
	}
	if len(h.spans) > 0 {
		d.hits = append(d.hits, h)
	}
}

// reachable reports whether an aircraft could have flown from a to b. Some
// receivers under attack send a place thousands of kilometres off, often 0N 0E.
func reachable(a, b *trace.Point) bool { return km(a, b) <= 5+maxSpeed*(b.T-a.T) }

// km is the distance between two points, near enough.
func km(a, b *trace.Point) float64 {
	dlon := math.Remainder(b.Lon-a.Lon, 360) * math.Cos((a.Lat+b.Lat)/2*math.Pi/180)
	return math.Hypot(b.Lat-a.Lat, dlon) * 111.2
}

// bank is how far, in degrees, an aircraft must lean to turn from the track at
// a to the track at b in level flight.
func bank(a, b *trace.Point) float64 {
	rate := math.Remainder(b.Track-a.Track, 360) * math.Pi / 180 / (b.T - a.T)
	return math.Atan(b.GS*0.5144*rate/9.81) * 180 / math.Pi
}

func add(n *int, yes bool) {
	if yes {
		*n++
	}
}

// line writes a point as evidence. The aircraft's registration and the flight
// number, which is often the registration, stay out.
func line(a *trace.Aircraft, p *trace.Point) string {
	b := append([]byte(a.ICAO), ' ')
	ms := int64(math.Round((a.Start + p.T) * 1000))
	b = time.UnixMilli(ms).UTC().AppendFormat(b, "2006-01-02T15:04:05.00Z")
	num := func(f float64) {
		b = append(b, ' ')
		if math.IsNaN(f) {
			b = append(b, '-')
		} else {
			b = strconv.AppendFloat(b, f, 'f', -1, 64)
		}
	}
	num(p.Lat)
	num(p.Lon)
	if p.Ground {
		b = append(b, " ground"...)
	} else {
		num(p.Alt)
	}
	num(p.GS)
	num(p.Track)
	b = append(append(b, ' '), p.Src...)
	num(p.NIC)
	num(p.RC)
	num(p.NACp)
	num(p.SIL)
	return string(b)
}

// Write puts findings.txt, evidence.txt and cells.txt into dir. The same day
// gives the same bytes. date is YYYY-MM-DD.
func (d *Day) Write(dir, date string) error {
	slices.SortFunc(d.hits, func(a, b hit) int { return strings.Compare(a.icao, b.icao) })
	who := map[string][]string{} // aircraft of each finding, by the start of its line
	key := func(c Cell, s Signal) string { return fmt.Sprintf("%sT%02dZ %s %s", date, c.Hour, c, names[s]) }

	err := write(dir, "evidence.txt", func(w io.Writer) {
		for _, h := range d.hits {
			keep := make([]bool, len(h.lines))
			for _, s := range h.spans {
				if !d.cells[s.cell].flagged(s.sig) {
					continue
				}
				k := key(s.cell, s.sig)
				who[k] = append(who[k], h.icao)
				for i := s.from; i < s.to; i++ {
					keep[i] = true
				}
			}
			for i, l := range h.lines {
				if keep[i] {
					fmt.Fprintln(w, l)
				}
			}
		}
	})
	if err != nil {
		return err
	}

	order := make([]Cell, 0, len(d.cells))
	for c := range d.cells {
		order = append(order, c)
	}
	slices.SortFunc(order, func(a, b Cell) int {
		return (a.Hour-b.Hour)*1e6 + (a.Lat-b.Lat)*1e3 + a.Lon - b.Lon
	})
	err = write(dir, "findings.txt", func(w io.Writer) {
		for _, c := range order {
			n := d.cells[c]
			for s := range signals {
				if n.flagged(s) {
					k := key(c, s)
					fmt.Fprintln(w, k, n.hit[s], n.able[s], strings.Join(who[k], ","))
				}
			}
		}
	})
	if err != nil {
		return err
	}
	return write(dir, "cells.txt", func(w io.Writer) {
		for _, c := range order {
			n := d.cells[c]
			fmt.Fprintf(w, "%sT%02dZ %s %d %d %d %d %d %d %d\n", date, c.Hour, c,
				n.seen, n.broadcast, n.able[Lost], n.hit[Lost], n.able[Low], n.hit[Low], n.hit[False])
		}
	})
}

func write(dir, name string, fill func(io.Writer)) error {
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	fill(w)
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
