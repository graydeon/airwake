package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/graydeon/airwake/internal/gps"
)

// The query commands read the published record: one DAY.tar.gz per day and a
// health.txt in release days-YEAR. Days are fetched when first asked for and
// kept, so the second question about a month needs no network.

const daysURL = "https://github.com/graydeon/airwake/releases/download"

// errPartial means the answer was printed, but not every day asked for was read
// in full. The caller exits 3, so a gap cannot pass for a quiet day.
var errPartial = errors.New("not every day was read in full")

var squareRE = regexp.MustCompile(`^[NS]\d\d[EW]\d\d\d$`)

// question is what the arguments ask, told apart by their shape.
type question struct {
	lo, hi string          // first and last hour, as 2026-09-10T00
	where  map[string]bool // squares; nil is everywhere
	signal string          // "" is both
}

func parse(args []string) (q question, err error) {
	for _, a := range args {
		switch {
		case a == "gps-lost" || a == "gps-low" || a == "gps-false":
			if q.signal != "" {
				return q, fmt.Errorf("one signal at a time, not %s and %s; leave it out for all", q.signal, a)
			}
			q.signal = a
		case q.where != nil && (squareRE.MatchString(a) || strings.Contains(a, ",")):
			return q, fmt.Errorf("%q is a second place; ask one at a time, or LAT,LON,MILES for an area", a)
		case squareRE.MatchString(a):
			if !onGrid(a) {
				return q, fmt.Errorf("%s is not a square of the record: they start at even degrees, S90 to N88 and W180 to E178; for the square holding a point, write LAT,LON", a)
			}
			q.where = map[string]bool{a: true}
		case strings.Contains(a, ","):
			if q.where, err = around(a); err != nil {
				return q, err
			}
		case q.lo != "":
			return q, fmt.Errorf("%q is a second time; write a range as FROM..TO", a)
		default:
			from, to, ranged := strings.Cut(a, "..")
			if !ranged {
				to = from
			}
			if q.lo, _, err = span(strings.TrimSuffix(from, "Z")); err != nil {
				return q, err
			}
			if _, q.hi, err = span(strings.TrimSuffix(to, "Z")); err != nil {
				return q, err
			}
		}
	}
	if q.lo == "" {
		return q, errors.New("say when: 2026, 2026-09, 2026-09-10, 2026-09-10T14 or FROM..TO")
	}
	if q.hi < q.lo {
		return q, errors.New("the range ends before it starts")
	}
	return q, nil
}

// onGrid reports whether a name shaped like a square is one of the record's.
func onGrid(name string) bool {
	lat, _ := strconv.Atoi(name[1:3])
	lon, _ := strconv.Atoi(name[4:])
	if name[0] == 'S' {
		lat = -lat
	}
	if name[3] == 'W' {
		lon = -lon
	}
	return lat%2 == 0 && lon%2 == 0 && lat >= -90 && lat <= 88 && lon >= -180 && lon <= 178 &&
		gps.Cell{Lat: lat, Lon: lon}.String() == name // not S00 or W000
}

// span gives the first and last hour of a year, month, day or hour.
func span(s string) (lo, hi string, err error) {
	const hour = "2006-01-02T15"
	for i, layout := range []string{"2006", "2006-01", "2006-01-02", hour} {
		t, err := time.Parse(layout, s)
		if err != nil {
			continue
		}
		end := [...]time.Time{t.AddDate(1, 0, 0), t.AddDate(0, 1, 0), t.AddDate(0, 0, 1), t.Add(time.Hour)}[i]
		return t.Format(hour), end.Add(-time.Hour).Format(hour), nil
	}
	return "", "", fmt.Errorf("%q is not a time, a square (N54E022), a place (LAT,LON or LAT,LON,MILES) or a signal", s)
}

// squareOf names the square holding a point. Longitude 180 is the meridian of
// -180, and the pole belongs to the square south of it.
func squareOf(lat, lon float64) string {
	even := func(x float64) int { return 2 * int(math.Floor(x/2)) }
	if lon == 180 {
		lon = -180
	}
	return gps.Cell{Lat: min(even(lat), 88), Lon: even(lon)}.String()
}

// around gives the squares of "LAT,LON" (the one holding the point) or
// "LAT,LON,MILES" (those whose centre is within that many nautical miles, and
// the one holding the point).
func around(s string) (map[string]bool, error) {
	var v []float64
	for _, f := range strings.Split(s, ",") {
		x, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil, fmt.Errorf("%q: want LAT,LON or LAT,LON,MILES", s)
		}
		v = append(v, x)
	}
	// Written so that NaN is refused too.
	if len(v) < 2 || len(v) > 3 || !(math.Abs(v[0]) <= 90 && math.Abs(v[1]) <= 180) || len(v) == 3 && !(v[2] >= 0) {
		return nil, fmt.Errorf("%q: want LAT,LON or LAT,LON,MILES", s)
	}
	set := map[string]bool{squareOf(v[0], v[1]): true}
	if len(v) == 3 {
		rad := func(d float64) float64 { return d * math.Pi / 180 }
		for lat := -90; lat < 90; lat += 2 {
			for lon := -180; lon < 180; lon += 2 {
				a, b := rad(v[0]), rad(float64(lat)+1)
				h := math.Pow(math.Sin((b-a)/2), 2) +
					math.Cos(a)*math.Cos(b)*math.Pow(math.Sin(rad(float64(lon)+1-v[1])/2), 2)
				if 2*3440.065*math.Asin(math.Sqrt(h)) <= v[2] {
					set[gps.Cell{Lat: lat, Lon: lon}.String()] = true
				}
			}
		}
	}
	return set, nil
}

// match reports whether a line of findings.txt or cells.txt is asked for.
// Fields 1 and 2 of both are hour and square.
func (q question) match(f []string) bool {
	return len(f) >= 3 && f[0][:13] >= q.lo && f[0][:13] <= q.hi && (q.where == nil || q.where[f[1]])
}

// store is the local copy of the record.
type store struct {
	dir, url string
	log      io.Writer
	health   map[string]map[string]string // year, day: line of health.txt
}

func open(log io.Writer) (*store, error) {
	s := &store{os.Getenv("AIRWAKE_DAYS"), os.Getenv("AIRWAKE_URL"), log, map[string]map[string]string{}}
	if s.url == "" {
		s.url = daysURL
	}
	if s.dir == "" {
		c, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("%w; set AIRWAKE_DAYS to a directory", err)
		}
		s.dir = filepath.Join(c, "airwake", "days")
	}
	return s, nil
}

// fetch downloads a file of the record, trying six times, each from the first
// byte. Some connections to GitHub crawl for as long as they live while a new
// one is fast, so the first three tries are given up when hurry brings less
// than 1 MB. The others take any speed, for slow lines, but not patience
// without a byte.
func (s *store) fetch(name, to string) (err error) {
	for try := 0; try < 6; try++ {
		window, least := hurry, 1<<20
		if try >= 3 {
			window, least = patience, 1
		}
		if err = s.fetch1(name, to, window, least); err == nil || errors.Is(err, errGone) {
			break
		}
		// HTTP/2 would send the next try down the same connection. Closing the
		// idle ones is not enough: the one just given up can still count as busy.
		http.DefaultClient = freshClient()
	}
	return err
}

// freshClient is the default client with no connections yet.
func freshClient() *http.Client {
	t, ok := http.DefaultClient.Transport.(*http.Transport)
	if !ok {
		t = http.DefaultTransport.(*http.Transport)
	}
	return &http.Client{Transport: t.Clone()}
}

var hurry, patience = 10 * time.Second, 30 * time.Second

var errGone = errors.New("not there")

func (s *store) fetch1(name, to string, window time.Duration, least int) (err error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = fmt.Errorf("%s/%s: no data for %s", s.url, name, window)
		}
	}()
	stall := time.AfterFunc(window, cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", s.url+"/"+name, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return fmt.Errorf("%s/%s: %w", s.url, name, errGone)
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s/%s: %s", s.url, name, resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o777); err != nil {
		return err
	}
	// A name of its own: another airwake may be fetching the same file. One
	// that was killed leaves its part behind.
	parts, _ := filepath.Glob(to + ".*.part")
	for _, p := range parts {
		if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > time.Hour {
			os.Remove(p)
		}
	}
	part := to + "." + rand.Text() + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	got := 0
	for buf := make([]byte, 1<<16); err == nil; {
		var n int
		n, err = resp.Body.Read(buf)
		if got += n; got >= least {
			got = 0
			stall.Reset(window)
		}
		if _, werr := f.Write(buf[:n]); werr != nil {
			err = werr
		}
	}
	if cerr := f.Close(); err == io.EOF {
		err = cerr
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, to)
}

// day gives the health line of a day, or "" if the record does not list it, and
// the path of its results if it has any.
func (s *store) day(day string) (line, p string, err error) {
	for _, age := range []time.Duration{time.Hour, 0} {
		if line, err = s.line(day, age); err != nil {
			return "", "", err
		}
		if f := strings.Fields(line); len(f) < 2 || f[1] != "ok" && f[1] != "thin" {
			return line, "", nil
		}
		if p, err = s.archive(day, line); !errors.Is(err, errOther) {
			break
		}
		delete(s.health, day[:4]) // the day may have been published again since the list was fetched
	}
	return line, p, err
}

// line gives the health line of a day, or "" if the record does not list it.
// health.txt is fetched again when the copy is older than age.
func (s *store) line(day string, age time.Duration) (string, error) {
	year := day[:4]
	if s.health[year] == nil {
		p := filepath.Join(s.dir, year, "health.txt")
		st, err := os.Stat(p)
		if err != nil || time.Since(st.ModTime()) > age {
			if ferr := s.fetch("days-"+year+"/health.txt", p); ferr != nil {
				if err != nil {
					return "", fmt.Errorf("no list of days for %s: %w", year, ferr)
				}
				fmt.Fprintf(s.log, "airwake: using the list of days from %s: %v\n", st.ModTime().Format("2006-01-02 15:04"), ferr)
			}
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		s.health[year] = map[string]string{}
		for _, l := range strings.Split(string(b), "\n") {
			if d, _, ok := strings.Cut(l, " "); ok {
				s.health[year][d] = l
			}
		}
	}
	return s.health[year][day], nil
}

var errOther = errors.New("not the day in the list")

// archive gives the path of a day's results, fetching them if the local copy
// is missing or was made from another health line (an older engine, say).
func (s *store) archive(day, line string) (string, error) {
	p := filepath.Join(s.dir, day[:4], day+".tar.gz")
	if b, err := os.ReadFile(p + ".line"); err == nil && string(b) == line {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	fmt.Fprintln(s.log, "airwake: fetching", day)
	if err := s.fetch("days-"+day[:4]+"/"+day+".tar.gz", p); err != nil {
		return "", err
	}
	var inner string
	if err := readDay(p, map[string]func(string){"health.txt": func(l string) { inner = l }}); err != nil {
		return "", fmt.Errorf("%s: %w", p, err)
	}
	if f := strings.Fields(line); len(f) < 6 || inner != day+" "+strings.Join(f[5:], " ") {
		return "", fmt.Errorf("%s holds %q, but the list of days says %q: %w", p, inner, line, errOther)
	}
	return p, os.WriteFile(p+".line", []byte(line), 0o666)
}

// readDay hands each line of the named files in a day's archive to its function.
func readDay(p string, fns map[string]func(string)) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for tr := tar.NewReader(z); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		fn := fns[path.Base(h.Name)]
		if fn == nil {
			continue
		}
		sc := bufio.NewScanner(tr)
		sc.Buffer(nil, 1<<26)
		for sc.Scan() {
			fn(sc.Text())
		}
		if err := sc.Err(); err != nil {
			return err
		}
	}
}

// each reads the days of q, oldest first, and then says on log which days
// were read and which were not. It returns errPartial unless all were ok.
func (s *store) each(q question, fns map[string]func(string)) error {
	first, _ := time.Parse("2006-01-02", q.lo[:10])
	last, _ := time.Parse("2006-01-02", q.hi[:10])
	asked, read := 0, 0
	engines, gaps := map[string]int{}, map[string][]string{}
	for t := first; !t.After(last); t = t.AddDate(0, 0, 1) {
		day := t.Format("2006-01-02")
		line, p, err := s.day(day)
		if err != nil {
			return err
		}
		asked++
		f := append(strings.Fields(line), "unlisted", "unlisted")
		if f[1] != "ok" {
			gaps[f[1]] = append(gaps[f[1]], day)
		}
		if f[1] != "ok" && f[1] != "thin" {
			continue
		}
		if err := readDay(p, fns); err != nil {
			return err
		}
		read++
		engines[f[4]]++
	}
	fmt.Fprintf(s.log, "days asked=%d read=%d", asked, read)
	for _, e := range slices.Sorted(maps.Keys(engines)) {
		fmt.Fprintf(s.log, " engine %s=%d", e, engines[e])
	}
	fmt.Fprintln(s.log)
	for _, status := range slices.Sorted(maps.Keys(gaps)) {
		note := "not read"
		if status == "thin" {
			note = "read, but not a quiet day"
		}
		fmt.Fprintf(s.log, "%s (%s): %s\n", status, note, runs(gaps[status]))
	}
	if len(gaps) > 0 {
		return errPartial
	}
	return nil
}

// runs writes sorted days as runs: 2026-01-01..2026-01-05 2026-02-03.
func runs(days []string) string {
	var b []string
	for i := 0; i < len(days); {
		j := i
		for t, _ := time.Parse("2006-01-02", days[i]); j+1 < len(days) && days[j+1] == t.AddDate(0, 0, j+1-i).Format("2006-01-02"); j++ {
		}
		if j > i {
			b = append(b, days[i]+".."+days[j])
		} else {
			b = append(b, days[i])
		}
		i = j + 1
	}
	return strings.Join(b, " ")
}

// find prints the finding lines asked for.
func find(s *store, q question, out io.Writer) error {
	w := bufio.NewWriter(out)
	err := s.each(q, map[string]func(string){"findings.txt": func(l string) {
		if f := strings.Fields(l); q.match(f) && (q.signal == "" || f[2] == q.signal) {
			fmt.Fprintln(w, l)
		}
	}})
	w.Flush()
	return err
}

// An orbit is a flight leg that went round at least orbitTurns times, climbed
// to orbitAlt feet or more and never went further than orbitFar nautical miles
// from its first point.
const (
	orbitTurns = 10
	orbitAlt   = 10000
	orbitFar   = 40
)

// eachOrbit hands fn the fields of each line of flights.txt that is an orbit
// asked for. WHEN is matched against the leg's first hour and WHERE against
// the square of its first point.
func (s *store) eachOrbit(q question, fn func(l string, f []string, lat, lon, turns float64)) error {
	return s.each(q, map[string]func(string){"flights.txt": func(l string) {
		f := strings.Fields(l)
		if len(f) < 16 || len(f[1]) < 13 || f[1][:13] < q.lo || f[1][:13] > q.hi {
			return
		}
		turns, _ := strconv.ParseFloat(f[15], 64)
		top, _ := strconv.Atoi(f[11]) // "ground" is 0
		far, _ := strconv.ParseFloat(f[14], 64)
		lat, err1 := strconv.ParseFloat(f[2], 64)
		lon, err2 := strconv.ParseFloat(f[3], 64)
		if math.Abs(turns) < orbitTurns || top < orbitAlt || far > orbitFar || err1 != nil || err2 != nil {
			return
		}
		if q.where == nil || q.where[squareOf(lat, lon)] {
			fn(l, f, lat, lon, math.Abs(turns))
		}
	}})
}

// operators.txt names who flies an aircraft, for military, government and
// police aircraft only: hex, kind, name. See operators/update.
//
//go:embed operators.txt
var operatorsTxt string

// operator gives "Kind:Name" for a hex, or "-" when the list does not hold it.
var operator = func() func(hex string) string {
	load := sync.OnceValue(func() map[string]string {
		m := map[string]string{}
		for l := range strings.Lines(operatorsTxt) {
			if f := strings.Fields(l); len(f) == 3 && f[0] != "#" {
				m[f[0]] = f[1] + ":" + f[2]
			}
		}
		return m
	})
	return func(hex string) string {
		if o := load()[hex]; o != "" {
			return o
		}
		return "-"
	}
}()

// orbits prints the lines of flights.txt that are orbits, each followed by
// its operator.
func orbits(s *store, q question, out io.Writer) error {
	w := bufio.NewWriter(out)
	err := s.eachOrbit(q, func(l string, f []string, _, _, _ float64) { fmt.Fprintln(w, l, operator(f[0])) })
	w.Flush()
	return err
}

// circled prints one line for each place orbits began from, most days first.
// A place is the first point rounded to a tenth of a degree.
func circled(s *store, q question, out io.Writer) error {
	type place struct {
		days, aircraft, types, ops map[string]bool
		legs                       int
		turns                      float64
	}
	all := map[string]*place{}
	err := s.eachOrbit(q, func(_ string, f []string, lat, lon, turns float64) {
		k := fmt.Sprintf("%.1f,%.1f", math.Round(lat*10)/10+0, math.Round(lon*10)/10+0)
		p := all[k]
		if p == nil {
			p = &place{days: map[string]bool{}, aircraft: map[string]bool{}, types: map[string]bool{}, ops: map[string]bool{}}
			all[k] = p
		}
		t := f[9]
		if f[10] == "mil" {
			t += "/mil"
		}
		p.days[f[1][:10]], p.aircraft[f[0]], p.types[t] = true, true, true
		if o := operator(f[0]); o != "-" {
			p.ops[o] = true
		}
		p.legs++
		p.turns += turns
	})
	keys := slices.Sorted(maps.Keys(all))
	sort.SliceStable(keys, func(i, j int) bool {
		a, b := all[keys[i]], all[keys[j]]
		if len(a.days) != len(b.days) {
			return len(a.days) > len(b.days)
		}
		return a.turns/float64(a.legs) > b.turns/float64(b.legs)
	})
	w := bufio.NewWriter(out)
	for _, k := range keys {
		p := all[k]
		days := slices.Sorted(maps.Keys(p.days))
		ops := strings.Join(slices.Sorted(maps.Keys(p.ops)), ",")
		if ops == "" {
			ops = "-"
		}
		fmt.Fprintf(w, "%s days=%d legs=%d aircraft=%d turns=%.0f first=%s last=%s %s %s\n", k, len(days), p.legs,
			len(p.aircraft), p.turns/float64(p.legs), days[0], days[len(days)-1], strings.Join(slices.Sorted(maps.Keys(p.types)), ","), ops)
	}
	w.Flush()
	return err
}

// places prints one line for each square with a finding, most hours first.
func places(s *store, q question, out io.Writer) error {
	type place struct {
		hours, days, aircraft map[string]bool
		seen                  int
	}
	all := map[string]*place{}
	seen := map[string]int{}
	err := s.each(q, map[string]func(string){
		"findings.txt": func(l string) {
			f := strings.Fields(l)
			if !q.match(f) || q.signal != "" && f[2] != q.signal {
				return
			}
			p := all[f[1]]
			if p == nil {
				p = &place{map[string]bool{}, map[string]bool{}, map[string]bool{}, 0}
				all[f[1]] = p
			}
			p.hours[f[0]], p.days[f[0][:10]] = true, true
			if len(f) > 5 {
				for _, a := range strings.Split(f[5], ",") {
					p.aircraft[a] = true
				}
			}
		},
		"cells.txt": func(l string) {
			if f := strings.Fields(l); q.match(f) {
				seen[f[1]]++
			}
		},
	})
	names := slices.Collect(maps.Keys(all))
	sort.Slice(names, func(i, j int) bool {
		a, b := len(all[names[i]].hours), len(all[names[j]].hours)
		return a > b || a == b && names[i] < names[j]
	})
	for _, n := range names {
		p := all[n]
		hours := slices.Sorted(maps.Keys(p.hours))
		fmt.Fprintf(out, "%s hours=%d seen=%d days=%d aircraft=%d first=%s last=%s\n",
			n, len(hours), seen[n], len(p.days), len(p.aircraft), hours[0], hours[len(hours)-1])
	}
	return err
}

// look prints all the record holds on one square and hour: the day's health
// line, the square's counts, its findings and their evidence.
func look(s *store, q question, out io.Writer) error {
	if q.lo != q.hi || len(q.where) != 1 {
		return errors.New("look wants one hour and one square: airwake look 2026-09-10T14 N22E054")
	}
	line, _, err := s.day(q.lo[:10])
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "day", line)
	hour, _ := time.Parse("2006-01-02T15", q.lo)
	from, to := hour.Add(-time.Hour).Format("2006-01-02T15"), hour.Add(time.Hour).Format("2006-01-02T15")
	hit, cell := map[string]bool{}, false
	var evidence []string // evidence.txt comes before findings.txt in the archive
	w := bufio.NewWriter(out)
	err = s.each(q, map[string]func(string){
		"cells.txt": func(l string) {
			if q.match(strings.Fields(l)) {
				cell = true
				fmt.Fprintln(w, "cell", l)
			}
		},
		"findings.txt": func(l string) {
			if f := strings.Fields(l); q.match(f) {
				fmt.Fprintln(w, "finding", l)
				for _, a := range strings.Split(f[len(f)-1], ",") {
					hit[a] = true
				}
			}
		},
		"evidence.txt": func(l string) {
			if f := strings.Fields(l); len(f) > 1 && len(f[1]) >= 13 && f[1][:13] >= from && f[1][:13] <= to {
				evidence = append(evidence, l)
			}
		},
	})
	for _, l := range evidence {
		if a, _, _ := strings.Cut(l, " "); hit[a] {
			fmt.Fprintln(w, "evidence", l)
		}
	}
	if !cell && (err == nil || err == errPartial) && strings.Contains(line, " ok ") {
		fmt.Fprintln(w, "cell", q.lo+"Z", slices.Collect(maps.Keys(q.where))[0], "not seen: no aircraft at 10,000 ft or above")
	}
	w.Flush()
	return err
}
