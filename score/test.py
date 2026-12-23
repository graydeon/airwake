#!/usr/bin/env python3
"""Score made-up tests and days whose answers were worked out by hand. Prints ok or stops."""
import io, os, subprocess, sys, tarfile, tempfile
import score

# AAA: 80 nm around 40N 100W holds the centres of four squares: N38W102 N38W100 N40W102 N40W100.
#      Its first issue (notice 1) named another time and must be ignored.
# BBB: 30 nm reaches no centre, so its area is the square around it, N40W100.
# CCC: an L-shaped polygon, S08E020 S10E020 S10E022 but not S08E022, across midnight.
# DDD: on a thin day.
# The controls of BBB and DDD need three April days that health.txt does not list.
# EEE: starts before the period, but still spoils AAA's control of 1 March.
TRUTH = """\
1 AAA-26-01 0 40.00000 -100.00000 2026-03-10T10:00Z 2026-03-10T12:00Z FL250:300,10000FT:80 x
2 AAA-26-01 1 40.00000 -100.00000 2026-03-15T10:00Z 2026-03-15T12:00Z FL250:300,10000FT:80 x
3 BBB-26-02 0 40.50000 -99.50000 2026-03-22T11:30Z 2026-03-22T11:45Z FL250:300,10000FT:30 x
4 CCC-26-01 0 -8.00000 22.00000 2026-03-15T23:30Z 2026-03-16T01:00Z SFC-UNL:AREA:-10/20;-6/20;-6/22;-8/22;-8/24;-10/24;-10/20 x
5 DDD-26-03 0 60.50000 10.50000 2026-03-30T05:00Z 2026-03-30T06:00Z FL250:300,10000FT:50 x
6 EEE-26-01 0 40.50000 -99.50000 2026-02-28T20:00Z 2026-03-01T10:30Z FL250:300,10000FT:30 x
"""

# day: (cells.txt, findings.txt). Cells need only their first three fields here.
DAYS = {
    "2026-03-02": ("", ""),
    "2026-03-08": ("2026-03-08T10Z N40W100 6\n2026-03-08T11Z N40W100 3\n", ""),
    "2026-03-09": ("", ""),
    # Three findings that must not count: an hour late, one square north, and the notch of the L.
    "2026-03-15": ("2026-03-15T10Z N40W100 4\n2026-03-15T11Z N38W102 5\n2026-03-15T12Z N40W100 50\n"
                   "2026-03-15T23Z S10E022 3\n2026-03-15T22Z S10E022 50\n",
                   "2026-03-15T11Z N38W102 gps-low 2 5 a,b\n2026-03-15T12Z N40W100 gps-lost 2 5 a,b\n"
                   "2026-03-15T11Z N42W100 gps-lost 2 5 a,b\n2026-03-15T23Z S08E022 gps-lost 2 5 a,b\n"),
    "2026-03-16": ("2026-03-16T00Z S08E020 2\n2026-03-16T01Z S08E020 50\n", ""),
    "2026-03-22": ("2026-03-22T11Z N40W100 4\n", "2026-03-22T10Z N38W100 gps-lost 2 4 a,b\n"),
    "2026-03-23": ("2026-03-23T00Z S10E020 7\n",
                   "2026-03-23T00Z S10E020 gps-lost 2 7 a,b\n2026-03-23T00Z S10E020 gps-low 3 7 a,b,c\n"),
    "2026-03-29": ("2026-03-29T10Z N40W102 8\n", "2026-03-29T10Z N40W102 gps-lost 2 8 a,b\n"),
}
HEALTH = "2026-03-01 failed prod-0 9 e1 download-failed\n" \
         "2026-03-30 thin prod-0 9 e1 aircraft=1 points=1\n"

def pack(out, day, cells, findings):
    with tarfile.open(os.path.join(out, day + ".tar.gz"), "w:gz") as tar:
        for name, text in (("cells", cells), ("findings", findings), ("health", day + " aircraft=1 points=1\n")):
            info = tarfile.TarInfo("%s/%s.txt" % (day, name))
            info.size = len(text)
            tar.addfile(info, io.BytesIO(text.encode()))


EXPECT = """\
period 2026-03
days needed=13 failed=1 ok=8 thin=1 unlisted=3
engine e1 days=8
windows 4 testable=2 flagged=1 day-thin=1 few-aircraft=1
controls 8 kept=4 flagged=2 day-failed=1 day-thin=1 overlaps=2
mark 1 controls-flagged 2/4 50.0%, under 5% passes: fail
mark 2 windows-to-controls 1.00, at least 3 passes, or any window if no control: fail
result FAIL
information windows-flagged 1/2 50.0% (replaced mark: at least 70%)
near-empty windows=1 controls=1 (kept, but no square and hour had 5 aircraft)

by signal: windows, controls
gps-lost 0/2 0.0%, 2/4 50.0%
gps-low 1/2 50.0%, 1/4 25.0%

by site: windows, controls
AAA 1/1 100.0%, 1/2 50.0%
BBB 0/0 -, 0/0 -
CCC 0/1 0.0%, 1/2 50.0%
DDD 0/0 -, 0/0 -

days that did not count
day 2026-03-01 failed prod-0 9 e1 download-failed
day 2026-03-30 thin prod-0 9 e1 aircraft=1 points=1
day 2026-04-05 unlisted
day 2026-04-06 unlisted
day 2026-04-13 unlisted

areas
area 2 AAA-26-01 N38W100 N38W102 N40W100 N40W102
area 3 BBB-26-02 N40W100
area 4 CCC-26-01 S08E020 S10E020 S10E022
area 5 DDD-26-03 N60E010

windows, each followed by its controls
window +0 2 AAA-26-01 2026-03-15T10:00Z 2026-03-15T12:00Z aircraft=9 most=5 gps-lost=0 gps-low=1,2026-03-15T11Z,N38W102 flagged
control -14 2 AAA-26-01 2026-03-01T10:00Z 2026-03-01T12:00Z aircraft=0 most=0 gps-lost=0 gps-low=0 dropped:overlaps,EEE-26-01,2026-02-28T20:00Z
control -7 2 AAA-26-01 2026-03-08T10:00Z 2026-03-08T12:00Z aircraft=9 most=6 gps-lost=0 gps-low=0 quiet
control +7 2 AAA-26-01 2026-03-22T10:00Z 2026-03-22T12:00Z aircraft=4 most=4 gps-lost=1,2026-03-22T10Z,N38W100 gps-low=0 dropped:overlaps,BBB-26-02,2026-03-22T11:30Z
control +14 2 AAA-26-01 2026-03-29T10:00Z 2026-03-29T12:00Z aircraft=8 most=8 gps-lost=1,2026-03-29T10Z,N40W102 gps-low=0 flagged
window +0 3 BBB-26-02 2026-03-22T11:30Z 2026-03-22T11:45Z aircraft=4 most=4 gps-lost=0 gps-low=0 untestable:few-aircraft
window +0 4 CCC-26-01 2026-03-15T23:30Z 2026-03-16T01:00Z aircraft=5 most=3 gps-lost=0 gps-low=0 quiet
control -14 4 CCC-26-01 2026-03-01T23:30Z 2026-03-02T01:00Z aircraft=0 most=0 gps-lost=0 gps-low=0 dropped:day-failed,2026-03-01
control -7 4 CCC-26-01 2026-03-08T23:30Z 2026-03-09T01:00Z aircraft=0 most=0 gps-lost=0 gps-low=0 quiet
control +7 4 CCC-26-01 2026-03-22T23:30Z 2026-03-23T01:00Z aircraft=7 most=7 gps-lost=1,2026-03-23T00Z,S10E020 gps-low=1,2026-03-23T00Z,S10E020 flagged
control +14 4 CCC-26-01 2026-03-29T23:30Z 2026-03-30T01:00Z aircraft=0 most=0 gps-lost=0 gps-low=0 dropped:day-thin,2026-03-30
window +0 5 DDD-26-03 2026-03-30T05:00Z 2026-03-30T06:00Z aircraft=0 most=0 gps-lost=0 gps-low=0 untestable:day-thin,2026-03-30
"""

assert score.passes(12, 100, 4, 100) == (True, True)     # exactly 3 times
assert score.passes(11, 100, 4, 100) == (True, False)
assert score.passes(15, 100, 5, 100) == (False, True)    # exactly 5% is too many
assert score.passes(6, 50, 8, 200) == (True, True)       # rates, not counts: 12% against 4%
assert score.passes(1, 100, 0, 100) == (True, True)      # no control flagged
assert score.passes(0, 100, 0, 100) == (True, False)     # nothing flagged at all
assert abs(score.distance(33.9425, -118.4081, 40.6398, -73.7789) - 2145) < 10   # Los Angeles to New York, JFK

with tempfile.TemporaryDirectory() as tmp:
    truth, out = os.path.join(tmp, "truth.txt"), os.path.join(tmp, "days")
    os.mkdir(out)
    open(truth, "w").write(TRUTH)
    for day, (cells, findings) in DAYS.items():
        pack(out, day, cells, findings)
        HEALTH += day + " ok prod-0 9 e1 aircraft=1 points=1\n"
    open(os.path.join(out, "health.txt"), "w").write(HEALTH)
    program = [sys.executable, os.path.join(os.path.dirname(os.path.abspath(__file__)), "score.py"), truth, out]
    got = subprocess.run(program + ["2026-03"], capture_output=True, text=True, check=True).stdout
    if got != EXPECT:
        for g, e in zip(got.splitlines(), EXPECT.splitlines()):
            if g != e:
                print("got     ", g, "\nexpected", e)
        sys.exit("FAILED")

    # The same days without their two flagged controls: one window flagged, no control, so a pass.
    for day in ("2026-03-23", "2026-03-29"):
        pack(out, day, DAYS[day][0], "")
    got = subprocess.run(program + ["2026-03"], capture_output=True, text=True, check=True).stdout
    assert "mark 1 controls-flagged 0/4 0.0%, under 5% passes: pass\nmark 2 windows-to-controls no control flagged, " in got
    assert "\nresult PASS\n" in got

    # An archive that is not the one health.txt describes stops the score.
    pack(out, "2026-03-08", "", "")
    open(os.path.join(out, "health.txt"), "w").write(HEALTH.replace("2026-03-08 ok prod-0 9 e1 aircraft=1", "2026-03-08 ok prod-0 9 e1 aircraft=2"))
    assert subprocess.run(program + ["2026-03"], capture_output=True).returncode == 1
print("ok")
