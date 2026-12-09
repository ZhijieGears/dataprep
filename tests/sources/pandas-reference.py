# Runs pandas, the most used table library, on the cases of tests/cases that it can express, and prints what it
# gives: profileColumns (count, nulls, distinct, mean, std, quartiles, min, max of number columns), mapTable,
# normalizeColumns without a language or the D1 Gears, pivotTable (pivot_table), splitTable (groupby, iloc) and
# mergeTables in join mode (merge). Every cell is read as text (dtype=str), nulls as the case says. Run by
# tests/sources/pandas-reference.sh.
import json
import re
import sys
import unicodedata

import pandas as pd

root = sys.argv[1]


def cases(op):
    return json.load(open(f"{root}/tests/cases/{op}.json", encoding="utf-8"))["cases"]


def frame(t):
    rows = [r + [""] * (len(t["columns"]) - len(r)) for r in t["rows"]]
    return pd.DataFrame(rows, columns=t["columns"], dtype=object)


def nulls_of(req):
    return req.get("nulls", [""])


out = {"profileColumns": [], "mapTable": [], "normalizeColumns": [], "pivotTable": [], "splitTable": [], "mergeTables": []}

for c in cases("profileColumns"):
    req = c["request"]
    df = frame(req["table"])
    cols = []
    for name in df.columns:
        s = df[name]
        s = s[~s.isin(nulls_of(req))]
        entry = {"name": name, "count": int(s.count()), "nulls": int(len(df) - s.count()), "distinct": int(s.nunique())}
        num = pd.to_numeric(s, errors="coerce")
        if len(s) > 0 and num.notna().all() and not s.isin(["true", "false", "True", "False", "TRUE", "FALSE"]).any():
            entry.update(mean=float(num.mean()), q1=float(num.quantile(0.25)), median=float(num.quantile(0.5)),
                         q3=float(num.quantile(0.75)), min=float(num.min()), max=float(num.max()))
            if len(num) > 1:
                entry["stddev"] = float(num.std())
        cols.append(entry)
    out["profileColumns"].append({"note": c["note"], "columns": cols})

for c in cases("mapTable"):
    req = c["request"]
    df = frame(req["table"])
    nulls = nulls_of(req)
    res = pd.DataFrame(index=df.index)
    for col in req["columns"]:
        if "value" in col:
            s = pd.Series([col["value"]] * len(df), index=df.index, dtype=object)
        elif "join" in col:
            sep = col["join"].get("separator", " ")
            parts = df[col["join"]["columns"]].where(~df[col["join"]["columns"]].isin(nulls))
            s = parts.apply(lambda r: sep.join(v for v in r if isinstance(v, str)), axis=1)
        else:
            s = df[col["from"]]
        isnull = s.isin(nulls)
        if "codes" in col:
            codes = {}
            for k in col["codes"]:
                codes.setdefault(k["from"], k["to"])
            mapped = s.map(codes)
            unmapped = col.get("unmapped", "keep")
            fill = s if unmapped in ("keep", "problem") else pd.Series([""] * len(s), index=s.index)
            s = mapped.fillna(fill).where(~isnull, s)
        if "default" in col:
            s = s.where(~isnull, col["default"])
        res[col["name"]] = s
    out["mapTable"].append({"note": c["note"], "rows": res.astype(str).values.tolist()})

for c in cases("normalizeColumns"):
    req = c["request"]
    steps = [s for col in req["columns"] for s in col["steps"]]
    if any(s["op"] in ("unit", "date") or "language" in s for s in steps):
        continue
    df = frame(req["table"])
    nulls = nulls_of(req)
    for col in req["columns"]:
        s = df[col["column"]]
        keep = s.isin(nulls)
        for st in col["steps"]:
            op = st["op"]
            if op == "trim":
                s = s.str.strip()
            elif op == "collapse_space":
                s = s.str.replace(r"\s+", " ", regex=True).str.strip()
            elif op in ("nfc", "nfkc"):
                s = s.map(lambda v: unicodedata.normalize(op.upper(), v))
            elif op == "upper":
                s = s.str.upper()
            elif op == "lower":
                s = s.str.lower()
            elif op == "title":
                s = s.str.title()
        df[col["column"]] = s.where(~keep, df[col["column"]])
    out["normalizeColumns"].append({"note": c["note"], "rows": df.values.tolist()})

agg = {"sum": "sum", "count": "count", "min": "min", "max": "max"}
for c in cases("pivotTable"):
    req = c["request"]
    a = req.get("aggregate", "none")
    if a not in agg:
        continue
    df = frame(req["table"])
    nulls = nulls_of(req)
    df = df[~df[req["key"]].isin(nulls)]
    v = df[req["value"]].where(~df[req["value"]].isin(nulls))
    if a != "count":
        v = pd.to_numeric(v, errors="coerce")
    df = df.assign(**{req["value"]: v})
    p = df.pivot_table(index=req["index"] or None, columns=req["key"], values=req["value"], aggfunc=agg[a], dropna=False, sort=False)
    cells = []
    for idx, row in p.iterrows():
        for key, val in row.items():
            if pd.isna(val):
                continue
            idx_t = list(idx) if isinstance(idx, tuple) else ([idx] if req["index"] else [])
            cells.append([str(x) for x in idx_t] + [str(key), repr(float(val))])
    out["pivotTable"].append({"note": c["note"], "cells": cells})

for c in cases("splitTable"):
    req = c["request"]
    df = frame(req["table"])
    if "rows_per_part" in req:
        n = req["rows_per_part"]
        parts = [df.iloc[i:i + n] for i in range(0, len(df), n)]
        keys = [None] * len(parts)
    else:
        keys, parts = [], []
        for k, g in df.groupby(req["by"], sort=False, dropna=False):
            keys.append(list(k))
            parts.append(g)
    out["splitTable"].append({"note": c["note"], "parts": [{"key": k, "rows": p.values.tolist()} for k, p in zip(keys, parts)]})

how = {"inner": "inner", "left": "left", "full": "outer"}
for c in cases("mergeTables"):
    req = c["request"]
    if req["mode"] != "join":
        continue
    dfs = [frame(t) for t in req["tables"]]
    res = dfs[0]
    for d in dfs[1:]:
        res = res.merge(d, on=req["keys"], how=how[req.get("how", "inner")])
    cols = req["keys"] + [x for x in res.columns if x not in req["keys"]]
    out["mergeTables"].append({"note": c["note"], "columns": cols, "rows": res[cols].fillna("").values.tolist()})

json.dump({
    "reference": {"name": "pandas", "version": pd.__version__, "runtime": "Python %d.%d.%d" % sys.version_info[:3],
                  "settings": "DataFrame of str cells; describe-like statistics, Series.map, str methods, pivot_table, groupby(sort=False), merge"},
    **out,
}, sys.stdout, ensure_ascii=False, indent=1)
print()
