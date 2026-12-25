package gps

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graydeon/airwake/internal/trace"
)

func output(t *testing.T, d *Day) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if err := d.Write(dir, "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, name := range []string{"findings.txt", "evidence.txt", "cells.txt"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = string(b)
	}
	return out
}

// testdata/day.tar holds parts of seven aircraft of 2026-12-21, cut by
// testdata/cut.py. Two near Dubai end up sending 0N 0E: the finding must be at
// Dubai, not there.
func TestRealAircraft(t *testing.T) {
	tar, err := os.ReadFile("testdata/day.tar")
	if err != nil {
		t.Fatal(err)
	}
	var first map[string]string
	for range 5 { // aircraft arrive in any order; the bytes must not change
		var d Day
		if _, err := trace.Read(bytes.NewReader(tar), 4, d.Add); err != nil {
			t.Fatal(err)
		}
		out := output(t, &d)
		if first == nil {
			first = out
		}
		for name := range out {
			if out[name] != first[name] {
				t.Fatalf("%s differs from run to run", name)
			}
		}
	}
	// 781225 and 7815d9 broadcast a place by St Petersburg while measured over Estonia.
	want := `2026-12-21T16Z N58E024 gps-lost 2 3 151e7a,781225
2026-12-21T16Z N58E024 gps-false 2 3 781225,7815d9
2026-12-21T23Z N24E056 gps-lost 2 2 89630e,896364
2026-12-21T23Z N24E056 gps-low 2 2 89630e,896364
`
	if first["findings.txt"] != want {
		t.Errorf("findings:\n%s", first["findings.txt"])
	}
	// The archive has [86129.24,-0.068897,-0.195339,33000,0.7, ...] for it.
	if l := "89630e 2026-12-21T23:55:29.24Z -0.068897 -0.195339 33000 0.7 "; !strings.Contains(first["evidence.txt"], l) {
		t.Errorf("no evidence line %q", l)
	}
	if strings.Contains(first["evidence.txt"], "3c6637") {
		t.Error("evidence of an aircraft that is in no finding")
	}
}

// flight is an aircraft at 50N 10E in hour 1 with a point every 5 s, changed by f.
func flight(icao string, f func(t float64, p *trace.Point)) *trace.Aircraft {
	a := &trace.Aircraft{ICAO: icao, Reg: "N123AB", Start: 1797811200}
	for t := 0.0; t < 3600; t += 5 {
		p := trace.Point{T: 3600 + t, Lat: 50.5, Lon: 10.5, Alt: 30000, Src: "adsb_icao", NIC: 8, Flight: "N123AB",
			GS: math.NaN(), Track: math.NaN(), RC: math.NaN(), NACp: math.NaN(), SIL: math.NaN()}
		f(t, &p)
		a.Points = append(a.Points, p)
	}
	return a
}

func TestRules(t *testing.T) {
	gap := func(from, to float64) func(float64, *trace.Point) {
		return func(t float64, p *trace.Point) {
			if t > from && t < to {
				p.Src, p.NIC = "mlat", 0
			}
		}
	}
	low := func(from, to float64) func(float64, *trace.Point) {
		return func(t float64, p *trace.Point) {
			if t >= from && t < to {
				p.NIC = 0
			}
		}
	}
	below := func(f func(float64, *trace.Point)) func(float64, *trace.Point) {
		return func(t float64, p *trace.Point) { f(t, p); p.Alt = 9975 }
	}
	// turning flies at 400 kt and changes track by step(t) degrees every 5 s until second 600.
	turning := func(step func(t float64) float64, f func(float64, *trace.Point)) func(float64, *trace.Point) {
		track := 0.0
		return func(t float64, p *trace.Point) {
			f(t, p)
			if t == 0 {
				track = 180
			} else if t <= 600 {
				track = math.Mod(track+step(t)+360, 360)
			}
			p.GS, p.Track = 400, track
		}
	}
	// away puts the broadcast position at latitude lat when on(t).
	away := func(lat float64, on func(t float64) bool) func(float64, *trace.Point) {
		return func(t float64, p *trace.Point) {
			if on(t) {
				p.Lat = lat
			}
		}
	}
	during := func(from, to float64) func(float64) bool {
		return func(t float64) bool { return t >= from && t < to }
	}
	const falsePos = "2026-12-21T01Z N50E010 gps-false 2 2 a,b\n"
	always := func(step float64) func(float64) float64 { return func(float64) float64 { return step } }
	jumps := func(t float64) float64 { return 20 * (1 - 2*math.Mod(t/5, 2)) } // out and back
	const lost, lowNIC = "2026-12-21T01Z N50E010 gps-lost 2 2 a,b\n", "2026-12-21T01Z N50E010 gps-low 2 2 a,b\n"
	for _, c := range []struct {
		name string
		f    func(float64, *trace.Point)
		want string
	}{
		{"quiet", func(float64, *trace.Point) {}, ""},
		{"gap of 60 s", gap(600, 660), ""},
		{"gap of 65 s", gap(600, 665), lost},
		{"never returns", gap(600, 9999), ""},
		{"gap below 10000 ft", below(gap(600, 900)), ""},
		{"low", low(600, 900), lowNIC},
		{"one low report", low(600, 605), ""},
		{"330 km away and back", away(53.5, during(600, 700)), falsePos},
		{"away for four points", away(53.5, during(600, 620)), ""},
		{"away and never back", away(53.5, during(600, 9999)), ""},
		{"20 km away and back", away(50.68, during(600, 700)), ""},
		{"two aircraft with one address", away(53.5, func(t float64) bool { return t >= 600 && t < 900 && math.Mod(t/5, 2) == 1 }), ""},
		{"low from the start", low(0, 3600), ""},
		{"low in a hard right turn", turning(always(10), low(300, 600)), ""}, // 36 degrees of bank
		{"low in a hard left turn", turning(always(-10), low(300, 600)), ""},
		{"low in an airliner's turn", turning(always(5), low(300, 600)), lowNIC}, // 20 degrees
		{"low while the track jumps", turning(jumps, low(300, 600)), lowNIC},
		{"low until 120 s after a hard turn", turning(always(10), low(605, 725)), ""},
		{"low later than that", turning(always(10), low(605, 735)), lowNIC},
		{"lost in a hard turn", turning(always(10), gap(300, 500)), lost},
		{"low below 10000 ft", below(low(600, 900)), ""},
		{"low long after the last good one", func(t float64, p *trace.Point) {
			if t > 600 {
				p.NIC = 0
			}
			if t > 600 && t < 2500 {
				p.Src = "adsr_icao"
			}
		}, ""},
	} {
		var d Day
		d.Add(flight("b", c.f))
		if out := output(t, &d); out["findings.txt"] != "" || out["evidence.txt"] != "" {
			t.Errorf("%s: one aircraft alone gave %q", c.name, out["findings.txt"])
		}
		d.Add(flight("~c", c.f)) // not an ICAO address
		d.Add(flight("a", c.f))
		out := output(t, &d)
		if out["findings.txt"] != c.want {
			t.Errorf("%s: got %q", c.name, out["findings.txt"])
		}
		if (out["evidence.txt"] == "") != (c.want == "") {
			t.Errorf("%s: evidence does not match findings", c.name)
		}
		if strings.Contains(out["evidence.txt"], "N123AB") {
			t.Errorf("%s: registration in the evidence", c.name)
		}
	}
}

func TestCellName(t *testing.T) {
	for want, p := range map[string]trace.Point{
		"N50E010": {Lat: 51.9, Lon: 10}, "S02W002": {Lat: -0.1, Lon: -0.1}, "S34W072": {Lat: -33, Lon: -70.5}, "N00E000": {},
	} {
		if got := cellOf(0, &p).String(); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
