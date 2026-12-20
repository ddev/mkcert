#!/usr/bin/env bash
# Checks that each given Windows executable has a valid Authenticode
# signature from the DDEV Foundation certificate with an RFC 3161 timestamp.
# Uses osslsigncode, so it runs on Linux. Adapted from ddev/ddev.
# Usage: verify-windows-signatures.sh <file>...
set -eu -o pipefail

if [ $# -eq 0 ]; then echo "Usage: $0 <file>..."; exit 1; fi
failed=0
for f in "$@"; do
  if [ ! -f "${f}" ]; then
    echo "FAIL ${f}: missing"
    failed=1
    continue
  fi
  out=""
  # osslsigncode fetches CRLs, so retry a network failure before judging.
  for _ in 1 2 3; do
    out=$(osslsigncode verify -in "${f}" 2>&1) || true
    if grep -q '^Signature verification: ok' <<<"${out}"; then break; fi
    sleep 5
  done
  if ! grep -q '^Signature verification: ok' <<<"${out}"; then
    echo "FAIL ${f}: signature missing or invalid"
    echo "${out}" | tail -5
    failed=1
  # osslsigncode versions print the subject as "CN=DDEV Foundation, ..." or
  # "/.../O=DDEV Foundation/CN=DDEV Foundation".
  elif ! grep -Eq 'Subject: (.*/)?CN=DDEV Foundation(,|$)' <<<"${out}"; then
    echo "FAIL ${f}: not signed by DDEV Foundation"
    failed=1
  elif ! grep -q 'Timestamp time:' <<<"${out}"; then
    echo "FAIL ${f}: signature has no timestamp"
    failed=1
  else
    echo "ok   ${f}"
  fi
done

if [ "${failed}" != "0" ]; then echo "Windows signature verification failed"; exit 1; fi
echo "All Windows signatures verified"
