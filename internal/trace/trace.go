// Package trace reads one day of the adsb.lol globe_history archive as a
// stream. It never needs the day on disk and holds only a few files in memory.
package trace

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"
)

// Aircraft is one trace_full file.
type Aircraft struct {
	ICAO      string // hex; starts with "~" when it is not an ICAO address
	Reg, Type string // empty when the archive has none
	DBFlags   int
	Start     float64 // Unix seconds that Point.T counts from
	Points    []Point
}

// Point is one position. A number that is null or absent is NaN, so any
// comparison with it is false; test it with math.IsNaN.
type Point struct {
	T, Lat, Lon float64 // T is seconds after Aircraft.Start
	Alt         float64 // barometric feet; NaN on the ground
	Ground      bool
	GS, Track   float64
	Flags       int // FlagStale, FlagNewLeg and others
	VRate       float64
	Src         string // position source: adsb_icao, mlat, other, ...
	GeomAlt     float64
	GeomRate    float64
	IAS, Roll   float64

	// The detail object is on about a quarter of the points. Without one,
	// HasDetail is false and the fields below are NaN or empty.
	HasDetail          bool
	NIC, RC, NACp, SIL float64
	Flight, Squawk     string // as in the archive; Flight is padded with spaces
}

// Bits of Point.Flags.
const (
	FlagStale  = 1
	FlagNewLeg = 2
)

// Stats counts what Read saw. Files in Bad are in no other count.
type Stats struct {
	Aircraft, Points, Detail int
	Starts                   map[float64]int // aircraft per Aircraft.Start; a sound day has one
	Bad                      []string        // unreadable trace files, "name: reason"
}

// A trace file over these sizes is counted as bad, so one damaged header or
// gzip bomb cannot take all memory. The largest of 2026-12-21 is 0.6 MB, 5 MB
// unpacked.
const (
	maxPacked   = 64 << 20
	maxUnpacked = 512 << 20
)

type file struct {
	name string
	data *bytes.Buffer
}

// Read reads a day's tar from r and calls fn once for each aircraft, in no
// fixed order. fn runs on several goroutines at once, and must not keep the
// Aircraft or its Points after it returns. fn may be nil.
//
// A damaged trace file is listed in Stats.Bad and does not stop the read. An
// error means the tar itself was damaged or cut off, so the counts are short.
func Read(r io.Reader, workers int, fn func(*Aircraft)) (Stats, error) {
	st := Stats{Starts: map[float64]int{}}
	var mu sync.Mutex // guards st
	var wg sync.WaitGroup
	workers = max(workers, 1)
	files := make(chan file, workers)
	bufs := sync.Pool{New: func() any { return new(bytes.Buffer) }}

	for range workers {
		wg.Go(func() {
			var d decoder
			for f := range files {
				a, err := d.decode(f.data)
				bufs.Put(f.data)
				if err == nil && fn != nil {
					fn(a)
				}
				mu.Lock()
				if err != nil {
					st.Bad = append(st.Bad, f.name+": "+err.Error())
				} else {
					st.Aircraft++
					st.Starts[a.Start]++
					st.Points += len(a.Points)
					for i := range a.Points {
						if a.Points[i].HasDetail {
							st.Detail++
						}
					}
				}
				mu.Unlock()
			}
		})
	}

	err := walk(r, func(h *tar.Header, body io.Reader) error {
		dir, base := path.Split(h.Name)
		if h.Typeflag != tar.TypeReg || !strings.HasPrefix(base, "trace_full_") || !strings.Contains(dir, "traces/") {
			return nil
		}
		if h.Size > maxPacked {
			mu.Lock()
			st.Bad = append(st.Bad, fmt.Sprintf("%s: %d bytes is too large", h.Name, h.Size))
			mu.Unlock()
			return nil
		}
		buf := bufs.Get().(*bytes.Buffer)
		buf.Reset()
		if _, err := buf.ReadFrom(body); err != nil {
			return err
		}
		files <- file{h.Name, buf}
		return nil
	})
	close(files)
	wg.Wait()
	return st, err
}

// walk calls fn for every entry of a tar, and fails unless the tar is whole.
// archive/tar accepts input that stops cleanly between two entries, so walk
// also looks for the end marker, two blocks of zeros.
func walk(r io.Reader, fn func(*tar.Header, io.Reader) error) error {
	z := &zeroTail{r: r}
	tr := tar.NewReader(z)
	for {
		z.n = 0
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar: %w", err)
		}
		if err := fn(h, tr); err != nil {
			return fmt.Errorf("tar: %s: %w", h.Name, err)
		}
		if _, err := io.Copy(io.Discard, tr); err != nil {
			return fmt.Errorf("tar: %s: %w", h.Name, err)
		}
	}
	// Padding of the last entry is under one block, so 1024 needs the marker.
	if z.n < 1024 {
		return errors.New("tar: cut off: no end marker")
	}
	before := z.n
	n, err := io.Copy(io.Discard, z)
	if err != nil {
		return fmt.Errorf("tar: %w", err)
	}
	if z.n != before+int(n) {
		return errors.New("tar: data after the end marker")
	}
	return nil
}

// zeroTail counts the zero bytes at the end of what has been read so far.
type zeroTail struct {
	r io.Reader
	n int
}

func (z *zeroTail) Read(p []byte) (int, error) {
	n, err := z.r.Read(p)
	tail := n - len(bytes.TrimRight(p[:n], "\x00"))
	if tail < n {
		z.n = 0
	}
	z.n += tail
	return n, err
}

// decoder holds the buffers one worker reuses from file to file.
type decoder struct {
	gz    gzip.Reader
	text  bytes.Buffer
	a     Aircraft
	js    jsontext.Decoder
	err   error             // first JSON error in this file
	names map[string]string // strings seen in this file
}

func (d *decoder) decode(packed io.Reader) (*Aircraft, error) {
	if err := d.gz.Reset(packed); err != nil {
		return nil, fmt.Errorf("gzip: %w", noEOF(err))
	}
	d.text.Reset()
	n, err := d.text.ReadFrom(io.LimitReader(&d.gz, maxUnpacked+1))
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	if n > maxUnpacked {
		return nil, errors.New("gzip: unpacks to too much")
	}
	return d.parse(d.text.Bytes())
}

func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
