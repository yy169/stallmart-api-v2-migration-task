#!/usr/bin/env bash
# Checks the verifier itself:
#   initial workspace  -> must FAIL overall, but PASS every regression test (TestR*)
#   reference solution -> must PASS
#   each broken variant (verifier/mutants/m*.diff) -> must FAIL
#   each alternative correct variant (verifier/mutants/alt*.diff) -> must PASS
# Variants are built by applying the diff to a copy of solution/. A broken
# variant only counts as caught when it builds and at least one test FAILs.
set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
v() { (cd "$root/verifier" && WORKSPACE="$1" go test -count=1 -timeout 600s ./... >"$tmp/out" 2>&1); }
fails() { grep -E '^--- FAIL' "$tmp/out" | awk '{print $3}' | paste -sd, -; }
fail=0
echo "go: $(go version)"
v "$root/workspace" && { echo "FAIL: initial workspace passed"; fail=1; } || echo "ok   initial workspace fails: $(fails)"
(cd "$root/verifier" && WORKSPACE="$root/workspace" go test -count=1 -run 'TestR' ./... >"$tmp/out" 2>&1) \
  && echo "ok   initial workspace passes all regression tests (TestR*)" || { echo "FAIL: regression on initial workspace"; cat "$tmp/out"; fail=1; }
v "$root/solution" && echo "ok   reference solution passes" || { echo "FAIL: solution"; cat "$tmp/out"; fail=1; }
for d in "$root"/verifier/mutants/*.diff; do
  n="$(basename "$d" .diff)"; rm -rf "$tmp/v"; cp -r "$root/solution" "$tmp/v"
  (cd "$tmp/v" && git apply -p1 "$d") || { echo "FAIL: patch $n does not apply"; fail=1; continue; }
  if [[ "$n" == alt* ]]; then
    v "$tmp/v" && echo "ok   $n (correct alternative) passes" || { echo "FAIL: $n should pass"; cat "$tmp/out"; fail=1; }
  else
    if v "$tmp/v"; then echo "FAIL: $n should be caught"; fail=1
    elif [ -z "$(fails)" ]; then echo "FAIL: $n did not build or run (not a real catch)"; cat "$tmp/out"; fail=1
    else echo "ok   $n is caught: $(fails)"; fi
  fi
done
exit $fail
