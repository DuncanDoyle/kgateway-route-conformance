#!/usr/bin/env bash
# Validates .github/runner-matrix.json and prints one "minor/profile" cell per
# line. The file must hold exactly one JSON value: a non-empty array of
# {"minor": "N.M", "profile": "<name>"}. Profiles follow ProfilePattern in
# runner/internal/report (no spaces or "/"), so each cell stays one argument.
set -euo pipefail
file="$(git rev-parse --show-toplevel)/.github/runner-matrix.json"
jq -e -s 'length == 1 and (.[0] | type == "array" and length > 0 and all(.[];
  type == "object" and (keys == ["minor", "profile"])
  and (.minor | type == "string" and test("\\A[0-9]+\\.[0-9]+\\z"))
  and (.profile | type == "string" and test("\\A[A-Za-z0-9][A-Za-z0-9_.,=-]*\\z"))))' "$file" > /dev/null ||
  { echo "::error file=.github/runner-matrix.json::want one non-empty JSON array of {\"minor\": \"2.5\", \"profile\": \"default\"}"; exit 1; }
jq -r '.[] | .minor + "/" + .profile' "$file"
