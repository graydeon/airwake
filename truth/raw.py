#!/usr/bin/env python3
"""Keep the saved FAA pages as archives outside git. raw.sha256 names every archive.

  raw.py get     download any archive not here yet, check it against raw.sha256, unpack into raw/
  raw.py pack    put files in raw/ that no archive holds into a new archive, and add its checksum

Archives are never changed once made. Each run that finds something new makes one more.
"""
import datetime, hashlib, os, shutil, sys, tarfile, urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
RAW, ARCHIVES, SUMS = (os.path.join(HERE, n) for n in ("raw", "archives", "raw.sha256"))
URL = "https://github.com/graydeon/airwake/releases/download/faa-notices/"


def digest(path):
    with open(path, "rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def listed():
    """(checksum, name) of every archive, oldest first."""
    if not os.path.exists(SUMS):
        return []
    return [line.split() for line in open(SUMS, encoding="utf-8")]


def held():
    """Names of all files the archives hold. Stops if an archive is absent or altered."""
    names = set()
    for want, name in listed():
        path = os.path.join(ARCHIVES, name)
        if not os.path.exists(path):
            sys.exit("%s is not here; run raw.py get" % name)
        if digest(path) != want:
            sys.exit("%s does not match raw.sha256" % name)
        with tarfile.open(path) as t:
            names.update(t.getnames())
    return names


def require():
    """Stop unless raw/ has every archived file, so a partial copy never shortens the record."""
    absent = {n for n in held() if not os.path.exists(os.path.join(RAW, n))}
    if absent:
        sys.exit("%d saved files are not in raw/; run raw.py get" % len(absent))


def get():
    os.makedirs(ARCHIVES, exist_ok=True)
    os.makedirs(RAW, exist_ok=True)
    for want, name in listed():
        path = os.path.join(ARCHIVES, name)
        if not os.path.exists(path):
            print("downloading " + name, flush=True)
            with urllib.request.urlopen(URL + name, timeout=60) as r, open(path + ".part", "wb") as f:
                shutil.copyfileobj(r, f)
            if digest(path + ".part") != want:
                sys.exit("%s.part does not match raw.sha256" % path)
            os.rename(path + ".part", path)
        elif digest(path) != want:
            sys.exit("%s does not match raw.sha256" % path)
        with tarfile.open(path) as t:
            t.extractall(RAW, filter="data")
    print("%d archives checked and unpacked" % len(listed()))


def pack():
    new = sorted(set(os.listdir(RAW)) - held())
    if not new:
        return
    os.makedirs(ARCHIVES, exist_ok=True)
    name = "faa-notices-%s.tar.gz" % datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    path = os.path.join(ARCHIVES, name)
    with tarfile.open(path, "x:gz") as t:
        for f in new:
            t.add(os.path.join(RAW, f), f, filter=lambda i: i.replace(uid=0, gid=0, uname="", gname="", mode=0o644, deep=False))
    with open(SUMS, "a", encoding="utf-8") as f:
        f.write("%s  %s\n" % (digest(path), name))
    print(path)      # the only output, so a script can upload it


if __name__ == "__main__":
    if sys.argv[1:] == ["get"]:
        get()
    elif sys.argv[1:] == ["pack"]:
        pack()
    else:
        sys.exit(__doc__)
