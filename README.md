# primebrick-decimal-go

Exact base-10 decimal arithmetic for Go — `v × 10^-scale` on `math/big`,
PostgreSQL `numeric` parity proven **live against the database**, **zero
runtime dependencies**.

The Go port of the Primebrick decimal contract (TypeScript reference:
`@primebrick/decimal`). Go is the one language of the constellation whose
standard library already carries arbitrary-precision integers — nothing
external is needed, so nothing external is admitted.

```
go get github.com/michaelsogos/primebrick-decimal-go/v3@latest
```

## Usage

```go
import decimal "github.com/michaelsogos/primebrick-decimal-go/v3"

total := decimal.Mul(decimal.Add("10.00", "0.50"), 3)  // 31.50
third := decimal.Div(1, 3)                             // 0.33333333333333333333 — periodic flag set
decimal.IsPeriodic(third)                              // true

// division is the two-semantics world:
decimal.Div(1, 3)                                      // exact default — numerically identical to PG
decimal.DivSemantics(1, 3, decimal.PostgreSql)         // verbatim select_div_scale — byte-exact with the database

// explicit scale and rounding — HALF_UP (= PostgreSQL round()) is the default
decimal.DivOpts(7, 2, decimal.Scale(0))                          // 4
decimal.DivOpts(5, 2, decimal.Scale(0), decimal.ModeHalfEven)    // 2 — banker's rounding

// wire and database forms
decimal.ToWire(decimal.Dec("12.34"))   // "12.34d" — self-describing ext-json form
decimal.ToPG(decimal.Dec("12.3400"))   // "12.3400" — plain form, scale preserved

// inputs are anything the reference union accepts: strings, every int width,
// *big.Int, float32/64 (shortest round-trip — 0.1 stays "0.1", NaN/±Inf rejected)
decimal.Mod(-10, 3)   // -1 — truncated semantics, like SQL
```

## The contract in one paragraph

A `Decimal` is an immutable value object: unscaled bigint + non-negative
integer scale, value = `v × 10^-scale`. Scale is per-value and significant
(`12.3400` has scale 4) — `Eq` is scale-blind, `StrictEq` structural. The
`periodic` flag records that a division truncated a non-terminating
expansion, and propagates through arithmetic. Division scale follows the
PostgreSQL rule — minimum 16 significant digits, never less than the operand
scales. Every operation is verified byte-for-byte against a live PostgreSQL
18: the database is the oracle, never frozen golden values.

## Authoring

The enforcement chain (pinned toolchain container, 10 rings from gofmt to
SBOM), the live-oracle parity harness and the release machinery are
documented in `AGENTS.md`.

## License

MIT — see [LICENSE](LICENSE).
