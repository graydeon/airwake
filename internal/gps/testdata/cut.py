#!/usr/bin/env python3
"""Cut day.tar out of the real day 2026-12-21: cut.py PROD_TRACES_DIR
Kept: hex, time, position, speed, source and accuracy. Left out: registration, owner, type, flight number."""
import gzip, io, json, os, sys, tarfile
CUT = {  # hex: (first, last) second
    "7815d9": (56000, 62000), "781225": (56000, 62000),  # lost over Estonia
    "151e7a": (54000, 60000), "152069": (54000, 60000),  # low NIC in the same cell-hour
    "89630e": (82800, 86400), "896364": (82800, 86400),  # near Dubai, then sending 0N 0E
    "3c6637": (39000, 41000),                            # another aircraft of the Baltic
}
out = tarfile.open(os.path.dirname(os.path.abspath(__file__)) + "/day.tar", "w", format=tarfile.USTAR_FORMAT)
for hex, (a, b) in CUT.items():
    d = json.loads(gzip.open(f"{sys.argv[1]}/{hex[-2:]}/trace_full_{hex}.json").read())
    trace = []
    for q in d["trace"]:
        if a <= q[0] <= b:
            q[8] = q[8] and {k: q[8][k] for k in ("nic", "rc", "nac_p", "sil") if k in q[8]}
            trace.append(q)
    body = gzip.compress(json.dumps({"icao": hex, "timestamp": d["timestamp"], "trace": trace}, separators=(",", ":")).encode(), mtime=0)
    h = tarfile.TarInfo(f"./traces/{hex[-2:]}/trace_full_{hex}.json"); h.size = len(body)
    out.addfile(h, io.BytesIO(body))
out.close()
