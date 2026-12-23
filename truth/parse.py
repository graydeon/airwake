#!/usr/bin/env python3
"""Turn the saved notices in raw/ into faa-gps-tests.txt, one line per test window.

  parse.py          write faa-gps-tests.txt and faa-gps-failed.txt
  parse.py check    parse again and compare with the files; exit 1 on a difference
  parse.py counts   print the counts

Standard library, plus pdftotext (poppler). See README.md for the line format.
"""
import datetime, os, re, subprocess, sys
import raw
from fetch import HERE, PAGE, RAW, address, copies, notice

OUT, FAILED = os.path.join(HERE, "faa-gps-tests.txt"), os.path.join(HERE, "faa-gps-failed.txt")
MONTHS = "JAN FEB MAR APR MAY JUN JUL AUG SEP OCT NOV DEC".split()
TYPOS = {              # FAA mistakes, corrected here and nowhere else
    14870: ("SOFT AGL", "50FT AGL"),
}
NEAR = 0.05   # degrees; the advisory gives its centre twice, and some copies have a typo
POINT = r"\d{6}(?:\.\d+)?[NS]\d{6,7}(?:\.\d+)?[EW]"


def degrees(p):
    lat, ns, lon, ew = re.fullmatch(r"([\d.]+)([NS])([\d.]+)([EW])", p).groups()
    if len(lon.split(".")[0]) == 6:      # the FAA sometimes drops the leading zero
        lon = "0" + lon
    f = lambda v, n: int(v[:n]) + int(v[n:n + 2]) / 60 + float(v[n + 2:]) / 3600
    return "%.5f" % (f(lat, 2) * (1 if ns == "N" else -1)), "%.5f" % (f(lon, 3) * (1 if ew == "E" else -1))


def windows(block):
    """Yield (start, end) for each day and time slot in section B."""
    out, days, year = [], None, None
    for line in block.splitlines():
        line = line.strip().upper()
        if not line:
            continue
        head = re.match(r"(\d{1,2})\s*(?:([A-Z]{3,9})\s*)?(\d{2}\s*)?(?:-\s*(\d{1,2})\s*([A-Z]{3,9})\s*)?(\d{4}|\d{2})\b(?!\d*Z)", line)
        rest = line
        if head:
            d1, m1, y1, d2, m2, y2 = head.groups()
            m2, d2 = m2 or m1, d2 or d1
            if not m2:
                raise ValueError("dates: " + line)
            y2 = int(y2) % 100 + 2000
            end = datetime.date(y2, MONTHS.index(m2[:3]) + 1, int(d2))
            start = datetime.date(y2, MONTHS.index(m1[:3]) + 1, int(d1)) if m1 else end.replace(day=int(d1))
            if not m1 and int(d1) > int(d2):
                # "29 - 03 JUN 26" under the heading "2 JUNE - 3 JULY": the month is the first day's
                start, end = end.replace(day=int(d1)), (end.replace(day=28) + datetime.timedelta(days=4)).replace(day=int(d2))
            elif y1:
                start = start.replace(year=2000 + int(y1))
            elif start > end:
                start = start.replace(year=y2 - 1)
            if not 0 <= (end - start).days <= 62:
                raise ValueError("dates: " + line)
            days, rest = (start, end), line[head.end():]
        rest = re.sub(r"\bDLY\b|\bDAILY\b", " ", rest)
        slots = re.findall(r"(\d{4})\s*Z*\s*-\s*(\d{4})\s*Z+", rest)
        if not days or not slots or re.sub(r"\d{4}\s*Z*\s*-\s*\d{4}\s*Z+|[\s,;&]|\bAND\b", "", rest):
            raise ValueError("times: " + line)
        # A date range means daily even without DLY; notice 15304 is the one that leaves it out.
        day = days[0]
        while day <= days[1]:
            for a, b in slots:
                t = lambda s: datetime.datetime.combine(day, datetime.time()) + datetime.timedelta(hours=int(s[:2]), minutes=int(s[2:]))
                s, e = t(a), t(b)
                out.append((s, e if e > s else e + datetime.timedelta(days=1)))
            day += datetime.timedelta(days=1)
    if not out:
        raise ValueError("no times")
    return out


def advisory(txt):
    """Return (event, revision, centre, bands, windows) from the text of one PDF."""
    txt = re.sub(r"[\u2010-\u2015\u2212]", "-", txt)
    flat = re.sub(r"\s+", " ", txt)
    # "(WSMRNM) 26-02 (REVISION 1)" until April 2026, "WSMRNM GPS 26-02 REV 1" since
    ev = re.search(r"\(?\b(?!GPS)([A-Z0-9_]*[A-Z][A-Z0-9_]*)\)? (?:GPS[ _])?(\d\d-\d+)(?: ?\(?REV(?:ISION)?\.? ?(\d+))?",
                   flat.partition("GPS testing is scheduled")[0])
    a = re.search(r"A\. Centered at (%s)" % POINT, flat)
    b = re.search(r"(?s)B\. Dates and times[^\n]*\n(.*?)\n\s*C\. Duration", txt)
    d = re.search(r"NOTAM INFO:(.*?)[DE]\. Pilots", flat)
    for name, m in (("event id", ev), ("centre", a), ("dates", b), ("NOTAM text", d)):
        if not m:
            raise ValueError("no " + name)
    d = d[1].upper()
    level = r"FL ?\d+ ?- ?UNL|SFC ?- ?UNL|SFC ?- ?FL ?\d+|FL ?\d+|[\d,]+ ?FT(?: ?AGL| ?MSL)?|SFC"
    squash = lambda s: re.sub(r"[ ,]", "", s)
    area = re.search(r"AREA DEFINED AS:? ?((?:%s|TO|[ ,])+?)[ ,]*(%s)" % (POINT, level), d)
    if area:
        pts = re.findall(POINT, area[1])
        bands = ["%s:AREA:%s" % (squash(area[2]), ";".join("%s/%s" % degrees(p) for p in pts))]
        left = d.count("RADIUS")
    else:
        found = re.findall(r"(\d+) ?NM RADIUS (?:CENTERED AT [\dNSEW.]+ ?(?:\( ?\w+ ?\))? ?,?)?(?:AT )?(%s)" % level, d)
        bands = ["%s:%s" % (squash(l), r) for r, l in found]
        left = len(re.findall(r"RADIUS", d)) - len(found)
    if not bands or left:
        raise ValueError("radius: " + d.strip())
    centre = degrees(a[1])
    c2 = re.search(r"CENTERED AT ([\dNSEW.]+)", d)
    c2 = c2 and (c2[1], degrees(c2[1] if c2[1][-1] in "EW" else c2[1] + "W"))
    if c2 and max(abs(float(p) - float(q)) for p, q in zip(centre, c2[1])) > NEAR:
        raise ValueError("centre differs: section A %s, section D %s" % (a[1], c2[0]))
    return ev[1] + "-" + ev[2], ev[3] or "0", centre, ",".join(bands), windows(b[1])


def parse():
    lines, failed, ids = [], [], sorted(int(f[:-5]) for f in os.listdir(RAW) if re.fullmatch(r"\d+\.html", f))
    for nid in ids:
        n = notice(open(copies(str(nid), ".html")[-1], "rb").read())
        try:
            pdf = copies(str(nid), ".pdf")
            if not pdf:
                raise ValueError("no PDF saved")
            url = address(nid, n[5][0])
            typed = os.path.join(HERE, "by-hand", "%d.txt" % nid)
            if os.path.exists(typed):       # the PDF shows text that cannot be extracted
                txt = open(typed, encoding="utf-8").read()
            else:
                txt = subprocess.run(["pdftotext", "-layout", pdf[-1], "-"], capture_output=True, check=True).stdout.decode()
            if nid in TYPOS:
                if TYPOS[nid][0] not in txt:
                    raise ValueError("TYPOS entry no longer matches")
                txt = txt.replace(*TYPOS[nid])
            ev, rev, c, bands, wins = advisory(txt)
            late = [(s.date() - datetime.date.fromisoformat(n[1])).days for s, _ in wins]
            if min(late) < -60 or max(late) > 120:
                raise ValueError("windows %d to %d days after the notice date" % (min(late), max(late)))
        except (ValueError, IndexError) as e:
            failed.append("\t".join((str(nid), n[1], n[2], str(e), PAGE % nid)))
            continue
        for s, e in sorted(set(wins)):
            f = "%Y-%m-%dT%H:%MZ"
            lines.append(" ".join((str(nid), ev, rev, *c, s.strftime(f), e.strftime(f), bands, url)))
    return ids, lines, failed


def main():
    raw.require()
    ids, lines, failed = parse()
    mode = sys.argv[1] if len(sys.argv) > 1 else ""
    if mode == "counts":
        y = [l.split() for l in lines]
        revision = {f[1]: max((int(g[2]), g[0]) for g in y if g[1] == f[1]) for f in y}
        last = [f for f in y if revision[f[1]][1] == f[0]]
        print("GPS notices saved   %d" % len(ids))
        print("notices parsed      %d" % (len(ids) - len(failed)))
        print("notices failed      %d" % len(failed))
        print("test windows        %d" % len(lines))
        for year in sorted({f[5][:4] for f in y}):
            print("  starting in %s  %d, or %d from the latest revisions of %d tests" % (
                year, sum(f[5][:4] == year for f in y), sum(f[5][:4] == year for f in last),
                len({f[1] for f in last if f[5][:4] == year})))
        return
    ok = True
    for path, got in ((OUT, lines), (FAILED, failed)):
        got = "".join(l + "\n" for l in got)
        if mode == "check":
            if not os.path.exists(path) or open(path, encoding="utf-8").read() != got:
                ok = False
                print("differs from raw pages: " + path)
        else:
            open(path, "w", encoding="utf-8").write(got)
    if mode == "check" and ok:
        print("ok: %d windows from %d notices, %d failed" % (len(lines), len(ids), len(failed)))
    sys.exit(not ok)


if __name__ == "__main__":
    main()
