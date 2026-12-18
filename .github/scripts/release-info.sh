#!/usr/bin/env bash
# Reads the version from openprinttag-connect/module.yaml, checks it and
# writes its CHANGELOG.md section to the file given as $1.
# Prints the version on stdout, errors go to stderr (exit 1).
set -euo pipefail

dir=openprinttag-connect
notes=${1:?usage: release-info.sh <notes-file>}

version=$(sed -n -E 's/^version:[[:space:]]*"?([^"[:space:]#]+)"?[[:space:]]*(#.*)?$/\1/p' "$dir/module.yaml" | head -n1)
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "::error file=$dir/module.yaml::version '$version' is not x.y.z (e.g. 0.1.6)" >&2
  exit 1
fi

if [[ -n ${NOTES_OPTIONAL:-} ]]; then
  : > "$notes"
  echo "$version"
  exit 0
fi

awk -v h="## $version" '
  { sub(/\r$/, "") }
  $0 == h { found = 1; next }
  /^## /  { found = 0 }
  found
' "$dir/CHANGELOG.md" | sed '/./,$!d' > "$notes"
if ! grep -q '[^[:space:]]' "$notes"; then
  echo "::error file=$dir/CHANGELOG.md::no '## $version' section (or it is empty)" >&2
  exit 1
fi

echo "$version"
