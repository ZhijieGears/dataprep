# Validates the table of every case of tests/cases/validateRows.json that frictionless can express (no condition,
# at most one rule per column) with frictionless-py, the reference implementation of Frictionless Table Schema v1
# (https://specs.frictionlessdata.io/table-schema/), and prints the errors it finds. Run by
# tests/sources/frictionless-validate.sh.
import json
import sys

import frictionless
from frictionless import Resource, Schema

cases = json.load(open(sys.argv[1], encoding="utf-8"))["cases"]
entries = []
for c in cases:
    req = c["request"]
    rules = req.get("rules", [])
    columns = req["table"]["columns"]
    if any("when" in r for r in rules) or len({r["column"] for r in rules}) != len(rules) or "nulls" in req:
        continue
    fields = []
    for name in columns:
        field = {"name": name, "type": "string"}
        constraints = {}
        for r in rules:
            if r["column"] != name:
                continue
            field["type"] = r.get("type", "string")
            for k, v in (("required", "required"), ("unique", "unique"), ("minimum", "minimum"), ("maximum", "maximum"),
                         ("min_length", "minLength"), ("max_length", "maxLength"), ("pattern", "pattern"), ("enum", "enum")):
                if k in r:
                    constraints[v] = r[k]
        if field["type"] in ("boolean",):
            field["trueValues"] = ["true", "True", "TRUE"]
            field["falseValues"] = ["false", "False", "FALSE"]
        if constraints:
            field["constraints"] = constraints
        fields.append(field)
    descriptor = {"fields": fields}
    if req.get("unique_keys"):
        descriptor["primaryKey"] = req["unique_keys"][0]
    refs = req.get("references", [])
    if refs:
        descriptor["foreignKeys"] = [{"fields": r["columns"], "reference": {"resource": "ref", "fields": r["columns"]}} for r in refs]
    data = [columns] + req["table"]["rows"]
    resource = Resource(data=data, schema=Schema.from_descriptor(descriptor), name="main")
    if refs:
        ref = Resource(data=[refs[0]["columns"]] + refs[0]["values"], name="ref")
        package = frictionless.Package(resources=[resource, ref])
        report = package.validate()
    else:
        report = resource.validate()
    errors = []
    for task in report.tasks:
        if task.name not in (None, "main"):
            continue
        for e in task.errors:
            errors.append({"type": e.type, "row": getattr(e, "row_number", None), "field": getattr(e, "field_name", None), "note": e.note})
    entries.append({"note": c["note"], "errors": errors})

out = {
    "reference": {
        "name": "frictionless-py",
        "version": frictionless.__version__,
        "runtime": "Python %d.%d.%d" % sys.version_info[:3],
        "settings": "Resource(data).validate() with the case's rules as a Table Schema; references as a foreign key to an inline resource",
    },
    "entries": entries,
}
json.dump(out, sys.stdout, ensure_ascii=False, indent=1)
print()
