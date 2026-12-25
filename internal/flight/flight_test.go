package flight

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/graydeon/airwake/internal/trace"
)

func TestLegs(t *testing.T) {
	nan := math.NaN()
	pt := func(sec, lat, lon, alt, track float64, flags int) trace.Point {
		return trace.Point{T: sec, Lat: lat, Lon: lon, Alt: alt, Ground: math.IsNaN(alt), GS: 400, Track: track, Flags: flags}
	}
	a := &trace.Aircraft{ICAO: "abc123", Type: "B738", DBFlags: 1, Start: 1797811200, Points: []trace.Point{ // 2026-12-21
		pt(0, 50, 10, nan, 0, 0),
		pt(600, 51, 10, 30000, 0, 0),     // 60 miles north
		pt(1200, 51, 10.5, 31000, 90, 0), // a right turn, 19 miles east
		pt(1260, 0, 0, 31000, 90, 0),     // a false position: no distance
		pt(1800, 50, 10, nan, 270, 0),
		pt(7200, 50, 10, nan, 0, trace.FlagNewLeg), // one point: no leg
		pt(9000, 40, 0, 5000, 10, trace.FlagNewLeg),
		pt(9060, 40.1, 0, 5200, 10, 0),
	}}
	var d Day
	d.Add(a)
	d.Add(&trace.Aircraft{ICAO: "~nohex", Points: a.Points})
	dir := t.TempDir()
	if err := d.Write(dir); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "flights.txt"))
	want := "abc123 2026-12-21T00:00:00Z 50.000 10.000 ground 2026-12-21T00:30:00Z 50.000 10.000 ground B738 mil 31000 5 142 63 0.2\n" +
		"abc123 2026-12-21T02:30:00Z 40.000 0.000 5000 2026-12-21T02:31:00Z 40.100 0.000 5200 B738 mil 5000 2 6 6 0.0\n"
	if string(got) != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

// One wrong altitude does not set the top, and circles reported at walking
// pace are not turns.
func TestTopAndTurns(t *testing.T) {
	a := &trace.Aircraft{ICAO: "abc123", Start: 1797811200}
	add := func(alt, gs, track float64) {
		n := float64(len(a.Points))
		a.Points = append(a.Points, trace.Point{T: n * 10, Lat: 10 + n/100, Lon: 20, Alt: alt, GS: gs, Track: track})
	}
	add(2500, 90, 0)
	add(42575, 90, 0) // alone
	add(2600, 90, 0)
	add(2700, math.NaN(), 90) // no speed given: the track counts
	for i := range 36 {       // three circles at 25 knots
		add(2700, 25, float64(i*30%360))
	}
	add(2700, 90, 180)
	var d Day
	d.Add(a)
	want := "abc123 2026-12-21T00:00:00Z 10.000 20.000 2500 2026-12-21T00:06:40Z 10.400 20.000 2700 - - 2700 41 24 24 0.5"
	if len(d.lines) != 1 || d.lines[0] != want {
		t.Errorf("got:\n%s\nwant:\n%s", d.lines, want)
	}
}
