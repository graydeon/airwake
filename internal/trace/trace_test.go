package trace

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
)

// testdata/day.tar holds five whole files cut from 2026-12-21: two airliners,
// an airport beacon and two TIS-B tracks. Python counts 192 points in it, 50
// with a detail object.
func fixture(t *testing.T) []byte {
	day, err := os.ReadFile("testdata/day.tar")
	if err != nil {
		t.Fatal(err)
	}
	return day
}

// unpack returns the text of each trace file in day.
func unpack(t *testing.T, day []byte) map[string][]byte {
	texts := map[string][]byte{}
	err := walk(bytes.NewReader(day), func(h *tar.Header, r io.Reader) error {
		if !strings.Contains(h.Name, "trace_full_") {
			return nil
		}
		gz, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		text, err := io.ReadAll(gz)
		name := strings.TrimSuffix(h.Name[strings.LastIndex(h.Name, "_")+1:], ".json")
		texts[name] = text
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return texts
}

func TestRead(t *testing.T) {
	day := fixture(t)
	texts := unpack(t, day)
	var mu sync.Mutex
	seen := 0
	// One byte at a time is the slowest pipe there is.
	st, err := Read(iotest.OneByteReader(bytes.NewReader(day)), 3, func(a *Aircraft) {
		mu.Lock()
		defer mu.Unlock()
		seen++
		want, err := parseStd(texts[a.ICAO])
		if err != nil {
			t.Error(a.ICAO, err)
			return
		}
		// Printed, because NaN is not equal to itself.
		if g, w := fmt.Sprintf("%#v", *a), fmt.Sprintf("%#v", *want); g != w {
			t.Errorf("%s differs from encoding/json:\n%s\n%s", a.ICAO, g, w)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != 5 || st.Aircraft != 5 || st.Points != 192 || st.Detail != 50 || len(st.Bad) != 0 || st.Starts[1797811200] != 5 {
		t.Errorf("seen %d, %+v", seen, st)
	}
}

func TestCutTar(t *testing.T) {
	day := fixture(t)
	data := len(bytes.TrimRight(day, "\x00"))
	whole := (data+511)/512*512 + 1024 // the end marker is two blocks of zeros
	for n := 0; n <= len(day); n += 256 {
		_, err := Read(bytes.NewReader(day[:n]), 2, nil)
		if (err == nil) != (n >= whole) {
			t.Errorf("cut to %d of %d bytes: err = %v", n, whole, err)
		}
	}
	if _, err := Read(bytes.NewReader(append(day, day...)), 2, nil); err == nil {
		t.Error("two days in one stream: no error")
	}
}

func TestBadFile(t *testing.T) {
	var day bytes.Buffer
	w := tar.NewWriter(&day)
	add := func(name string, body []byte) {
		w.WriteHeader(&tar.Header{Name: "./traces/00/trace_full_" + name + ".json", Mode: 0o644, Size: int64(len(body))})
		w.Write(body)
	}
	pack := func(s string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		io.WriteString(z, s)
		z.Close()
		return b.Bytes()
	}
	good := pack(`{"icao":"a","timestamp":0,"trace":[[1,2,3,"ground",null,null,0,null,null,"mlat",null,null,null,null]]}`)
	flipped := bytes.Clone(good)
	flipped[len(flipped)/2] ^= 1
	add("good", good)
	add("cut", good[:len(good)-9])
	add("flipped", flipped)
	add("empty", nil)
	add("plain", []byte("{}"))
	add("short", pack(`{"icao":"a","timestamp":0,"trace":[[1,2,3]]}`))
	add("good2", good)
	w.Close()
	st, err := Read(&day, 2, nil)
	if err != nil || st.Aircraft != 2 || st.Points != 2 || len(st.Bad) != 5 {
		t.Errorf("%+v, %v", st, err)
	}
}

// Damaged text must give an error or a value, never a panic or a hang.
func TestDamagedText(t *testing.T) {
	for name, text := range unpack(t, fixture(t)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var d decoder
			text = bytes.TrimSpace(text)
			if _, err := d.parse(text); err != nil {
				t.Fatal(err)
			}
			text = text[:min(len(text), 3000)]
			for n := range text {
				if _, err := d.parse(text[:n]); err == nil {
					t.Fatalf("cut to %d bytes: no error", n)
				}
				for _, c := range []byte("\"\\[]{},:0n ") {
					was := text[n]
					text[n] = c
					d.parse(text)
					text[n] = was
				}
			}
		})
	}
}
