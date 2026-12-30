// Package decimal implements exact base-10 decimal arithmetic for the
// Primebrick fabric — the Go port of @primebrick/decimal: value = v × 10^-scale
// on math/big (Java BigDecimal semantics: unscaled bigint + integer scale).
// This is the only in-memory form that round-trips PostgreSQL `numeric`
// exactly and keeps +, -, *, cmp as pure ALU bigint operations.
//
// Decimal is a value object: every operation returns a NEW value and the
// internal magnitude is never mutated after construction. Two Decimals may
// differ in scale while being numerically equal (1.0 vs 1.00) — use [Eq] for
// value equality and [StrictEq] when scale must match.
//
// periodic is a provenance flag: true when a producing operation (today:
// division) truncated a non-terminating base-10 expansion at the chosen
// scale. It propagates through arithmetic — a value derived from an
// approximated input stays flagged.
//
// Division is the two-semantics world (ratified 2026-12-16 after the live
// PG18 harness exposed the divergence, mirror of the decimal-rs contract):
// [Exact] (the library default, cross-language with the TypeScript reference)
// derives the scale from the exact base-10000 weight of the true quotient —
// numerically identical to PostgreSQL, trailing zeros may differ;
// [PostgreSql] applies the verbatim select_div_scale estimation — byte-exact
// with what the database itself produces.
//
// Zero runtime dependencies — Go is the one language of the constellation
// whose stdlib already carries arbitrary-precision integers.
package decimal

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"sync"
)

// Decimal — immutable arbitrary-precision base-10 number.
// value = v × 10^-scale. Construct via [Dec], [Parse], [TryParse],
// [FromBigInt], [FromNumber] — never literal: the invariants are enforced.
type Decimal struct {
	v        *big.Int // unscaled integer — never mutated after construction
	scale    int      // base-10 digits after the decimal point, always >= 0
	periodic bool     // provenance: a truncated non-terminating expansion
}

// raw constructor — takes OWNERSHIP of v (the caller must not mutate it
// afterwards). Internal arithmetic always builds fresh magnitudes.
func raw(v *big.Int, scale int, periodic bool) Decimal {
	if scale < 0 {
		throw(CodeInvalidScale, "Decimal scale must be a non-negative integer, got "+strconv.Itoa(scale))
	}
	return Decimal{v: v, scale: scale, periodic: periodic}
}

// V returns a COPY of the unscaled integer (value = v × 10^-scale). The copy
// is the immutability contract: the internal magnitude is never shared.
func (d Decimal) V() *big.Int { return new(big.Int).Set(d.v) }

// Scale — number of base-10 digits after the decimal point.
func (d Decimal) Scale() int { return d.scale }

// Periodic — true when the value was produced by a truncated non-terminating
// division (or derived from one).
func (d Decimal) Periodic() bool { return d.periodic }

// String — canonical plain decimal string, e.g. `-12.3400` (scale preserved)
// — the exact mirror of the reference toString. Implements fmt.Stringer.
func (d Decimal) String() string {
	neg := d.v.Sign() < 0
	mag := new(big.Int).Abs(d.v).String()
	if len(mag) < d.scale+1 {
		mag = strings.Repeat("0", d.scale+1-len(mag)) + mag
	}
	body := mag
	if d.scale != 0 {
		cut := len(mag) - d.scale
		body = mag[:cut] + "." + mag[cut:]
	}
	if neg {
		return "-" + body
	}
	return body
}

// ToWireString — wire form for ext-json: `"12.34d"`, a self-describing
// string so the value survives naive parsing visibly typed and can be
// revived by schema-aware hydration ([FromWire]).
func (d Decimal) ToWireString() string { return d.String() + "d" }

// ToNumber — lossy coercion, may round. Use only for display hints, never
// for math. Mirror of the reference toNumber.
func (d Decimal) ToNumber() float64 {
	f, _ := strconv.ParseFloat(d.String(), 64)
	return f
}

// ─── powers of ten (lazy cache — ALU-fast rescales) ──────────────────────────

var (
	pow10Mu    sync.Mutex
	pow10Cache = []*big.Int{big.NewInt(1)}
)

// pow10 internal — returns the CACHED magnitude (never mutated by any
// internal path; big.Int arithmetic always allocates fresh results).
func pow10(n int) *big.Int {
	if n < 0 {
		throw(CodeInvalidScale, "pow10 exponent must be a non-negative integer, got "+strconv.Itoa(n))
	}
	pow10Mu.Lock()
	defer pow10Mu.Unlock()
	for len(pow10Cache) <= n {
		pow10Cache = append(pow10Cache, new(big.Int).Mul(pow10Cache[len(pow10Cache)-1], big.NewInt(10)))
	}
	return pow10Cache[n]
}

// Pow10 — 10^n exactly, mirror of the reference pow10. Returns a copy.
func Pow10(n int) *big.Int { return new(big.Int).Set(pow10(n)) }

// ─── parsing ─────────────────────────────────────────────────────────────────

// TryParse parses a decimal string into unscaled form — the fallible
// input-is-data entry point. Mirror of the reference grammar
// (primebrick-decimal/src/decimal.ts DEC_RE):
//
//	accepts: "12", "-0.5", ".5", "5.", "1.5e3", "1E-3", "+4"
//	rejects: NaN, Infinity, empty strings, hex, trailing garbage
//	scale is preserved as written ("1.230" → scale 3)
func TryParse(input string) (Decimal, error) {
	s := strings.TrimSpace(input)
	lower := strings.ToLower(s)
	if strings.Contains(lower, "nan") || strings.Contains(lower, "inf") {
		return Decimal{}, &DecimalError{CodeNonFinite, "Decimal cannot represent non-finite value: " + strconv.Quote(input)}
	}
	invalid := func() (Decimal, error) {
		return Decimal{}, &DecimalError{CodeInvalidInput, "Not a decimal string: " + strconv.Quote(input)}
	}

	pos := 0
	negative := false
	if pos < len(s) && (s[pos] == '+' || s[pos] == '-') {
		negative = s[pos] == '-'
		pos++
	}
	intStart := pos
	for pos < len(s) && s[pos] >= '0' && s[pos] <= '9' {
		pos++
	}
	intPart := s[intStart:pos]
	fracPart := ""
	if pos < len(s) && s[pos] == '.' {
		pos++
		fracStart := pos
		for pos < len(s) && s[pos] >= '0' && s[pos] <= '9' {
			pos++
		}
		fracPart = s[fracStart:pos]
	}
	var exp int64
	if pos < len(s) && (s[pos] == 'e' || s[pos] == 'E') {
		pos++
		expStart := pos
		if pos < len(s) && (s[pos] == '+' || s[pos] == '-') {
			pos++
		}
		expDigitsStart := pos
		for pos < len(s) && s[pos] >= '0' && s[pos] <= '9' {
			pos++
		}
		if expDigitsStart == pos {
			return invalid() // "1e" — exponent marker without digits
		}
		var err error
		exp, err = strconv.ParseInt(s[expStart:pos], 10, 64)
		if err != nil {
			return invalid()
		}
	}
	if pos != len(s) {
		return invalid() // trailing garbage — regex-anchored exactness
	}
	if intPart == "" && fracPart == "" {
		return invalid()
	}

	digits := intPart + fracPart
	scale := int64(len(fracPart)) - exp
	if scale < 0 {
		digits += strings.Repeat("0", int(-scale))
		scale = 0
	}
	if scale > math.MaxUint32 {
		return invalid()
	}
	v, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return invalid()
	}
	if negative {
		v.Neg(v)
	}
	return raw(v, int(scale), false), nil
}

// Parse — panicking mirror of the reference parseDecimal: invalid input is a
// bug in the caller, not data. Input-is-data paths use [TryParse].
func Parse(input string) Decimal {
	d, err := TryParse(input)
	if err != nil {
		panic(err)
	}
	return d
}

// ─── coercion — the DecimalInput mirror ──────────────────────────────────────

// Dec coerces anything the reference `DecimalInput` union accepts:
// [Decimal] (pass-through), string (PG text form or the "…d" wire form),
// every integer width (scale 0), *big.Int (scale 0), float32/float64
// (shortest round-trip — 0.1 stays "0.1", non-finite rejected). Invalid
// input panics with the typed error, mirroring the reference throw; use the
// Try* entry points when failure is expected input, not a bug.
func Dec(input any) Decimal {
	switch x := input.(type) {
	case Decimal:
		return x
	case *Decimal:
		return *x
	case string:
		s := strings.TrimSpace(x)
		if strings.HasSuffix(s, "d") || strings.HasSuffix(s, "D") {
			s = s[:len(s)-1]
		}
		return Parse(s)
	case *big.Int:
		return raw(new(big.Int).Set(x), 0, false)
	case int:
		return raw(big.NewInt(int64(x)), 0, false)
	case int8:
		return raw(big.NewInt(int64(x)), 0, false)
	case int16:
		return raw(big.NewInt(int64(x)), 0, false)
	case int32:
		return raw(big.NewInt(int64(x)), 0, false)
	case int64:
		return raw(big.NewInt(x), 0, false)
	case uint:
		return raw(new(big.Int).SetUint64(uint64(x)), 0, false)
	case uint8:
		return raw(new(big.Int).SetUint64(uint64(x)), 0, false)
	case uint16:
		return raw(new(big.Int).SetUint64(uint64(x)), 0, false)
	case uint32:
		return raw(new(big.Int).SetUint64(uint64(x)), 0, false)
	case uint64:
		return raw(new(big.Int).SetUint64(x), 0, false)
	case float32:
		return floatToDecimal(float64(x), 32)
	case float64:
		return floatToDecimal(x, 64)
	default:
		throw(CodeInvalidInput, fmt.Sprintf("Unsupported Decimal input type: %T", input))
		panic("unreachable")
	}
}

func floatToDecimal(f float64, bitSize int) Decimal {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		throw(CodeNonFinite, "Decimal cannot represent non-finite number: "+strconv.FormatFloat(f, 'g', -1, 64))
	}
	// shortest round-trip — the same contract as the JS Number::toString the
	// reference uses: 0.1 stays "0.1", 0.1+0.2 stays honest. bitSize 32 for
	// float32 inputs: the shortest form of the value the caller actually has.
	return Parse(strconv.FormatFloat(f, 'g', -1, bitSize))
}

// FromPG — alias of [Dec]: parse a PostgreSQL numeric/decimal text value.
func FromPG(input any) Decimal { return Dec(input) }

// FromWire — alias of [Dec]: tolerates the "…d" wire suffix.
func FromWire(input any) Decimal { return Dec(input) }

// FromString — alias of [Dec].
func FromString(input any) Decimal { return Dec(input) }

// FromNumber — float64 coercion: shortest round-trip, non-finite rejected.
func FromNumber(n float64) Decimal { return floatToDecimal(n, 64) }

// TryFromNumber — fallible mirror of [FromNumber]: invalid input is data
// here, not a bug.
func TryFromNumber(n float64) (Decimal, error) {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return Decimal{}, &DecimalError{CodeNonFinite, "Decimal cannot represent non-finite number: " + strconv.FormatFloat(n, 'g', -1, 64)}
	}
	return TryParse(strconv.FormatFloat(n, 'g', -1, 64))
}

// FromBigInt — unscaled + scale direct construction. The magnitude is copied:
// the immutability contract never shares caller memory.
func FromBigInt(v *big.Int, scale int) Decimal {
	return raw(new(big.Int).Set(v), scale, false)
}

// IsPeriodic — true when the value was produced by a truncated
// non-terminating division.
func IsPeriodic(d any) bool { return Dec(d).periodic }

// ToPG — PostgreSQL parameter form: plain canonical decimal string, no
// "d" suffix.
func ToPG(d any) string { return Dec(d).String() }

// ToWire — wire form: "…d" suffixed string.
func ToWire(d any) string { return Dec(d).ToWireString() }
