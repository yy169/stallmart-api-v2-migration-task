#!/usr/bin/env bash
# Checks the verifier itself:
#   initial workspace  -> must FAIL overall, but PASS every regression test (TestR*)
#   reference solution -> must PASS
#   each broken variant (verifier/mutants/m*.diff) -> must be caught
#   each alternative correct variant (verifier/mutants/alt*.diff) -> must PASS,
#     including its own go vet and unit tests
# Variants are built by applying the diff to a copy of solution/ with git apply.
# Diffs must not delete files (git apply on Windows can leave 0-byte files).
# A broken variant only counts as caught when it builds, passes go vet, the
# verifier builds and starts its services, and at least one named black-box
# test (TestR01_..., TestF01_..., TestP01_..., TestX01_...) FAILs.
# Needs bash, Go >= 1.22, git, grep, awk, paste.
set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT; trap 'exit 130' INT TERM
v() { (cd "$root/verifier" && WORKSPACE="$1" go test -count=1 -timeout 600s ./... >"$tmp/out" 2>&1); }
fails() { grep -E '^--- FAIL' "$tmp/out" | awk '{print $3}' | paste -sd, -; }
# real catch: named test failures, nothing else wrong (build/setup errors)
real_catch() {
  local f n; f="$(fails)"
  [ -n "$f" ] || return 1
  grep -qE '^build .* failed|^# |^panic:' "$tmp/out" && return 1
  for n in ${f//,/ }; do [[ "$n" =~ ^Test[RFPX][0-9]{2}_ ]] || return 1; done
  return 0
}
buildvet() { (cd "$1" && go build ./... && go vet ./...) >"$tmp/bv" 2>&1; }
fail=0
echo "go: $(go version)"
v "$root/workspace" && { echo "FAIL: initial workspace passed"; fail=1; } \
  || { real_catch && echo "ok   initial workspace fails: $(fails)" || { echo "FAIL: initial workspace did not fail cleanly"; cat "$tmp/out"; fail=1; }; }
(cd "$root/verifier" && WORKSPACE="$root/workspace" go test -count=1 -run 'TestR' ./... >"$tmp/out" 2>&1) \
  && echo "ok   initial workspace passes all regression tests (TestR*)" || { echo "FAIL: regression on initial workspace"; cat "$tmp/out"; fail=1; }
v "$root/solution" && echo "ok   reference solution passes" || { echo "FAIL: solution"; cat "$tmp/out"; fail=1; }
for d in "$root"/verifier/mutants/*.diff; do
  n="$(basename "$d" .diff)"; rm -rf "$tmp/v"; cp -r "$root/solution" "$tmp/v"
  if grep -qE '^(\+\+\+ /dev/null|deleted file mode)' "$d"; then echo "FAIL: $n deletes files"; fail=1; continue; fi
  (cd "$tmp/v" && git apply -p1 "$d") || { echo "FAIL: patch $n does not apply"; fail=1; continue; }
  if ! buildvet "$tmp/v"; then echo "FAIL: $n does not build / vet"; cat "$tmp/bv"; fail=1; continue; fi
  if [[ "$n" == alt* ]]; then
    if ! (cd "$tmp/v" && go test -count=1 ./... >"$tmp/out" 2>&1); then echo "FAIL: $n unit tests"; cat "$tmp/out"; fail=1; continue; fi
    v "$tmp/v" && echo "ok   $n (correct alternative) passes vet, unit tests and verifier" || { echo "FAIL: $n should pass"; cat "$tmp/out"; fail=1; }
  else
    if v "$tmp/v"; then echo "FAIL: $n should be caught"; fail=1
    elif ! real_catch; then echo "FAIL: $n not a real catch (empty caught list, unnamed failure, or build/setup error)"; cat "$tmp/out"; fail=1
    else echo "ok   $n is caught: $(fails)"; fi
  fi
done
exit $fail
