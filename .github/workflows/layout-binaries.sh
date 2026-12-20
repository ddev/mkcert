#!/usr/bin/env bash
# Copies the binaries of a `goreleaser build` or `release` into
# <out>/<os>_<arch>/mkcert[.exe], the layout .goreleaser/release.yml reads
# through PREBUILT_DIR.
# Usage: layout-binaries.sh <dist> <out>
set -eu -o pipefail

dist=${1:?usage: $0 <dist> <out>}
out=${2:?usage: $0 <dist> <out>}
count=0
while read -r target path; do
  mkdir -p "${out}/${target}"
  cp "${path}" "${out}/${target}/"
  count=$((count + 1))
done < <(jq -r '.[] | select(.type == "Binary" and (.name | startswith("mkcert-") | not)) | "\(.goos)_\(.goarch) \(.path)"' "${dist}/artifacts.json")
if [ "${count}" -ne 10 ]; then
  echo "layout-binaries: expected 10 binaries in ${dist}, found ${count}" >&2
  exit 1
fi
find "${out}" -type f | sort
