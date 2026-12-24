package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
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
			"aaa444 2026-09-10T15:00:00Z 22.5 54.5 9000 2026-09-10T16:00:00Z 22.6 54.6 9000 TEX2 mil 15000 900 300 20 10.0\n",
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
		{"orbits 2026-09-10", strings.Join(strings.SplitAfter(files["flights.txt"], "\n")[0:1], "") + strings.SplitAfter(files["flights.txt"], "\n")[3], "", false},
		{"orbits 2026-09-10T14", strings.SplitAfter(files["flights.txt"], "\n")[0], "", false},
		{"orbits 2026-09-10 N22E054", strings.SplitAfter(files["flights.txt"], "\n")[3], "", false},
		{"circled 2026-09", "58.5,24.5 days=1 legs=1 aircraft=1 turns=12 first=2026-09-10 last=2026-09-10 B350\n" +
			"22.5,54.5 days=1 legs=1 aircraft=1 turns=10 first=2026-09-10 last=2026-09-10 TEX2/mil\n", "", true},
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
