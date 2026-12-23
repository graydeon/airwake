package trace

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
)

// parse reads an unpacked trace file token by token.
func (d *decoder) parse(text []byte) (*Aircraft, error) {
	if d.names == nil {
		d.names = map[string]string{}
	}
	clear(d.names)
	d.err = nil
	d.js.Reset(bytes.NewBuffer(text), jsontext.AllowDuplicateNames(true))
	a := &d.a
	*a = Aircraft{Start: math.NaN(), Points: a.Points[:0]}
	hasTrace := false

	for d.open('{'); d.more(); {
		switch string(d.value()) {
		case `"icao"`:
			a.ICAO = d.str()
		case `"r"`:
			a.Reg = d.str()
		case `"t"`:
			a.Type = d.str()
		case `"dbFlags"`:
			a.DBFlags = d.integer()
		case `"timestamp"`:
			a.Start = d.num()
		case `"trace"`:
			hasTrace = true
			for d.open('['); d.more(); {
				a.Points = append(a.Points, Point{})
				d.point(&a.Points[len(a.Points)-1])
			}
		default:
			d.value()
		}
	}
	if d.err != nil {
		return nil, fmt.Errorf("json: %w", d.err)
	}
	if _, err := d.js.ReadToken(); err != io.EOF {
		return nil, errors.New("json: text after the end")
	}
	if a.ICAO == "" || math.IsNaN(a.Start) || !hasTrace {
		return nil, errors.New("json: no icao, timestamp or trace")
	}
	return a, nil
}

func (d *decoder) point(p *Point) {
	nan := math.NaN()
	*p = Point{Alt: nan, NIC: nan, RC: nan, NACp: nan, SIL: nan}
	d.open('[')
	p.T, p.Lat, p.Lon = d.num(), d.num(), d.num()
	if d.js.PeekKind() == '"' {
		if d.str() != "ground" {
			d.fail(errors.New("altitude is not a number or ground"))
		}
		p.Ground = true
	} else {
		p.Alt = d.num()
	}
	p.GS, p.Track, p.Flags, p.VRate = d.num(), d.num(), d.integer(), d.num()
	if d.js.PeekKind() == '{' {
		p.HasDetail = true
		for d.open('{'); d.more(); {
			switch string(d.value()) {
			case `"nic"`:
				p.NIC = d.num()
			case `"rc"`:
				p.RC = d.num()
			case `"nac_p"`:
				p.NACp = d.num()
			case `"sil"`:
				p.SIL = d.num()
			case `"flight"`:
				p.Flight = d.str()
			case `"squawk"`:
				p.Squawk = d.str()
			default:
				d.value()
			}
		}
	} else {
		d.num() // null
	}
	p.Src = d.str()
	p.GeomAlt, p.GeomRate, p.IAS, p.Roll = d.num(), d.num(), d.num(), d.num()
	for d.more() { // room for fields readsb may add
		d.value()
	}
}

// The first error stays in d.err and ends every loop. After it, the readers
// below return NaN or nothing.

func (d *decoder) fail(err error) {
	if d.err == nil {
		d.err = err
	}
}

func (d *decoder) open(k jsontext.Kind) {
	if d.js.PeekKind() != k && d.err == nil {
		d.fail(fmt.Errorf("no %s at byte %d", k, d.js.InputOffset()))
	}
	if d.err == nil {
		d.js.ReadToken()
	}
}

// more reports whether the open list or object has another item, and steps
// over its end when it has none.
func (d *decoder) more() bool {
	if d.err != nil {
		return false
	}
	switch d.js.PeekKind() {
	case ']', '}':
		d.js.ReadToken()
		return false
	}
	return true
}

func (d *decoder) value() []byte {
	if d.err != nil {
		return nil
	}
	v, err := d.js.ReadValue()
	if err != nil {
		d.fail(err)
	}
	return v
}

// num reads a number, or null as NaN.
func (d *decoder) num() float64 {
	if d.err != nil {
		return math.NaN()
	}
	t, err := d.js.ReadToken()
	switch {
	case err != nil:
		d.fail(err)
	case t.Kind() == '0':
		f, err := t.Float()
		if err != nil {
			d.fail(err)
		}
		return f
	case t.Kind() != 'n':
		d.fail(fmt.Errorf("no number at byte %d", d.js.InputOffset()))
	}
	return math.NaN()
}

// integer reads a whole number, or null as 0.
func (d *decoder) integer() int {
	f := d.num()
	if math.IsNaN(f) {
		return 0
	}
	return int(f)
}

// str reads a string, or null as "". Equal strings in one file share memory.
func (d *decoder) str() string {
	raw := d.value()
	if string(raw) == "null" || d.err != nil {
		return ""
	}
	if s, ok := d.names[string(raw)]; ok {
		return s
	}
	s, err := jsontext.AppendUnquote(nil, raw)
	if err != nil {
		d.fail(err)
	}
	d.names[string(raw)] = string(s)
	return string(s)
}
