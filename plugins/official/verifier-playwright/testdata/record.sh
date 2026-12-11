#!/bin/sh
# Records the replay output of the verifier-playwright provider: runs Playwright Test on each candidate of testdata/candidates
# with testdata/config/playwright.config.mjs and writes the redacted JSON report, its exit status and the screenshots (as base64 text, <name>.png.b64: neutral roots hold no binary file) under
# replay/recordings/<sha256 of "kit-candidate:<name>">/. Needs node, an installed Playwright package (PW_MODULES, the
# node_modules that holds playwright) and a Chromium headless shell (PW_CHROME). The work and output directories are rewritten to
# /work and /output and the home directory to /home/redacted, so a recording names no machine.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
rec="$here/../replay/recordings"
: "${PW_MODULES:?the node_modules directory that holds playwright}"
: "${PW_CHROME:?the Chromium headless shell executable}"
tmp=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$tmp"' EXIT
for name in clean seeded skipped; do
  sum=$(printf 'kit-candidate:%s' "$name" | shasum -a 256 | cut -d' ' -f1)
  work="$tmp/$name" out="$tmp/$name-out"
  cp -R "$here/candidates/$name" "$work"
  cp "$here/config/playwright.config.mjs" "$work/numinance.playwright.config.mjs"
  ln -s "$PW_MODULES" "$work/node_modules"
  code=0
  (cd "$work" && PW_CHROME="$PW_CHROME" node node_modules/playwright/cli.js test --config "$work/numinance.playwright.config.mjs" \
    --reporter=json --forbid-only --output "$out" >"$tmp/$name.json") || code=$?
  mkdir -p "$rec/$sum"
  sed -e "s#$out#/output#g" -e "s#$work#/work#g" -e "s#$HOME#/home/redacted#g" "$tmp/$name.json" >"$rec/$sum/playwright.out"
  printf '{"check":"playwright","candidate":"%s","exit_code":%s}\n' "$name" "$code" >"$rec/$sum/playwright.json"
  rm -rf "$rec/$sum/output"
  if [ -d "$out" ]; then
    (cd "$out" && find . -name '*.png' -type f | while read -r f; do mkdir -p "$rec/$sum/output/$(dirname "$f")"; base64 <"$f" >"$rec/$sum/output/$f.b64"; done)
  fi
done
