# airwake

airwake is a record of where and when aircraft had trouble with GPS, hour by hour for 2025 and 2026, and a command line tool to ask it. Every finding names the aircraft and keeps the evidence, so you can check it or make it again from the public flight archive.

It is for people who must say what happened to GPS at a place and hour, and show why they think so: researchers, reporters, pilots looking back at a flight.

![airwake: flight trails draw an aircraft seen from above, and one edge of a wing turns to red dots](docs/airwake.gif)

<sub>A drawing, not data. The finding below is real. The record contains information from [adsb.lol](https://adsb.lol) `globe_history`, made available under the [ODbL](https://opendatacommons.org/licenses/odbl/1-0/).</sub>

Install on Linux amd64 ([other systems](#install)), then ask for that finding:

    curl -sSfLo airwake https://github.com/graydeon/airwake/releases/latest/download/airwake-linux-amd64
    chmod +x airwake && sudo mv airwake /usr/local/bin/
    airwake find 2026-09-23T07 N34W118 gps-lost

For a map of a day, use [GPSJAM](https://gpsjam.org). For what else exists, see [Similar tools](#similar-tools).

Aircraft broadcast their own position, taken from GPS. Where GPS is jammed, several aircraft at once stop sending it or say it is poor; where it is faked, they broadcast places they are not. airwake looks for this in the archive of [adsb.lol](https://adsb.lol) and publishes one line for each place, hour and signal. A finding is a candidate to check, not proof of jamming, and a quiet place in the record is not proof that GPS worked there. It is not live: a day appears a few days after it ends.

The archive has nothing usable for 2025-05-28 to 2025-06-10 and for 2026-05-06, so those days are missing. A few others are marked `thin`, and the tool says so when you ask for them.

## How well it works

It was scored against GPS interference tests the FAA announced in advance, on 58 days that had not been opened before (2026-08-18 to 2026-10-14), with the detector, the scorer and the pass marks fixed beforehand:

| | Flagged |
|---|---|
| Scheduled FAA test windows | 19 of 160 (11.9%) |
| Controls: the same places and hours 7 and 14 days before and after, with no test scheduled | 3 of 393 (0.8%) |

So on these test ranges a finding was 15.6 times as common when a test was scheduled, and most scheduled tests left no finding. Without the two California tests that supply 12 of the 19 flagged windows it is 7 of 148 windows against 3 of 360 controls: 5.7 times.

**11.9% is not a detection rate.** An advisory says when GPS may fail. Whether the 141 quiet windows transmitted, and how strongly, is unknown, so nobody can say how many of them were missed.

**The pass mark was changed.** The first score, on November 2026, failed: 25 of 153 windows and 27 of 452 controls (6.0%), most of those controls aircraft turning hard. After seeing that, a rule was added that ignores reports after a hard turn, and the mark that asked for 70% of windows was replaced by the ratio to controls. The new mark, 3 times, was chosen knowing that November gave 2.7, so November fails the new mark too. September was then scored on days not used for either change. It would still have failed the 70% mark. Neither period can be scored again, because its days have been seen.

**Other limits.**

- The hits are uneven: the 19 windows come from 6 of 27 tests, 12 of them from two tests in California, and 4 rest on a single finding. They are not 19 independent hits.
- The truth is United States test ranges only. Findings elsewhere, and all of `gps-false`, have no score.
- It needs aircraft. Only points at 10,000 ft and above count, and a finding needs 2 aircraft hit in the same square and hour.
- `gps-lost` sees only aircraft that receivers on the ground measured, 1.4% to 1.9% of aircraft in those months. Where there are none it is blind; field 5 of `cells.txt` says so for each square and hour.
- Places are 2 degree squares and times are hours. Nothing finer is claimed.

**Method.** The truth is the FAA's flight advisories for GPS tests, parsed into [truth/](truth/README.md). A window's area is every 2 degree square whose centre is inside the advisory's radius at 10,000 ft. It is flagged if `gps-lost` or `gps-low` has at least one finding in that area in its hours. A control that overlaps any other test is dropped. The whole rule and the output with every window and control are in [score/](score/README.md).

### Known faults

The detector has these open faults, each shown on made-up tracks. How often they happen on real days has not been measured. Fixing them means making every published day again, so they are listed here until then. Read the evidence before you rely on one finding.

- `gps-low` can be placed at a false position, if that is the first one the aircraft sent that day.
- `gps-false` can be placed at the false position, if the aircraft's day starts with one or it was sent false positions for more than an hour.
- `gps-lost` can come from a silence as short as 20 seconds, if the aircraft then flies below 10,000 ft.
- `gps-false` can come from two single false points with a pause between them.
- In `flights.txt`, a false first point spoils the miles and turns of its leg, and `orbits` and `circled` can miss it.

## Similar tools

- **[GPSJAM](https://gpsjam.org/faq)**: the place to look first. A daily map anyone can read, since February 2022. airwake adds the hour, the aircraft and the evidence.
- **[Stanford GPS Lab](https://rfi.stanford.edu/)**: ahead on method. It is peer reviewed, estimates where events come from, treats spoofing separately, and offers [data and Python tools](https://rfi.stanford.edu/resources). Its data is CC BY-NC; airwake's is ODbL, which allows commercial use.
- **[Flightradar24](https://www.flightradar24.com/blog/gps-jamming-map/)** and **[GPSwise](https://gpswise.aero)**: live maps that are easy to read. GPSwise also offers alerts and an API.
- **[gps-quality-daily](https://github.com/s2underground/gps-quality-daily)**: also made from adsb.lol and also ODbL, with finer squares (0.5 degree) and the hours of each day marked. It gives counts, not which aircraft, and keeps 30 days; airwake names them, goes back to January 2025 and is scored against announced tests.
- **[traffic](https://github.com/xoolive/traffic)**: the Python library to use if you want to write your own analysis of flight tracks.

## Install

The program is one static binary and does not need AVX. The lines for Linux amd64 are [at the top](#airwake). The [latest release](https://github.com/graydeon/airwake/releases/latest) has files for Linux, macOS and Windows, on amd64 and arm64, and `sha256sums.txt` with their checksums. Or build it with Go 1.27 in a clone of this repository; it lands in `$(go env GOPATH)/bin`:

    CGO_ENABLED=0 go install ./cmd/airwake

Then ask for one finding. This downloads one day of the published record, about 10 MB:

    airwake find 2026-09-23T07 N34W118 gps-lost

    2026-09-23T07Z N34W118 gps-lost 14 14 899129,a03235,a11d47,a24508,a32bba,a32f71,a4ad27,a4c2f8,a7912a,a79ea8,a88b97,a8cec7,ac0bde,ad6bdc

The fields are explained under [findings.txt](#find-gps-interference-in-a-day).

Since v0.2.0 the release files can be built again bit for bit: a fresh clone of the tag, the Go version named in the release notes and the build line of [release.yml](.github/workflows/release.yml) give the checksums in `sha256sums.txt`.

## Check one finding yourself

This makes the same finding again from the source: it streams the archive day 2026-09-23 from adsb.lol, 3.9 GB, through the detector. Nothing is kept but five text files in `out`. It needs `curl` and a shell that expands `{aa,ab}` (bash or zsh), and took 2 minutes on 4 cores, 5 on 3 busy ones.

    curl -sSfL --fail-early https://github.com/adsblol/globe_history_2026/releases/download/v2026.09.23-planes-readsb-prod-0/v2026.09.23-planes-readsb-prod-0.tar.{aa,ab} | airwake day out && grep '^2026-09-23T07Z N34W118 gps-lost' out/findings.txt

It prints the day's health line, then the finding:

    2026-09-23 aircraft=78642 points=108196418 detail=27062726 bad=0
    2026-09-23T07Z N34W118 gps-lost 14 14 899129,a03235,a11d47,a24508,a32bba,a32f71,a4ad27,a4c2f8,a7912a,a79ea8,a88b97,a8cec7,ac0bde,ad6bdc

N34W118 is the square that holds the site of FAA test CHLKCA-26-07, scheduled for 06:01 to 13:00 UTC that day ([advisory](https://www.faasafety.gov/files/notices/2026/Sep/CHLKCA_36-07_GPS_Flight_Advisory.pdf); the file name says 36-07). In the hour from 07:00, 14 of the 26 aircraft seen there stopped broadcasting a position for over a minute, while receivers on the ground still measured them. The same square and hour 14 days before, 7 days after and 14 days after had no finding. On those days no aircraft there was measured from the ground, so `gps-lost` may have been blind; `gps-low` could see 12 to 21 aircraft and flagged none, against 5 of 23 on the test day. The hour 7 days before is left out because it falls in another test, 29PALM-26-02; it was quiet too. The timing fits; it does not prove the cause. This is one of the clearest cases in the record: this test and one other supply 12 of the 19 flagged windows. The points behind the line are in `out/evidence.txt`.

## Ask the record

Agents: `airwake guide` prints [a guide](cmd/airwake/guide.md) to what the record can answer, how to ask and how to read the answers.

Five commands read what airwake has published, without the archive. Each needs a time; a place and a signal narrow it.

    airwake places 2026-09                       # where, over a month
    airwake find 2026-09-10 59.4,24.8,150        # findings within 150 nautical miles of a point
    airwake find 2026-08-18..2026-10-14 N58E024 gps-lost
    airwake look 2026-09-23T07 N34W118           # everything on one square and hour
    airwake orbits 2026-12-15..2026-12-21        # flight legs that circled high up
    airwake circled 2026-12                      # the places they circled from, most days first

| Argument | Forms |
|---|---|
| when | `2026`, `2026-09`, `2026-09-10`, `2026-09-10T14`, or `FROM..TO` of any two; UTC |
| where | a square (`N54E022`), `LAT,LON` (the square holding it), or `LAT,LON,MILES` (squares whose centre is within that many nautical miles) |
| signal | `gps-lost`, `gps-low` or `gps-false` |

- **`find`** prints lines of `findings.txt`, described below.
- **`places`** prints one line per square with a finding, most hours first:

      N52E022 hours=654 seen=719 days=30 aircraft=1212 first=2026-09-01T00Z last=2026-09-30T22Z

  `hours` had a finding, `seen` had any aircraft at 10,000 ft or above, `aircraft` counts different aircraft hit.
- **`look`** prints the day's line of `health.txt` (`day`), the square's line of `cells.txt` (`cell`), its findings (`finding`) and the archive points behind them from the hour before to the hour after (`evidence`). A square with no aircraft says `not seen`, which is not the same as quiet.

- **`orbits`** prints the lines of `flights.txt`, described below, for legs that circled high up: at least 10 full turns, 10,000 ft or more at the top, and never over 40 nautical miles from the first point. It takes a time and a place, no signal. The time is matched against the leg's first hour and the place against the square of its first point. Each line ends with one more field, the operator, as `Pol:Phoenix_Police_Dept`, or `-` when it is not known.

  One week, 2026-12-15 to 21, gave 221 legs. Most are military trainers (T-6, T-38, Hawk) and parachute aircraft. The rest include King Air 350s, PC-12s and Bayraktar TB2s that circle the same place day after day. The rule does not tell these apart; the type and `mil` fields do. A leg that flies more than 40 nautical miles to its station before circling is not found.

- **`circled`** groups the orbits by place, the first point rounded to a tenth of a degree, and prints one line per place, most days first:

      -37.7,144.9 days=5 legs=6 aircraft=1 turns=33 first=2026-12-01 last=2026-12-21 B350 Pol:Victoria_Police

  `turns` is the mean number of full turns per leg; a type followed by `/mil` is flagged military. The last field lists the operators known, or `-`. Days alone do not separate watching from training: in the first 22 days of December 2026 the busiest places were air force training bases, with many aircraft and about 12 turns a leg. Few aircraft with many turns each is the mark of one aircraft holding over one place:

      airwake circled 2026-12 | awk -F'[ =]' '$7<=2 && $3>=3' | sort -t= -k5,5nr

  That also keeps parachute aircraft and gliders.

Operators come from [plane-alert-db](https://github.com/sdr-enthusiasts/plane-alert-db), a public list under the Open Database License, and only for aircraft it marks as military (`Mil`), government (`Gov`) or police (`Pol`): about 13,000 aircraft. Its civil rows, which include private owners, are not used. The list is built into the program as `cmd/airwake/operators.txt`; `operators/update` rewrites it. It named the operator of 251 of the 732 orbits in the first 22 days of December 2026. No name does not mean a private aircraft.

Standard error says which days were read and by which engine:

    days asked=3 read=2 engine 177278abd00f=2
    noarchive (not read): 2026-05-06
    thin (read, but not a quiet day): 2026-05-05 2026-05-07

**Exit status 3** means the answer was printed, but a day asked for has no full result. Nothing found there is not the same as nothing there. Days of different engines were made by different versions of the detector; do not compare their counts.

Days are fetched from the release `days-YEAR` when first asked for, about 10 MB each (300 MB for a month, 3 to 4 GB for a year), and kept in the directory named by `AIRWAKE_DAYS` (default: the user's cache directory). A day is fetched again when its line in `health.txt` changes. `AIRWAKE_URL` points the commands at a fork's releases.

There is no command that follows one aircraft. `flights.txt`, described below, does hold every aircraft's legs by ICAO hex, as the archive itself does.

## Read a day

The next two commands read one archive day from standard input: the parts of one release of [globe_history_2026](https://github.com/adsblol/globe_history_2026/releases), 3 to 4 GB, downloaded first as here or streamed as [above](#check-one-finding-yourself).

    cat v2026.12.21-planes-readsb-prod-0.tar.a? | airwake health

    2026-12-21 aircraft=61736 points=94295739 detail=23584716 bad=0

`detail` counts the points that carry a detail object (accuracy fields, flight number, squawk). `bad` counts trace files that could not be read; standard error names them. If the tar is cut off or damaged, `airwake` prints no line and exits with status 1.

## Find GPS interference in a day

    cat v2026.12.21-planes-readsb-prod-0.tar.a? | airwake day out

This reads the day once, prints the same health line and writes five text files into `out`. A day that cannot be read to its end writes nothing. The same day gives the same bytes.

Places are 2 degree squares named by their south-west corner: `N54E022` is 54 to 56 north, 22 to 24 east. Times are UTC. Fields are separated by one space.

**`findings.txt`**: one line per square, hour and signal where at least 2 aircraft were hit.

    2026-12-21T16Z N58E024 gps-lost 8 10 151e20,151e7a,152069,461f5b,780450,781225,7815d9,7824fa

| Field | Meaning |
|---|---|
| 1 | hour |
| 2 | square |
| 3 | signal: `gps-lost`, `gps-low` or `gps-false` |
| 4 | aircraft hit |
| 5 | aircraft that could have shown the signal: field 5 (`gps-lost`), 7 (`gps-low`) or 3 (`gps-false`) of `cells.txt` |
| 6 | ICAO hex of the aircraft hit |

**`evidence.txt`**: every archive point of those aircraft from 60 seconds before to 60 seconds after what was seen, sorted by aircraft and time. To see the evidence of a finding, take its aircraft around its hour, here two of the eight:

    grep -E '^(151e7a|781225) 2026-12-21T1[567]' out/evidence.txt

| Field | Meaning |
|---|---|
| 1 | ICAO hex |
| 2 | time; the archive counts seconds from 00:00 |
| 3, 4 | latitude, longitude |
| 5 | barometric altitude in feet, or `ground` |
| 6, 7 | ground speed in knots, track in degrees |
| 8 | position source: `adsb_icao` is broadcast by the aircraft, `mlat` is measured by receivers on the ground |
| 9 to 12 | accuracy fields `nic`, `rc`, `nac_p`, `sil` |

A value the archive does not have is `-`. Flight numbers are left out, because for private aircraft they are often the registration.

**`cells.txt`**: one line per square and hour with any aircraft at 10,000 ft or above, so that a quiet place can be told from an unseen one.

| Field | Aircraft counted |
|---|---|
| 1, 2 | hour, square |
| 3 | seen |
| 4 | with a broadcast position |
| 5 | with 3 or more `mlat` points |
| 6 | hit by `gps-lost` |
| 7 | with 2 or more `nic` values |
| 8 | hit by `gps-low` |
| 9 | hit by `gps-false` |

If field 5 is 0, `gps-lost` may have been blind there: the archive keeps `mlat` points only while an aircraft broadcasts no position, so they show that measuring works, but their absence proves nothing. If field 7 is 0 or 1, `gps-low` could not find anything.

**`flights.txt`**: one line per flight leg of every aircraft, sorted by aircraft and time. The archive marks where a new leg starts, after a landing or a long gap; a leg of one point is left out.

    32002c 2026-12-21T15:00:39Z 41.797 12.595 575 2026-12-21T15:49:15Z 41.869 12.856 ground A139 mil 3150 978 30 15 -6.9

| Field | Meaning |
|---|---|
| 1 | ICAO hex |
| 2 to 5 | first point: time, latitude, longitude, barometric altitude in feet or `ground` |
| 6 to 9 | last point, the same |
| 10 | aircraft type, as in the archive |
| 11 | `mil` if the archive's database flags the aircraft as military |
| 12 | highest altitude that two points in a row reached, so that one wrong report does not count |
| 13 | points |
| 14 | nautical miles flown; a step faster than 1,000 knots is a false position and adds nothing |
| 15 | nautical miles of the furthest point from the first |
| 16 | full turns in the air, right positive: 6.9 turns to the left is `-6.9`. A track reported under 30 knots is not counted: it is noise in a hover, and aircraft sent false positions report slow circles |

A leg cut by midnight is two lines, one in each day. Many miles flown but never far from the start, or many turns, is an aircraft circling.

**`health.txt`**: the health line. It is written last.

### The three signals

This is what each is meant to do; [known faults](#known-faults) lists where it does not.

All use only points at 10,000 ft and above, except that a good `nic` counts at any height.

- `gps-lost`: the broadcast position stops for more than 60 seconds and less than 1 hour, then returns, with 3 or more `mlat` points in between. The aircraft counts in each square and hour that holds 3 or more of those points.
- `gps-low`: 2 or more reports with `nic` under 5, at most 30 minutes after the same aircraft last reported 7 or more. Later than that, the aircraft may have carried a broken receiver away from the cause. If the broadcast position jumps faster than an aircraft flies, the report is placed where the aircraft last could have been: some victims near Dubai send 0N 0E. Reports up to 2 minutes after a hard turn do not count, because in a steep bank the aircraft's own body hides satellites from its antenna. A hard turn is two reports of the track in a row that each need a bank of 30 degrees or more, the same way, worked out from speed and change of track. One jump of the track is not enough: jamming causes those too. The archive's own roll angle is not used, because the military aircraft concerned hardly ever send it.
- `gps-false`: 5 or more broadcast positions in a row at least 50 km from where the aircraft is, placed where it really was. That it was elsewhere is shown in one of two ways: the broadcast position jumps back to where the aircraft can have flown to within an hour, or `mlat` points go on along its way meanwhile. A measured track slower than about 100 kt does not count, because measuring has a known fault that leaves a track standing still. Near St Petersburg, for example, aircraft over Estonia broadcast slow circles 250 km to the east while they are measured crossing at 390 kt. An aircraft that never sends a true position again, or whose position drifts away without a jump, is not found. This signal was added on 2026-12-24, after both scores, and is not scored: the test windows in `truth/` are jamming, and no list of known false positions has been collected.

### Do not compare `gps-lost` between months

`gps-lost` can only see an aircraft that receivers on the ground measured, and how often that happens changed through 2026. On three sample days of each month (the 8th, 15th and 20th), the share of aircraft with 3 or more `mlat` points in a square and hour was:

| Months | Share | `gps-lost` hits a day |
|---|---|---|
| January to May | 0.5% to 1.1%; 0.24% on 04-20, 0.26% on 05-08 | 130 to 2,100 |
| June and July | 1.0% to 1.3% | 1,500 to 2,900 |
| August to October | 1.4% to 1.9% | 3,000 to 4,300 |
| November and December | 1.0% to 1.2% | 1,900 to 3,000 |

So more `gps-lost` findings in autumn than in spring does not show more interference, and on some days the signal was close to blind. `gps-low` does not depend on this and stayed level all year, at 1,500 to 3,800 hits a day; use it for trends. The share itself mixes two things this check cannot separate: `mlat` points appear only while an aircraft sends no position, so both better coverage and more interference raise it. For one place and hour, field 5 of `cells.txt` says whether `gps-lost` could see.

The thresholds were chosen on one day, 2026-12-21, before any comparison with the FAA test windows in `truth/`. The hard-turn rule came later. It was chosen on 2026-10-18 to 2026-12-14, so those days are practice and cannot be used for a score again. On them it leaves 21 windows and 6 controls flagged.

Squares and hours flagged on 2026-12-21:

| Signal | Baltic to Black Sea, eastern Mediterranean to Gulf | Myanmar, India-Pakistan border, Korea | Elsewhere |
|---|---|---|---|
| `gps-lost` | 449 | 0 | 8 |
| `gps-low` | 417 | 27 | 5 |
| `gps-false` | 14 | 1 | 0 |
| `gps-low` before the hard-turn rule | 423 | 35 | 20 |
| Squares and hours with traffic | about 4,400 | about 1,000 | about 35,100 |

The first two columns are regions named in aviation warnings or press reports. "Elsewhere" is not proven false: the 8 are around Denmark, next to the first region.

### Speed

`airwake day` on the whole of 2026-12-21, 3.46 GB of tar through a pipe, took 94 and 110 s in two runs on 4 cores of a Ryzen 7 2700X doing other work, with 222 MB of memory at most. Its files are 18 MB, 4 MB packed.

## Data

Flight history comes from [adsb.lol](https://adsb.lol) `globe_history`, made available under the [Open Database License 1.0](https://opendatacommons.org/licenses/odbl/1-0/) by the adsb.lol feeders. airwake keeps no copy of the archive: it streams one day at a time and keeps only findings, the points that support them, and a small summary of the day.

## What it publishes about aircraft

Lines carry the aircraft's ICAO hex, as the source archive does. airwake adds no registrations, flight numbers or names of private owners. `orbits` and `circled` name the operator of an aircraft only when a public list marks it as military, government or police. Since `flights.txt`, the record does list every aircraft's flight legs by hex, so one aircraft can be followed through it, as it can through the archive.

## Licence

The code is under the [MIT licence](LICENSE).

The data is under the [Open Database License 1.0](https://opendatacommons.org/licenses/odbl/1-0/), as its sources require: the published record (the `days-YEAR` releases), which is made from adsb.lol `globe_history` by the adsb.lol feeders, and `cmd/airwake/operators.txt`, which is made from [plane-alert-db](https://github.com/sdr-enthusiasts/plane-alert-db) by SDR-Enthusiasts and contributors. If you publish something made from either, name those sources and keep it under the same licence.
