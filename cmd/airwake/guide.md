# airwake: guide for agents

`airwake guide` prints this file. It tells an agent what the record can answer, how to ask, and how not to be wrong. Field tables for every file are in the README.

## What it is

A public record made from adsb.lol flight history, one result per archive day, for 2025 and 2026. Five commands read it. They need no account and no key, print plain text with fields separated by one space, and fetch what they need, about 10 MB a day, into a cache.

It answers:

- Where and when did aircraft lose GPS, report poor GPS, or broadcast a false position?
- What does the record hold on this place and hour, and could it see anything there?
- Which flight legs circled high over one place, and from where do aircraft circle day after day?

It does not answer:

- Where one aircraft went. There is no command that takes an aircraft, and you should not build one from the files to track a private aircraft.
- Who owns an aircraft. It holds no registrations, flight numbers or private owners. Operators are named only for military, government and police aircraft.
- Anything under 10,000 ft for the GPS signals, anything finer than a 2 degree square and one hour, or anything live: a day appears a few days after it ends.

## Five rules

1. **Read the exit status and standard error on every call.**

   | Status | Meaning |
   |---|---|
   | 0 | every day asked for has a full result |
   | 3 | the answer is printed, but some day has no full result |
   | 1 | no answer, or not all of it: bad argument, no record for that year, no network, or a full disk |
   | 2 | wrong usage |

   Standard error names the days:

       days asked=3 read=2 engine 177278abd00f=2
       noarchive (not read): 2026-05-06
       thin (read, but not a quiet day): 2026-05-05 2026-05-07

   On status 3, say which days are missing or thin. Do not report "nothing found" for them.

2. **No output is not "no interference".** A square and hour with no finding may have had no aircraft, or none that could show the signal. Ask `look`: it says `not seen` when no aircraft was there, and its `cell` line counts the aircraft that could have shown each signal.

3. **A finding is a candidate.** Scored against 160 scheduled FAA GPS test windows, the detector flagged 19, and 3 of 393 control periods. So on those United States test ranges a finding was far more common when a test was scheduled, and most scheduled tests left no finding. 19 of 160 is not a detection rate: nobody knows which tests transmitted. Findings elsewhere, and all of `gps-false`, have no score. The README lists known faults that can misplace a finding or make a false one, so read the evidence. Say this when you report findings.

4. **Do not compare counts across months or engines.** `gps-lost` depends on how many aircraft ground receivers measured, which changed through the year. Use `gps-low` for trends. If standard error lists more than one engine, the days were made by different detector versions.

5. **All times are UTC.** A square is named by its south-west corner: `N34W118` is 34 to 36 north, 118 to 116 west.

## Arguments

| Argument | Forms |
|---|---|
| WHEN | `2026`, `2026-09`, `2026-09-23`, `2026-09-23T07`, or `FROM..TO` of any two |
| WHERE | `N34W118`, or `LAT,LON` (the square holding it), or `LAT,LON,MILES` (squares whose centre is within that many nautical miles) |
| SIGNAL | `gps-lost`, `gps-low` or `gps-false` |

Start narrow. A day is one fetch of about 10 MB, so a whole year is 3 to 4 GB the first time. Days are kept in the directory named by `AIRWAKE_DAYS`.

## The signals

- `gps-lost`: the aircraft stopped broadcasting a position for 1 to 60 minutes (sometimes less, see the known faults in the README) while ground receivers still measured where it was. The usual mark of jamming.
- `gps-low`: the aircraft kept broadcasting but reported poor accuracy shortly after reporting good accuracy.
- `gps-false`: the aircraft broadcast positions at least 50 km from where it was. The usual mark of spoofing.

## Questions and commands

**Where was there interference near a place?**

    $ airwake places 2026-09-23 35.8,-117.7,150
    N34W118 hours=8 seen=24 days=1 aircraft=58 first=2026-09-23T07Z last=2026-09-23T23Z

One line per square, most hours first. `hours` had a finding, `seen` had any aircraft at 10,000 ft or above, `aircraft` counts different aircraft hit.

**What exactly was found?**

    $ airwake find 2026-09-23T07 N34W118
    2026-09-23T07Z N34W118 gps-lost 14 14 899129,a03235,...
    2026-09-23T07Z N34W118 gps-low 5 23 4d012c,a03235,a11d47,a32f71,a4c2f8

Fields: hour, square, signal, aircraft hit, aircraft that could have shown the signal, their ICAO hex. "14 14" is every aircraft that could show it; "5 23" is 5 of 23.

**Is a finding real, and what is behind it?**

    $ airwake look 2026-09-23T07 N34W118
    day 2026-09-23 ok prod-0 3941479424 177278abd00f aircraft=78642 points=108196418 detail=27062726 bad=0
    cell 2026-09-23T07Z N34W118 26 26 14 14 23 5 0
    finding 2026-09-23T07Z N34W118 gps-lost 14 14 899129,...
    evidence 4d012c 2026-09-23T07:31:47.56Z 34.54303 -116.317917 31375 438.5 226.3 adsb_icao 8 186 10 3

The first word of each line says what it is. `cell` counts aircraft: seen, with a broadcast position, measured from the ground, hit by `gps-lost`, reporting accuracy, hit by `gps-low`, hit by `gps-false`. `evidence` lines are archive points from the hour before to the hour after: hex, time, latitude, longitude, altitude in feet, speed in knots, track, position source (`adsb_icao` is broadcast, `mlat` is measured from the ground), then four accuracy fields. There can be thousands; filter with `grep '^evidence HEX'`.

A place with nothing:

    cell 2026-09-23T07Z N00E000 not seen: no aircraft at 10,000 ft or above

**Which flights circled?**

    $ airwake orbits 2026-12-21 N32W114
    a83e3b 2026-12-21T18:02:01Z 33.686 -112.090 ground 2026-12-21T19:37:55Z 33.687 -112.074 ground PC12 - 11550 1630 253 15 -17.0 Pol:Phoenix_Police_Dept

A leg with at least 10 full turns, 10,000 ft or more at the top, never over 40 nautical miles from its first point. Fields: hex; first point (time, latitude, longitude, altitude); last point (the same); type; `mil` or `-`; highest altitude; points; nautical miles flown; nautical miles of the furthest point from the first; full turns, left negative; operator or `-`. WHEN is matched against the leg's first hour and WHERE against the square of its first point. A track reported under 30 knots is not counted as turning, so a hovering helicopter is not found. A few aircraft report a wrong altitude all the time; check the type before believing a helicopter at 40,000 ft.

**Where do aircraft circle day after day?**

    $ airwake circled 2026-12-15..2026-12-21 33.4,-112.0,200
    33.7,-112.1 days=5 legs=6 aircraft=2 turns=24 first=2026-12-15 last=2026-12-21 PC12 Pol:Phoenix_Police_Dept

One line per place, the first point rounded to a tenth of a degree, most days first. `turns` is the mean per leg. Then the types and the operators known. Many aircraft with about 12 turns each is a training base. One or two aircraft with many turns is one aircraft holding over one place; that also describes parachute aircraft and gliders:

    airwake circled 2026-12 | awk -F'[ =]' '$7<=2 && $3>=3' | sort -t= -k5,5nr

An operator of `-` means not on the list, not that the aircraft is private.

## Checking a finding against the source

Any line can be made again from the public archive with the same binary. This streams one day, 3 to 4 GB, keeps nothing but five text files in `out`, and takes about 2 minutes:

    curl -sSfL --fail-early https://github.com/adsblol/globe_history_2026/releases/download/v2026.09.23-planes-readsb-prod-0/v2026.09.23-planes-readsb-prod-0.tar.{aa,ab} | airwake day out && grep '^2026-09-23T07Z N34W118 ' out/findings.txt

Some days are one file ending in `.tar`, some are in a `staging` series; the day's line in `look` names the series and the byte count.

## Reporting what you found

- Give the command you ran, so a reader can run it.
- Give the days not read and the days marked thin.
- Call findings candidates, and give the score from rule 3 when it matters.
- Name the sources: flight history from adsb.lol and its feeders, operator names from plane-alert-db, both under the Open Database License 1.0.
