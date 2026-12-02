#!/usr/bin/env bash
# Validates .github/runner-matrix.json and prints one "minor/profile" cell per
# line. It fails on a missing or empty list, or a cell whose minor or profile is
# not a non-empty string, so CI never runs with a silently empty matrix.
set -euo pipefail
file="$(git rev-parse --show-toplevel)/.github/runner-matrix.json"
jq -e 'type == "array" and length > 0 and all(.[];
  type == "object" and (keys == ["minor", "profile"])
  and (.minor | type == "string" and test("^[0-9]+\\.[0-9]+$"))
  and (.profile | type == "string" and length > 0))' "$file" > /dev/null ||
  { echo "::error file=.github/runner-matrix.json::want a non-empty list of {\"minor\": \"2.5\", \"profile\": \"default\"}"; exit 1; }
jq -r '.[] | .minor + "/" + .profile' "$file"
