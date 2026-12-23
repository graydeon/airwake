package trace

import (
	"encoding/json"
	"math"
)

// parseStd reads a trace file with json.Unmarshal: about ten times slower than
// decoder.parse and written separately, so the tests can compare the two.
func parseStd(text []byte) (*Aircraft, error) {
	var f struct {
		ICAO      string  `json:"icao"`
		R         string  `json:"r"`
		T         string  `json:"t"`
		DBFlags   int     `json:"dbFlags"`
		Timestamp float64 `json:"timestamp"`
		Trace     []stdPoint
	}
	if err := json.Unmarshal(text, &f); err != nil {
		return nil, err
	}
	a := &Aircraft{ICAO: f.ICAO, Reg: f.R, Type: f.T, DBFlags: f.DBFlags, Start: f.Timestamp}
	for _, p := range f.Trace {
		a.Points = append(a.Points, Point(p))
	}
	return a, nil
}

type stdPoint Point

func (p *stdPoint) UnmarshalJSON(b []byte) error {
	var t, lat, lon, gs, track, vrate, geomAlt, geomRate, ias, roll *float64
	var alt any
	var flags int
	var src string
	var det *struct {
		NIC, RC        *float64
		NACp           *float64 `json:"nac_p"`
		SIL            *float64
		Flight, Squawk string
	}
	v := []any{&t, &lat, &lon, &alt, &gs, &track, &flags, &vrate, &det, &src, &geomAlt, &geomRate, &ias, &roll}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	num := func(f *float64) float64 {
		if f == nil {
			return math.NaN()
		}
		return *f
	}
	nan := math.NaN()
	*p = stdPoint{T: num(t), Lat: num(lat), Lon: num(lon), Alt: nan, Ground: alt == "ground", GS: num(gs), Track: num(track),
		Flags: flags, VRate: num(vrate), Src: src, GeomAlt: num(geomAlt), GeomRate: num(geomRate), IAS: num(ias), Roll: num(roll),
		NIC: nan, RC: nan, NACp: nan, SIL: nan}
	if f, ok := alt.(float64); ok {
		p.Alt = f
	}
	if det != nil {
		p.HasDetail = true
		p.NIC, p.RC, p.NACp, p.SIL = num(det.NIC), num(det.RC), num(det.NACp), num(det.SIL)
		p.Flight, p.Squawk = det.Flight, det.Squawk
	}
	return nil
}
