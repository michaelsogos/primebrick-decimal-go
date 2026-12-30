// Package decimal implements exact base-10 decimal arithmetic for the
// Primebrick fabric — the Go port of @primebrick/decimal: v × 10^-scale on
// math/big (stdlib), functional API, PostgreSQL numeric parity division,
// the self-describing wire format. Zero runtime dependencies by ratified
// design — Go is the one language of the constellation whose stdlib already
// carries arbitrary-precision integers.
//
// Baseline scaffold GO-W01 — the domain lands surface-per-surface against
// the conformance harness and the live PostgreSQL oracle, never before its
// spec exists. The implementation wave carries the battle-test matrix
// ported from the TypeScript reference.
package decimal
