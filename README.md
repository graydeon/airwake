# airwake

airwake reads the open history of aircraft flights and publishes a record of what it finds: GPS interference first, other patterns later. Each finding is one line that anyone can check against the public archive with the same tool. It is built to be driven by agents through its command line.

The first piece is built: a reader that streams one archive day. The detectors are not.

## Read a day

Needs Go 1.27. The program is one static binary and does not need AVX.

    CGO_ENABLED=0 go install ./cmd/airwake
    cat v2026.12.21-planes-readsb-prod-0.tar.a? | airwake health

    2026-12-21 aircraft=61736 points=94295739 detail=23584716 bad=0

`detail` counts the points that carry a detail object (accuracy fields, flight number, squawk). `bad` counts trace files that could not be read; standard error names them. If the tar is cut off or damaged, `airwake` prints no line and exits with status 1.

### Speed

The whole prod day of 2026-12-21, 3.46 GB of tar through a pipe, limited to 4 cores of a Ryzen 7 2700X on a machine doing other work. One run each, 2026-12-22.

| Reader | Wall time | CPU time | Peak memory |
|---|---|---|---|
| airwake, `encoding/json/jsontext` | 76 s | 277 s | 149 MB |
| the same with a hand-written JSON scanner | 60 s | 196 s | 161 MB |
| plain Python, 4-core GitHub runner | 104 s | | |
| plain Python, 12 threads on the same Ryzen | 99 s | | |

airwake uses the standard library decoder: the hand-written scanner saved 16 s a day, which does not pay for keeping a JSON parser of our own.

## Data

Flight history comes from [adsb.lol](https://adsb.lol) `globe_history`, made available under the [Open Database License 1.0](https://opendatacommons.org/licenses/odbl/1-0/) by the adsb.lol feeders. airwake keeps no copy of the archive: it streams one day at a time and keeps only findings, the points that support them, and a small summary of the day.

## What it publishes about aircraft

Lines carry the aircraft's ICAO hex, as the source archive does. airwake adds no owner names and does not follow individual aircraft.
