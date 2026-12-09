#!/bin/sh
# Writes tests/sources/duckdb-sniff-layout.json from the repository root, with DuckDB pinned (uv, PyPI).
set -eu
uv run --no-project --python 3.14 --with duckdb==2.0.1 python -I tests/sources/duckdb-sniff-layout.py tests/cases/detectLayout.json > tests/sources/duckdb-sniff-layout.json
