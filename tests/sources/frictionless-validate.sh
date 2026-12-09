#!/bin/sh
# Writes tests/sources/frictionless-validate.json from the repository root, with frictionless pinned (uv, PyPI).
set -eu
uv run --no-project --python 3.14 --with frictionless==5.21.0 python -I tests/sources/frictionless-validate.py tests/cases/validateRows.json > tests/sources/frictionless-validate.json
