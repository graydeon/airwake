package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"testing"
)

// A record of two days: one ok with findings in two squares, one not run.
func TestQuery(t *testing.T) {
	files := map[string]string{
		"cells.txt": "2026-09-10T14Z N22E054 45 44 1 0 30 6\n" +
			"2026-09-10T15Z N22E054 40 40 0 0 30 0\n" +
			"2026-09-10T14Z N58E024 9 9 5 2 8 0\n",
		"evidence.txt": "151e7a 2026-09-10T14:05:00.00Z 58.5 24.5 36000 450 90 mlat - - - -\n" +
			"706064 2026-09-10T14:33:01.16Z 22.9 55.4 36050 463.2 300.8 adsb_icao 0 0 0 3\n" +
			"706064 2026-09-10T20:00:00.00Z 22.9 55.4 36050 463.2 300.8 adsb_icao 0 0 0 3\n",
		"findings.txt": "2026-09-10T14Z N22E054 gps-low 2 30 706064,706132\n" +
			"2026-09-10T14Z N58E024 gps-lost 2 5 151e7a,781225\n",
		"flights.txt": "aaa111 2026-09-10T14:00:00Z 58.5 24.5 9000 2026-09-10T16:00:00Z 58.6 24.6 9000 B350 - 24000 900 400 30 -12.5\n" +
			"aaa222 2026-09-10T14:00:00Z 58.5 24.5 ground 2026-09-10T16:00:00Z 58.6 24.6 ground C172 - 3000 900 400 30 40.0\n" +
			"aaa333 2026-09-10T14:00:00Z 22.5 54.5 9000 2026-09-10T16:00:00Z 30.6 60.6 9000 B738 - 36000 900 700 600 11.0\n" +
			"000004 2026-09-10T15:00:00Z 22.5 54.5 9000 2026-09-10T16:00:00Z 22.6 54.6 9000 TEX2 mil 15000 900 300 20 10.0\n",
		"health.txt": "2026-09-10 aircraft=7 points=9 detail=1 bad=0\n",
	}
	var day bytes.Buffer
	z := gzip.NewWriter(&day)
	w := tar.NewWriter(z)
	for _, name := range []string{"cells.txt", "evidence.txt", "findings.txt", "flights.txt", "health.txt"} {
		w.WriteHeader(&tar.Header{Name: "2026-09-10/" + name, Mode: 0o644, Size: int64(len(files[name]))})
		w.Write([]byte(files[name]))
	}
	w.Close()
	z.Close()
	engine := "aaaa"
	fetched := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/days-2026/health.txt":
			w.Write([]byte("2026-09-09 notrun prod-0 5 -\n2026-09-10 ok prod-0 5 " + engine + " aircraft=7 points=9 detail=1 bad=0\n"))
		case "/days-2026/2026-09-10.tar.gz":
			fetched++
			w.Write(day.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("AIRWAKE_URL", srv.URL)
	t.Setenv("AIRWAKE_DAYS", t.TempDir())

	fl := strings.Split(files["flights.txt"], "\n")
	for _, c := range []struct {
		args, out, log string
		partial        bool
	}{
		{"find 2026-09-10", files["findings.txt"], "airwake: fetching 2026-09-10\ndays asked=1 read=1 engine aaaa=1\n", false},
		{"find 2026-09-10 gps-lost", "2026-09-10T14Z N58E024 gps-lost 2 5 151e7a,781225\n", "", false},
		{"find 2026-09-10 23.5,55.1", "2026-09-10T14Z N22E054 gps-low 2 30 706064,706132\n", "", false},
		{"find 2026-09-10 59,25,10", "2026-09-10T14Z N58E024 gps-lost 2 5 151e7a,781225\n", "", false},
		{"find 2026-09-10 59,25,3000", files["findings.txt"], "", false},
		{"find 2026-09-10T15", "", "", false},
		{"find 2026-09-09..2026-09-10 N58E024", "2026-09-10T14Z N58E024 gps-lost 2 5 151e7a,781225\n",
			"days asked=2 read=1 engine aaaa=1\nnotrun (not read): 2026-09-09\n", true},
		{"find 2026-09-08..2026-09-10T13", "",
			"days asked=3 read=1 engine aaaa=1\nnotrun (not read): 2026-09-09\nunlisted (not read): 2026-09-08\n", true},
		{"places 2026-09", "N22E054 hours=1 seen=2 days=1 aircraft=2 first=2026-09-10T14Z last=2026-09-10T14Z\n" +
			"N58E024 hours=1 seen=1 days=1 aircraft=2 first=2026-09-10T14Z last=2026-09-10T14Z\n", "", true},
		{"orbits 2026-09-10", fl[0] + " -\n" + fl[3] + " Mil:Colombian_Aerospace_Force\n", "", false},
		{"orbits 2026-09-10T14", fl[0] + " -\n", "", false},
		{"orbits 2026-09-10 N22E054", fl[3] + " Mil:Colombian_Aerospace_Force\n", "", false},
		{"circled 2026-09", "58.5,24.5 days=1 legs=1 aircraft=1 turns=12 first=2026-09-10 last=2026-09-10 B350 -\n" +
			"22.5,54.5 days=1 legs=1 aircraft=1 turns=10 first=2026-09-10 last=2026-09-10 TEX2/mil Mil:Colombian_Aerospace_Force\n", "", true},
		{"look 2026-09-10T14Z N22E054", "day 2026-09-10 ok prod-0 5 aaaa aircraft=7 points=9 detail=1 bad=0\n" +
			"cell 2026-09-10T14Z N22E054 45 44 1 0 30 6\n" +
			"finding 2026-09-10T14Z N22E054 gps-low 2 30 706064,706132\n" +
			"evidence 706064 2026-09-10T14:33:01.16Z 22.9 55.4 36050 463.2 300.8 adsb_icao 0 0 0 3\n", "", false},
		{"look 2026-09-10T14 N00E000", "day 2026-09-10 ok prod-0 5 aaaa aircraft=7 points=9 detail=1 bad=0\n" +
			"cell 2026-09-10T14Z N00E000 not seen: no aircraft at 10,000 ft or above\n", "", false},
		{"look 2026-09-09T14 N22E054", "day 2026-09-09 notrun prod-0 5 -\n", "", true},
	} {
		var out, log bytes.Buffer
		f := strings.Fields(c.args)
		err := query(f[0], f[1:], &out, &log)
		if (err == errPartial) != c.partial || err != nil && err != errPartial {
			t.Errorf("%s: err %v", c.args, err)
		}
		if out.String() != c.out || c.log != "" && log.String() != c.log {
			t.Errorf("%s:\n%s%s", c.args, out.String(), log.String())
		}
	}
	if fetched != 1 {
		t.Errorf("day fetched %d times, want 1", fetched)
	}
	for _, bad := range []string{"find", "find soon", "find 2026-09-10..2026-09-01", "find 2026-09-10 91,0", "look 2026-09 N22E054"} {
		f := strings.Fields(bad)
		if err := query(f[0], f[1:], new(bytes.Buffer), new(bytes.Buffer)); err == nil || err == errPartial {
			t.Errorf("%s: err %v", bad, err)
		}
	}
}

// serveDays serves a record of one-line days: day, health counts, findings.
// Changing the map changes the record.
func serveDays(t *testing.T, days map[string][2]string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/days-2026/health.txt" {
			for _, d := range slices.Sorted(maps.Keys(days)) {
				fmt.Fprintf(w, "%s ok prod-0 5 aaaa %s\n", d, days[d][0])
			}
			return
		}
		d := strings.TrimSuffix(path.Base(r.URL.Path), ".tar.gz")
		if days[d][0] == "" {
			http.NotFound(w, r)
			return
		}
		z := gzip.NewWriter(w)
		tw := tar.NewWriter(z)
		for _, f := range [][2]string{{"findings.txt", days[d][1]}, {"health.txt", d + " " + days[d][0] + "\n"}} {
			tw.WriteHeader(&tar.Header{Name: d + "/" + f[0], Mode: 0o644, Size: int64(len(f[1]))})
			tw.Write([]byte(f[1]))
		}
		tw.Close()
		z.Close()
	}))
	t.Cleanup(srv.Close)
	t.Setenv("AIRWAKE_URL", srv.URL)
	t.Setenv("AIRWAKE_DAYS", t.TempDir())
}

func ask(args string) (string, error) {
	var out bytes.Buffer
	f := strings.Fields(args)
	err := query(f[0], f[1:], &out, io.Discard)
	return out.String(), err
}

// A square the record cannot hold must not be answered as a quiet one.
func TestSquareNotOnGrid(t *testing.T) {
	serveDays(t, map[string][2]string{"2026-09-10": {"aircraft=7", ""}})
	for _, sq := range []string{"N59E024", "N58E025", "N99E999", "N90E000", "N58E180", "S92E000", "S00E000", "N00W000"} {
		for _, cmd := range []string{"find 2026-09-10 ", "look 2026-09-10T14 "} {
			if out, err := ask(cmd + sq); err == nil || !strings.Contains(err.Error(), "LAT,LON") {
				t.Errorf("%s%s: printed %q, err %v", cmd, sq, out, err)
			}
		}
	}
	for _, sq := range []string{"N88E178", "S90W180", "N00E000", "S02W002"} {
		if _, err := ask("find 2026-09-10 " + sq); err != nil {
			t.Errorf("%s: %v", sq, err)
		}
	}
}

// Longitude 180 is the meridian of -180, and the pole lies in the last square.
func TestEdgeOfTheMap(t *testing.T) {
	const w180, pole = "2026-09-10T14Z N52W180 gps-low 2 30 706064,706132\n", "2026-09-10T14Z N88E010 gps-low 2 30 706064,706132\n"
	serveDays(t, map[string][2]string{"2026-09-10": {"aircraft=7", w180 + pole}})
	for at, want := range map[string]string{"52,180": w180, "52,-180": w180, "52,180,10": w180, "90,10": pole} {
		if out, err := ask("find 2026-09-10 " + at); out != want || err != nil {
			t.Errorf("%s: printed %q, err %v", at, out, err)
		}
	}
	for _, at := range []string{"nan,nan", "52,nan", "52,10,nan", "52,10,-5"} {
		if _, err := ask("find 2026-09-10 " + at); err == nil {
			t.Errorf("%s: no error", at)
		}
	}
}

// Hours are printed with a Z, so a range of two of them must be taken.
func TestRangeOfPrintedHours(t *testing.T) {
	const l = "2026-09-10T14Z N52E010 gps-low 2 30 706064,706132\n"
	serveDays(t, map[string][2]string{"2026-09-10": {"aircraft=7", l}})
	for _, when := range []string{"2026-09-10T14Z..2026-09-10T15Z", "2026-09-10T14Z..2026-09-10T15", "2026-09-10T14..2026-09-10T15Z"} {
		if out, err := ask("find " + when); out != l || err != nil {
			t.Errorf("%s: printed %q, err %v", when, out, err)
		}
	}
}

// An argument that would be dropped is refused, so the answer is never to
// another question than the one asked.
func TestSecondArgumentOfAKind(t *testing.T) {
	serveDays(t, map[string][2]string{"2026-09-09": {"aircraft=7", ""}, "2026-09-10": {"aircraft=7", ""}})
	for _, args := range []string{"find 2026-09-09 2026-09-10", "find 2026-09-10 N22E054 N58E024", "find 2026-09-10 N22E054 59,24",
		"find 2026-09-10 gps-low gps-lost", "orbits 2026-09-10 gps-low", "circled 2026-09-10 gps-low", "look 2026-09-10T14 N22E054 gps-low"} {
		if out, err := ask(args); err == nil {
			t.Errorf("%s: no error, printed %q", args, out)
		}
	}
}

// A day republished after the list of days was fetched is read, not refused.
func TestDayRepublished(t *testing.T) {
	const old, now = "2026-09-10T14Z N52E010 gps-low 2 30 706064,706132\n", "2026-09-10T14Z N52E010 gps-low 3 30 706064,706132,706133\n"
	days := map[string][2]string{"2026-09-09": {"aircraft=7", ""}, "2026-09-10": {"aircraft=7", old}}
	serveDays(t, days)
	if _, err := ask("find 2026-09-09"); err != nil {
		t.Fatal(err)
	}
	days["2026-09-10"] = [2]string{"aircraft=8", now}
	if out, err := ask("find 2026-09-09..2026-09-10"); out != now || err != nil {
		t.Errorf("printed %q, err %v", out, err)
	}
}

func TestBadURL(t *testing.T) {
	t.Setenv("AIRWAKE_URL", "http://127.0.0.1:8099 ")
	t.Setenv("AIRWAKE_DAYS", t.TempDir())
	if _, err := ask("find 2026-09-10"); err == nil || !strings.Contains(err.Error(), "invalid port") {
		t.Errorf("err %v", err)
	}
}
