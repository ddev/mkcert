#!/usr/bin/env bash
# Checks that each given macOS binary has a valid Developer ID signature from
# the DDEV Foundation with a secure timestamp and the hardened runtime, and
# that Gatekeeper accepts it as notarized. Runs on macOS. Adapted from
# ddev/ddev.
# Usage: verify-macos-signatures.sh <file>...
set -eu -o pipefail

AUTHORITY="Authority=Developer ID Application: DDEV Foundation (9HQ298V2BW)"
if [ $# -eq 0 ]; then echo "Usage: $0 <file>..."; exit 1; fi
failed=0
for f in "$@"; do
  if ! codesign --verify --strict "${f}"; then
    echo "FAIL ${f}: signature missing or invalid"
    failed=1
    continue
  fi
  info=$(codesign -dvv "${f}" 2>&1)
  if ! grep -qF "${AUTHORITY}" <<<"${info}"; then
    echo "FAIL ${f}: not signed by the DDEV Foundation Developer ID"
    failed=1
  elif ! grep -q '^Timestamp=' <<<"${info}"; then
    echo "FAIL ${f}: signature has no secure timestamp"
    failed=1
  elif ! grep -q 'flags=.*(runtime)' <<<"${info}"; then
    echo "FAIL ${f}: hardened runtime is not enabled"
    failed=1
  else
    # Gatekeeper looks up the notarization ticket online; allow for delays.
    assess=""
    for _ in 1 2 3; do
      assess=$(spctl --assess -vv --type install "${f}" 2>&1) || true
      if grep -q 'source=Notarized Developer ID' <<<"${assess}"; then break; fi
      sleep 30
    done
    if grep -q 'source=Notarized Developer ID' <<<"${assess}"; then
      echo "ok   ${f}"
    else
      echo "FAIL ${f}: Gatekeeper does not accept it as notarized"
      echo "${assess}"
      failed=1
    fi
  fi
done

if [ "${failed}" != "0" ]; then echo "macOS signature verification failed"; exit 1; fi
echo "All macOS signatures verified"
