# Runs DuckDB's CSV sniffer (sniff_csv, https://duckdb.org/docs/stable/data/csv/auto_detection) on the grid of
# every case of tests/cases/detectLayout.json, written as RFC 4180 CSV, and prints what it finds: whether the
# file has a header, how many rows it skips before it, and the type of each column. Run by
# tests/sources/duckdb-sniff-layout.sh.
import csv
import io
import json
import os
import sys
import tempfile

import duckdb

cases = json.load(open(sys.argv[1], encoding="utf-8"))["cases"]
entries = []
with tempfile.TemporaryDirectory() as tmp:
    for c in cases:
        rows = c["request"]["rows"]
        path = os.path.join(tmp, "t.csv")
        with open(path, "w", encoding="utf-8", newline="") as f:
            csv.writer(f, lineterminator="\n").writerows(rows)
        entry = {"note": c["note"]}
        try:
            con = duckdb.connect()
            r = con.execute("SELECT HasHeader, SkipRows, Columns FROM sniff_csv(?, sample_size = -1)", [path]).fetchone()
            entry["has_header"] = r[0]
            entry["skip_rows"] = r[1]
            entry["types"] = [col["type"] for col in r[2]]
        except Exception as e:
            entry["error"] = type(e).__name__
        entries.append(entry)

out = {
    "reference": {
        "name": "DuckDB",
        "version": duckdb.__version__,
        "runtime": "Python %d.%d.%d" % sys.version_info[:3],
        "settings": "sniff_csv(path, sample_size = -1) on the case's rows written as CSV",
    },
    "entries": entries,
}
json.dump(out, sys.stdout, ensure_ascii=False, indent=1)
print()
