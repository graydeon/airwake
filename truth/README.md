# FAA GPS test windows

When the US military tests GPS jamming, the FAA publishes a flight advisory saying where, when and how far away GPS may fail. This directory turns those advisories into one line per test window, to score airwake's GPS interference detector against.

| File | What it holds |
|---|---|
| `faa-gps-tests.txt` | one line per test window |
| `faa-gps-failed.txt` | saved notices that gave no line, with the reason (tab-separated) |
| `seen.txt` | every notice id looked at: id, notice date, expiry date, title (tab-separated) |
| `raw.sha256` | checksum and name of each archive of saved pages |
| `by-hand/` | typed text of PDFs that show text but do not let it be extracted; so far one, 15041 |
| `fetch.py`, `parse.py`, `raw.py` | the collector: standard-library Python, plus `pdftotext` from poppler |

## Saved pages

The notice page and advisory PDF behind each line are kept as fetched, but not in git: the first set is 110 MB. They are archives on this repository's `faa-notices` release. `python3 raw.py get` downloads them, checks each against `raw.sha256` and unpacks them into `raw/`.

New pages never go into git either. When a daily run saves something new, `raw.py pack` puts only the new files into one more small archive and adds its line to `raw.sha256`. The workflow uploads the archive, then commits the text files. Archives are never changed or replaced. The scripts stop if an archive is absent or altered, so a partial copy cannot shorten the record.

## Line format

Fields are separated by one space:

    notice event revision lat lon start end bands source

- `notice`: faasafety.gov notice id. The saved copies are `raw/<notice>.html` and `raw/<notice>.pdf`, once unpacked.
- `event`, `revision`: the FAA's name for the test, such as `WSMRNM-26-70`, and its revision, 0 for the first issue.
- `lat lon`: centre in decimal degrees, from section A of the advisory.
- `start end`: UTC. A daily schedule is written out as one line per day and time slot.
- `bands`: altitude and radius in nautical miles, comma-separated, as in `FL400-UNL:505,FL250:478,50FTAGL:320`. Some tests give a polygon instead: `SFC-UNL:AREA:lat/lon;lat/lon;...`.
- `source`: the PDF's address.

The FAA usually revises a notice in place, so most revised tests appear only in their final form. Two tests also have two notices each, and both are kept. To get one notice per test, the latest:

    awk 'NR==FNR {if ($3+0 >= r[$2]+0) {r[$2]=$3; n[$2]=$1}; next} n[$2]==$1' faa-gps-tests.txt faa-gps-tests.txt

## What a line does not say

A line is a schedule. It does not prove that anyone transmitted: the advisories say tests can change with little notice, through NOTAMs that are not collected here. The radius is where GPS *may* be unavailable, not where it was.

## Counts, 22 December 2026

| | |
|---|---|
| notice ids looked at | 14700 to 15387, notices dated 24 October 2025 to 22 December 2026 |
| GPS notices found | 205 |
| parsed | 204 |
| failed | 1: notice 14841, a local note about possible interference at KGED, with no advisory and no times |
| test windows | 1,791 |
| of those, starting in 2026 | 1,651, from 180 tests (1,602 counting only the latest notice per test) |

Of the 1,651 windows, 176 have no radius of 50 nautical miles or more, so few aircraft may have been in range. 87 are polygons.

**Known missing for 2026.** No published advisory is known to be missing. The Internet Archive's index of `faasafety.gov/files/notices/2026/` listed 149 GPS advisories on the same day, and all are here. Two things could still hide some:

- 56 ids in the range are empty. They may be unused or removed; the site does not say.
- Test numbers have gaps. Nine ranges look like they number their own tests from 1, and 44 of their numbers never appear: WSMRNM (below 30) 1, 8, 11, 12, 16; YPG_AZ 3, 5, 11, 13, 16, 17, 19, 21; DPG 2 to 8 and 10 to 16; GAFCFL 3 to 6 and 8 to 10; GAFCMS 2, 3, 4, 7; AFCAK 3, 4; CSG4 2, 5; SCTTR 2, 9; MCASCA none. Such a test may have been cancelled, or run without an advisory on this site. That the numbers work this way is a guess.

**Reading choices.** Where the FAA contradicts itself, the line follows section B (dates) and section A (centre):

- `29 - 03 JUN 26` is read as 29 June to 3 July; the heading confirms it each time this form appears.
- A date range without `DLY` (notice 15304) is read as daily.
- Notices 14871 and 14903 list days after the end date in their own heading. The listed days are kept.
- A centre given differently in sections A and D is accepted within 0.05 degrees.
- Other typos are corrected in the `TYPOS` table in `parse.py`.

## Running it

    python3 raw.py get        # saved pages, needed by everything below
    python3 fetch.py          # new notices only; one request at a time, a second apart
    python3 parse.py          # rewrite both text files from raw/
    python3 parse.py check    # parse again, exit 1 if the files differ
    python3 parse.py counts
    python3 raw.py pack       # archive what fetch.py saved

`fetch.py` stops if the site refuses it. Notices that have not expired are fetched again each run, and a changed copy is saved beside the first with the time in its name; lines come from the newest copy. `.github/workflows/truth.yml` does all of this. Its daily schedule is commented out.

## Source and terms

Notices come from the FAA Safety Team site, <https://www.faasafety.gov/SPANS/noticeView.aspx?nid=15158> and the like. They are works of the US government, which have no copyright in the United States (17 USC 105).

Looked at and not used:

- NAVCEN's GPS testing page refused the collector (HTTP 403), so it was left alone.
- EASA SIB 2022-02 lists flight information regions with GNSS interference, not test windows, and is marked "All rights reserved". Cite it; do not copy it here.
- FAA SAFO 24002 gives crews guidance and speaks of conflict zones in general. It has no windows.
- gpsjam.org publishes a daily map computed from the same kind of aircraft reports airwake reads, so it is a comparison, not ground truth. No data licence was found on its FAQ page.
