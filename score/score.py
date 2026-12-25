#!/usr/bin/env python3
"""Score the GPS interference findings against the FAA test windows.

  score.py TRUTH RESULTS PERIOD > score.txt

TRUTH    truth/faa-gps-tests.txt
RESULTS  directory with DAY.tar.gz files and health.txt, as in a days-YEAR release
PERIOD   start of the windows' start time: 2026-11 for a month, 2026 for a year

Standard library only. README.md has the rule, how it is read, and the output format.
"""
import collections, datetime, math, os, sys, tarfile

FLOOR = "10000FT"            # the band whose radius is used: the detector's floor
SEEN = 5                     # aircraft, for a window to be testable
TIMES = 3                    # how much more often than controls windows must be flagged
OFFSETS = (-14, -7, 7, 14)   # days from a window to its controls
# The marks were set and scored on these two. gps-false came later and is not scored.
SIGNALS = ("gps-lost", "gps-low")
NM = 3440.065                # radius of the earth in nautical miles
HOUR = datetime.timedelta(hours=1)


def name(lat, lon):
    """The square with this south-west corner, as the detector writes it."""
    return "%s%02d%s%03d" % ("NS"[lat < 0], abs(lat), "EW"[lon < 0], abs(lon))


def distance(lat1, lon1, lat2, lon2):
    a, b, dlon = math.radians(lat1), math.radians(lat2), math.radians(lon2 - lon1)
    h = math.sin((b - a) / 2) ** 2 + math.cos(a) * math.cos(b) * math.sin(dlon / 2) ** 2
    return 2 * NM * math.asin(math.sqrt(min(1, h)))


def in_polygon(lat, lon, points):
    """Even-odd rule, edges straight in latitude and longitude."""
    inside = False
    for (lat1, lon1), (lat2, lon2) in zip(points, points[1:] + points[:1]):
        if (lat1 > lat) != (lat2 > lat) and lon < lon1 + (lat - lat1) * (lon2 - lon1) / (lat2 - lat1):
            inside = not inside
    return inside


def area(lat, lon, bands):
    """Every 2 degree square whose centre is in the test's area."""
    if ":AREA:" in bands:
        points = [tuple(map(float, p.split("/"))) for p in bands.split(":AREA:")[1].split(";")]
        inside = lambda a, b: in_polygon(a, b, points)
    else:
        radius = float(dict(b.split(":") for b in bands.split(","))[FLOOR])
        inside = lambda a, b: distance(lat, lon, a, b) <= radius
    cells = [name(a, b) for a in range(-90, 90, 2) for b in range(-180, 180, 2) if inside(a + 1, b + 1)]
    return frozenset(cells or [name(2 * math.floor(lat / 2), 2 * math.floor(lon / 2))])


class Unit:
    """An area and its hours: a window, or one of a window's controls."""

    def __init__(self, notice, event, start, end, cells, offset=0):
        shift = datetime.timedelta(days=offset)
        self.notice, self.event, self.offset, self.cells = notice, event, offset, cells
        self.start, self.end = start + shift, end + shift
        self.hours, h = [], self.start.replace(minute=0)
        while h < self.end:
            self.hours.append(h.strftime("%Y-%m-%dT%HZ"))
            h += HOUR
        self.days = sorted({h[:10] for h in self.hours})
        self.aircraft = self.most = 0
        self.found = {s: [] for s in SIGNALS}

    def overlaps(self, other):
        return not set(self.hours).isdisjoint(other.hours) and not self.cells.isdisjoint(other.cells)

    def flagged(self):
        return any(self.found.values())

    def line(self, verdict):
        t = lambda d: d.strftime("%Y-%m-%dT%H:%MZ")
        out = ["%s %+d" % ("control" if self.offset else "window", self.offset), self.notice, self.event,
               t(self.start), t(self.end), "aircraft=%d most=%d" % (self.aircraft, self.most)]
        for s in SIGNALS:
            f = self.found[s]
            out.append("%s=%d%s" % (s, len(f), "," + ",".join(min(f)) if f else ""))
        return " ".join(out + [verdict])


def windows(path):
    """One Unit per window, from the latest revision of each test."""
    rows = [line.split(" ") for line in open(path).read().splitlines()]
    latest, areas = {}, {}
    for r in rows:
        latest[r[1]] = max(latest.get(r[1], (-1, -1)), (int(r[2]), int(r[0])))
    out = []
    for r in rows:
        if latest[r[1]] != (int(r[2]), int(r[0])):
            continue
        key = (r[3], r[4], r[7])
        if key not in areas:
            areas[key] = area(float(r[3]), float(r[4]), r[7])
        start, end = (datetime.datetime.strptime(x, "%Y-%m-%dT%H:%MZ") for x in r[5:7])
        out.append(Unit(r[0], r[1], start, end, areas[key]))
    return out


def read_health(results):
    """Day -> the fields after it. A day with status ok must have its archive."""
    health = {}
    for line in open(os.path.join(results, "health.txt")):
        f = line.split()
        health[f[0]] = f[1:]
        if f[1] == "ok" and not os.path.exists(os.path.join(results, f[0] + ".tar.gz")):
            health[f[0]] = ["nofile"] + f[2:]
    return health


def read_day(results, day, health, units):
    """Add one day's aircraft and findings to the units that use it."""
    with tarfile.open(os.path.join(results, day + ".tar.gz")) as tar:
        text = lambda f: tar.extractfile("%s/%s.txt" % (day, f)).read().decode().splitlines()
        inside = text("health")[0].split()
        if inside != [day] + health[4:]:
            sys.exit("%s: the archive says %s, health.txt says %s" % (day, inside, health))
        seen = {tuple(f[:2]): int(f[2]) for f in map(str.split, text("cells"))}
        found = collections.defaultdict(list)
        for f in map(str.split, text("findings")):
            if f[2] in SIGNALS:
                found[f[0], f[1]].append(f[2])
    for u in units:
        for h in u.hours:
            if h[:10] != day:
                continue
            for c in u.cells:
                n = seen.get((h, c), 0)
                u.aircraft += n
                u.most = max(u.most, n)
                for s in found.get((h, c), ()):
                    u.found[s].append((h, c))


def rate(n, of):
    return "%d/%d %s" % (n, of, "%.1f%%" % (100 * n / of) if of else "-")


def passes(hit, testable, false, kept):
    """The two marks: few controls flagged, and windows flagged TIMES as often as controls."""
    return 100 * false < 5 * kept, hit > 0 and hit * kept >= TIMES * false * testable


def main(truth, results, period):
    every = windows(truth)
    chosen = [w for w in every if w.start.strftime("%Y-%m-%d").startswith(period)]
    if not chosen:
        sys.exit("no window starts in " + period)
    controls = {w: [Unit(w.notice, w.event, w.start, w.end, w.cells, o) for o in OFFSETS] for w in chosen}
    units = chosen + [c for w in chosen for c in controls[w]]

    health = read_health(results)
    by_day = collections.defaultdict(list)
    for u in units:
        for d in u.days:
            by_day[d].append(u)
    status = {d: health.get(d, ["unlisted"])[0] for d in by_day}
    engines = collections.Counter()
    for d in sorted(by_day):
        if status[d] == "ok":
            read_day(results, d, health[d], by_day[d])
            engines[health[d][3]] += 1

    def not_clean(u):
        return next(("day-%s,%s" % (status[d], d) for d in u.days if status[d] != "ok"), None)

    testable, kept, lines, why = [], [], [], collections.Counter()
    for w in chosen:
        bad = not_clean(w) or ("few-aircraft" if w.aircraft < SEEN else None)
        lines.append(w.line("untestable:" + bad if bad else "flagged" if w.flagged() else "quiet"))
        if bad:
            why["window", bad.split(",")[0]] += 1
            continue
        testable.append(w)
        for c in controls[w]:
            other = next((x for x in every if c.overlaps(x)), None)
            bad = "overlaps,%s,%s" % (other.event, other.start.strftime("%Y-%m-%dT%H:%MZ")) if other else not_clean(c)
            lines.append(c.line("dropped:" + bad if bad else "flagged" if c.flagged() else "quiet"))
            if bad:
                why["control", bad.split(",")[0]] += 1
            else:
                kept.append(c)

    hit, false = sum(w.flagged() for w in testable), sum(c.flagged() for c in kept)
    print("period", period)
    print("days needed=%d" % len(by_day), " ".join("%s=%d" % x for x in sorted(collections.Counter(status.values()).items())))
    for e, n in sorted(engines.items()):
        print("engine %s days=%d" % (e, n))
    print("windows %d testable=%d flagged=%d" % (len(chosen), len(testable), hit),
          " ".join("%s=%d" % (k[1], n) for k, n in sorted(why.items()) if k[0] == "window"))
    print("controls %d kept=%d flagged=%d" % (len(OFFSETS) * len(testable), len(kept), false),
          " ".join("%s=%d" % (k[1], n) for k, n in sorted(why.items()) if k[0] == "control"))
    if testable and kept:
        few, often = ("pass" if ok else "fail" for ok in passes(hit, len(testable), false, len(kept)))
        ratio = "%.2f" % (hit * len(kept) / (false * len(testable))) if false else "no control flagged"
        print("mark 1 controls-flagged %s, under 5%% passes: %s" % (rate(false, len(kept)), few))
        print("mark 2 windows-to-controls %s, at least %d passes, or any window if no control: %s" % (ratio, TIMES, often))
        print("result", "PASS" if few == often == "pass" else "FAIL")
    else:
        print("result NONE, nothing to compare")
    print("information windows-flagged %s (replaced mark: at least 70%%)" % rate(hit, len(testable)))
    print("near-empty windows=%d controls=%d (kept, but no square and hour had %d aircraft)" % (
        sum(w.most < SEEN for w in testable), sum(c.most < SEEN for c in kept), SEEN))

    print("\nby signal: windows, controls")
    for s in SIGNALS:
        print(s, rate(sum(bool(w.found[s]) for w in testable), len(testable)) + ",",
              rate(sum(bool(c.found[s]) for c in kept), len(kept)))
    print("\nby site: windows, controls")
    site = lambda u: u.event.rsplit("-", 2)[0]
    for x in sorted({site(w) for w in chosen}):
        w, c = [u for u in testable if site(u) == x], [u for u in kept if site(u) == x]
        print(x, rate(sum(u.flagged() for u in w), len(w)) + ",", rate(sum(u.flagged() for u in c), len(c)))

    print("\ndays that did not count")
    for d in sorted(by_day):
        if status[d] != "ok":
            print("day", d, *health.get(d, ["unlisted"]))
    print("\nareas")
    for a in sorted({("area", w.notice, w.event) + tuple(sorted(w.cells)) for w in chosen}):
        print(*a)
    print("\nwindows, each followed by its controls")
    print("\n".join(lines))


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__.strip())
    main(*sys.argv[1:])
