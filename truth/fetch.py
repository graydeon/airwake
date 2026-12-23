#!/usr/bin/env python3
"""Fetch FAA notices about GPS testing from faasafety.gov. Standard library only.

Walks notice ids upward, one request at a time. Every id that holds a notice gets
one line in seen.txt. Notices that mention GPS are saved unchanged in raw/, with
the PDF they link to. Notices that have not expired are fetched again on each run,
because the FAA can edit them in place; a changed copy is saved beside the first.
"""
import datetime, html, os, re, sys, time, urllib.error, urllib.parse, urllib.request
import raw

HERE = os.path.dirname(os.path.abspath(__file__))
RAW, SEEN = os.path.join(HERE, "raw"), os.path.join(HERE, "seen.txt")
PAGE = "https://www.faasafety.gov/SPANS/noticeView.aspx?nid=%d"
FIRST = 14700      # 24 October 2025; earlier than any notice for a 2026 test
PAST_END = 25      # stop after this many empty ids beyond the newest notice
LATE = 150         # an empty id this close to the newest may still be filled in
PAUSE = 1.0
GPS = r"(?i)\bG[PN]SS?\s+interference|interference\s+test|\bG[PN]SS?\s+(?:jamming\s+)?test"


def address(nid, link):
    """Full address of a link on a notice page. One page has "http://ttps://www.faasafety.gov/..."."""
    url = urllib.parse.urljoin(PAGE % nid, link.strip())
    return re.sub(r"^https?:/+(?:h?ttps?:/+)?", "https://", url).replace(" ", "%20")


def get(url):
    parts = urllib.parse.urlsplit(url)
    if parts.hostname not in ("www.faasafety.gov", "faasafety.gov"):
        raise ValueError("link leaves faasafety.gov: " + url)
    url = urllib.parse.urlunsplit(parts._replace(path=urllib.parse.quote(parts.path, safe="/%()")))
    req = urllib.request.Request(url, headers={"User-Agent": "airwake-collector/0.1"})
    for wait in (10, 30, None):
        time.sleep(PAUSE)
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                return r.read()
        except urllib.error.HTTPError as e:
            if e.code in (403, 429):
                sys.exit("%s: HTTP %d. The site is refusing us; stopping." % (url, e.code))
            if e.code < 500 or wait is None:
                raise
        except OSError:
            if wait is None:
                raise
        time.sleep(wait)


def text(markup):
    markup = re.sub(r"(?is)<(script|style)\b.*?</\1>", "", markup)
    markup = html.unescape(re.sub(r"<[^>]+>", "\n", markup))
    return re.sub(r"\s*\n\s*", "\n", markup.replace("\xa0", " ")).strip()


def notice(page):
    """Return (number, date, title, expiry, body text, pdf links), or None if the id is empty."""
    page = page.decode("utf-8", "replace")
    start = page.find('<span id="ctl00_ContentPlaceHolder1_lblType"')
    end = page.find('<a href="https://www.dot.gov/" title=', start)
    if start < 0 or end < 0:
        raise ValueError("page layout changed")
    part = page[start:end]
    body = text(part)
    m = re.search(r"Notice Date:\n\w+, (\w+ \d+, \d{4})\nNotice Number:\n(NOTC\d+)\n(.*)", body)
    if not m:
        raise ValueError("no notice number on page")
    if m[2] == "NOTC0000":
        return None
    day = lambda s: datetime.datetime.strptime(s, "%B %d, %Y").date().isoformat()
    expiry = r"This (?:notice expired|posting will be removed) on\n\w+, (\w+ \d+, \d{4})\n?"
    exp = re.search(expiry, body)
    body = re.sub(expiry, "", body)
    links = [html.unescape(u) for u in re.findall(r'(?i)href="([^"]+\.pdf[^"]*)"', part)]
    links += re.findall(r"https?://\S+\.pdf", body)      # some pages give the address as plain text
    return m[2], day(m[1]), m[3].strip(), day(exp[1]) if exp else "-", body, list(dict.fromkeys(l.strip() for l in links))


def save(name, ext, data, same):
    """Save data unless the newest saved copy is the same. Later copies are name_YYYYMMDDTHHMMZ.ext."""
    old = copies(name, ext)
    if old and same(open(old[-1], "rb").read(), data):
        return False
    day = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%MZ")
    path = os.path.join(RAW, name + ("_" + day if old else "") + ext)
    with open(path, "wb") as f:
        f.write(data)
    return True


def copies(name, ext):
    """Saved copies of one page or PDF, oldest first."""
    pat = re.compile(re.escape(name) + r"(_\d{8}T\d{4}Z)?" + re.escape(ext))
    return sorted((os.path.join(RAW, f) for f in os.listdir(RAW) if pat.fullmatch(f)), key=lambda p: (len(p), p))


def keep(nid, page, n):
    """Save a GPS notice and its PDFs. The page carries per-request tokens, so compare its text."""
    new = save(str(nid), ".html", page, lambda a, b: notice(a)[4] == notice(b)[4])
    for i, url in enumerate(n[5]):
        try:
            pdf = get(address(nid, url))
        except (urllib.error.URLError, ValueError) as e:
            print("%d: PDF not fetched: %s (%s)" % (nid, url, e), flush=True)
            continue
        if not pdf.startswith(b"%PDF"):
            print("%d: not a PDF: %s" % (nid, url), flush=True)
            continue
        new |= save(str(nid) + ("-%d" % (i + 1) if i else ""), ".pdf", pdf, lambda a, b: a == b)
    if new:
        print("%d: saved %s" % (nid, n[2]), flush=True)


def main():
    os.makedirs(RAW, exist_ok=True)
    raw.require()
    seen = {}
    if os.path.exists(SEEN):
        for line in open(SEEN, encoding="utf-8"):
            f = line.rstrip("\n").split("\t")
            seen[int(f[0])] = f
    today = datetime.date.today().isoformat()
    newest = max((k for k, f in seen.items() if f[1] != "-"), default=FIRST)
    out = open(SEEN, "a", encoding="utf-8")

    for nid in sorted(int(f[:-5]) for f in os.listdir(RAW) if re.fullmatch(r"\d+\.html", f)):
        old = notice(open(copies(str(nid), ".html")[-1], "rb").read())
        if old[3] == "-" or old[3] >= today or (old[5] and not copies(str(nid), ".pdf")):
            page = get(PAGE % nid)
            n = notice(page)
            if n:
                keep(nid, page, n)
            else:
                print("%d: notice was removed from the site; saved copy kept" % nid, flush=True)

    nid, empty, unread = FIRST, [], 0
    while nid <= newest + PAST_END:
        if nid not in seen:
            page = get(PAGE % nid)
            try:
                n = notice(page)
            except ValueError as e:
                print("%d: not read: %s" % (nid, e), flush=True)
                unread += 1
                if unread > 5:
                    sys.exit("Too many unreadable pages; the site layout may have changed.")
                nid += 1
                continue
            if n:
                newest = max(newest, nid)
                if re.search(GPS, n[4]):
                    keep(nid, page, n)
                out.write("\t".join((str(nid), n[1], n[3], n[2])) + "\n")
                out.flush()
            else:
                empty.append(nid)
        nid += 1
    for nid in empty:
        if nid < newest - LATE:
            out.write("%d\t-\t-\tempty\n" % nid)
    out.close()
    if unread:
        sys.exit("%d pages not read; they are tried again next run." % unread)


if __name__ == "__main__":
    main()
