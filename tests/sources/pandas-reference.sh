#!/bin/sh
# Writes tests/sources/pandas-reference.json from the repository root, with pandas pinned (uv, PyPI).
set -eu
uv run --no-project --python 3.14 --with pandas==3.1.2 python -I tests/sources/pandas-reference.py . > tests/sources/pandas-reference.json
