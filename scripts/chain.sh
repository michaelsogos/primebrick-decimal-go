#!/usr/bin/env bash
# chain — the maintainer-facing enforced sequence
# (arch-polyglot-go-microservices.md §6.1):
#   fmt → vet → staticcheck → build → test -race → gosec → govulncheck
#   → go-licenses → cyclonedx-gomod → arch-lint
# First failure stops. Canonical execution is inside the pinned dev
# container — see AGENTS.md, never on the host.
set -euo pipefail

REPO_NAME="$(basename "$PWD")"
echo "== chain: ${REPO_NAME}"

echo "-- step 1/10 gofmt"
UNFORMATTED="$(gofmt -l .)"
if [ -n "$UNFORMATTED" ]; then
  echo "chain RED [gofmt]: files not canonically formatted:" >&2
  echo "$UNFORMATTED" >&2
  exit 1
fi

echo "-- step 2/10 go vet"
go vet ./...

echo "-- step 3/10 staticcheck"
staticcheck ./...

# compile gate — MUST precede gosec: gosec scans non-compilable trees without
# failing on its own (measured in the go-lane TIC), so build carries the gate.
echo "-- step 4/10 go build"
go build ./...

echo "-- step 5/10 go test -race"
go test -race ./...

echo "-- step 6/10 gosec"
gosec -quiet ./...

echo "-- step 7/10 govulncheck"
govulncheck ./...

echo "-- step 8/10 go-licenses (allow-list: permissive families)"
go-licenses check ./... --allowed_licenses=MIT,Apache-2.0,BSD-2-Clause,BSD-3-Clause,ISC

echo "-- step 9/10 cyclonedx-gomod (SBOM generability)"
SBOM_DIR="${GOCACHE:-/tmp}/chain-artifacts"
mkdir -p "$SBOM_DIR"
cyclonedx-gomod mod -json -output "$SBOM_DIR/sbom.json" .
grep -q '"bomFormat"' "$SBOM_DIR/sbom.json" || {
  echo "chain RED [cyclonedx]: SBOM generated but not a CycloneDX document" >&2
  exit 1
}

echo "-- step 10/10 arch-lint — leaf zero-dep + wire path never encoding/json"
MODULES="$(go list -m all)"
MODULE_COUNT="$(printf '%s\n' "$MODULES" | wc -l)"
if [ "$MODULE_COUNT" -ne 1 ]; then
  echo "arch-lint RED: external modules in the dependency graph — the leaf is" >&2
  echo "zero-dependency by ratified design (Q1 verdict, 2026-12-30). Graph:" >&2
  echo "$MODULES" >&2
  exit 1
fi
WIRE_OFFENDERS="$(grep -l '"encoding/json"' $(find . -name '*.go' -not -name '*_test.go' -not -path './.git/*' -type f) 2>/dev/null || true)"
if [ -n "$WIRE_OFFENDERS" ]; then
  echo "arch-lint RED: encoding/json on a non-test path — the wire is ext-json" >&2
  echo "native, hand-written (D-GO6). Offenders:" >&2
  echo "$WIRE_OFFENDERS" >&2
  exit 1
fi

echo "== chain GREEN: ${REPO_NAME}"
