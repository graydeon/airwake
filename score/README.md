# score

Scores the GPS interference findings against the FAA test windows in `truth/`.

    gh release download days-2026 -R graydeon/airwake -D /tmp/airwake-days -p health.txt -p '2026-1[012]-*.tar.gz'
    python3 score/score.py truth/faa-gps-tests.txt /tmp/airwake-days 2026-11 > score.txt

Needs Python 3 and nothing else. The last argument picks the windows by the start of their start time: `2026-11` is November, `2026` the year. November needs the days 2026-10-18 to 2026-12-14. `python3 score/test.py` checks the scorer on made-up tests and days with answers worked out by hand.

## Scores so far

| Period | Engine | Windows flagged | Controls flagged | Result | Output |
|---|---|---|---|---|---|
| November 2026 | `c2375eb1eae8` | 25 of 153, 16.3% | 27 of 452, 6.0% | fail, original marks | [results/2026-11.txt](results/2026-11.txt) |
| September 2026 | `d09a6901d8cc` | 19 of 160, 11.9% | 3 of 393, 0.8% | pass, marks as replaced | [results/2026-09.txt](results/2026-09.txt) |

The days published now, engine `177278abd00f`, give the September output again line for line, except the line that names the engine (run on 2026-12-25). That is a check that later changes did not move it, not a new score.

September was scored once, on 2026-12-22, on days nobody had opened (2026-08-18 to 2026-10-14), with the detector and scorer of commit 15bab96 fixed beforehand. Windows were flagged 15.6 times as often as controls.

What the pass shows: on these test ranges, a flag is far more common when a test is scheduled. What it does not show: that most tests are caught. September would have failed the original 70% mark, as November did. The 19 flagged windows come from 6 of 27 tests, 12 of them from two tests (CHLKCA and PMSRCA), and 4 rest on a single finding. Whether the quiet tests transmitted is unknown.

Those days have now been seen, so neither period can be scored again.

## The first score failed, and a mark was replaced

November 2026 was scored first, on 2026-12-22, under marks fixed before any finding was compared with a window. It failed both:

| | Result | Original mark |
|---|---|---|
| Windows flagged | 25 of 153, 16.3% | at least 70% |
| Controls flagged | 27 of 452, 6.0% | under 5% |

After seeing this, the 70% mark was replaced by the second mark in rule 7. The reason: a schedule is not proof that a test transmitted, so the share of scheduled windows flagged cannot measure the detector. The new number, 3 times, was chosen knowing that November gave 2.7. The share of windows flagged is still printed, as information. The 5% mark and the rest of the rule did not change.

November has since been used to improve the detector. It is practice: any later result on it is not a score. A new score needs days nobody has looked at, which rules out 2026-10-18 to 2026-12-14.

To get the first score again, use the results of engine `c2375eb1eae8` (the detector of commit 51633c3) with the scorer of commit 58246e9. The `engine` line of the output names the engine used. Release `days-2026` may later hold November days of a newer engine; then check out 51633c3 and make the days with `days/run`, as `days/README.md` describes.

## The rule

Fixed on 2026-12-22, before any finding was compared with a window, except the second mark in rule 7.

1. One unit is one test window: one line of the truth file, taking the latest revision of each test.
2. Its area is every 2 degree square whose centre lies inside the advisory's radius for the 10,000 ft band, the detector's floor. For polygon tests, squares whose centre is inside the polygon. If no centre qualifies, the square holding the test's centre.
3. Its time is every UTC hour the window overlaps.
4. Testable: the day ran cleanly and `cells.txt` shows at least 5 aircraft in that area in those hours. Other windows are counted separately and not scored.
5. Flagged: at least one finding, from either signal, in that area in those hours.
6. Controls: the same area and hours 7 and 14 days before and after. A control that overlaps any FAA window sharing a square is dropped.
7. Pass: under 5% of controls flagged, and testable windows flagged at least 3 times as often as controls. (Until the first score, instead of the second mark: at least 70% of testable windows flagged.)
8. First score: November 2026, 153 windows from 14 tests.
9. The report also splits by signal and by test site. Only the combined numbers decide.

Known limits, accepted beforehand: a scheduled test may not have transmitted, and the rule cannot tell. The first detector's thresholds were chosen on 2026-12-21, which is outside November's windows and controls; what was changed later, and on which days, is in the [main README](../README.md).

## How the rule is read

The rule leaves these open. Each was settled before the scorer saw a real result, except the first, which came with the new mark.

- **Times as often** compares the two shares: windows flagged out of testable windows, against controls flagged out of controls kept. If no control is flagged there is no ratio to compute, and the mark is met when at least one window is flagged. If nothing at all is flagged, it is not met.
- **5 aircraft** is the sum of field 3 (seen) of `cells.txt` over the area's squares and hours. The file has counts, not names, so an aircraft that crosses three squares counts three times. The strict reading, 5 aircraft in one square and hour, is printed as `most=` and in the `near-empty` line, and decides nothing.
- **Ran cleanly** means status `ok` in `health.txt`. A `thin` day does not count.
- **Across midnight**, a window uses the hours of both days, and both must be clean.
- **Hours**: a window that ends at 11:00 does not use the hour from 11:00; one that ends at 11:01 does.
- **Latest revision** is the highest revision number, then the highest notice number. Superseded lines are ignored, also when dropping controls.
- **Overlap** of a control with a window is judged in whole hours and squares, as findings are. Windows of any month count, and so do untestable ones.
- **Controls exist for testable windows only.** One on a day that is not clean is dropped, and counted apart from those that overlap a test.
- **A control with little or no traffic is kept**, because the rule asks for 5 aircraft only of windows. This lowers the control rate if there are many; the `near-empty` line says how many.
- **Controls are counted once per window.** With tests on many days, the same place and hours can serve two windows and count twice.
- **Same hours** means the same UTC hours, also across a change to or from summer time.
- **November** means windows that start in November, UTC.
- **Distance** is along a sphere of 3440.065 nautical miles radius; a centre exactly on the radius is inside. Polygon edges are straight in latitude and longitude.
- **Test site** is the test's name without its year and number: `WSMRNM-26-18` is `WSMRNM`.

## Output

Totals and marks first, then the splits, the days that did not count, the squares of each test (`area notice event squares...`), and one line for each window followed by its controls:

    window +0 2 AAA-26-01 2026-03-15T10:00Z 2026-03-15T12:00Z aircraft=9 most=5 gps-lost=0 gps-low=1,2026-03-15T11Z,N38W102 flagged

| Field | Meaning |
|---|---|
| 1, 2 | `window +0`, or `control` and its distance in days |
| 3, 4 | notice and test, as in the truth file |
| 5, 6 | start and end, moved by the days in field 2 |
| 7 | aircraft, summed over squares and hours |
| 8 | most aircraft in one square and hour |
| 9, 10 | findings of each signal, then hour and square of the first |
| 11 | `flagged`, `quiet`, `untestable:reason` or `dropped:reason` |

A day that is not clean adds nothing to fields 7 to 10. To check a line, take its test's squares from the `area` line and look in that day's files:

    tar -xzOf /tmp/airwake-days/2026-11-04.tar.gz 2026-11-04/findings.txt | grep -E '^2026-11-04T(08|09)Z (N30W120|N32W120) '

The scorer stops if an archive's health line differs from `health.txt`.
