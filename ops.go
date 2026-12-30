// Functional arithmetic API for Decimal — pure ALU bigint ops under the hood.
//
// Mirror of the TS reference (primebrick-decimal/src/ops.ts) with the
// two-semantics division world of the decimal-rs/decimal-cs contract
// evolution. Every function accepts any DecimalInput-shaped value and always
// returns a fresh Decimal:
//
//	total := decimal.Mul(decimal.Add(price, fee), qty)
//	third := decimal.Div(1, 3)   // 0.33333333333333333333 (exact default)
//	tax   := decimal.DivOpts(total, 8, decimal.Scale(2)) // HALF_UP default
package decimal

import (
	"math/big"
)

// RoundingMode — mirror of the reference union. The constant VALUES are the
// exact reference strings (they are contract); ModeHalfUp is PostgreSQL round()
// behaviour and the default everywhere.
type RoundingMode string

const (
	ModeUp       RoundingMode = "UP"        // away from zero
	ModeDown     RoundingMode = "DOWN"      // toward zero (truncation)
	ModeCeiling  RoundingMode = "CEILING"   // toward +Infinity
	ModeFloor    RoundingMode = "FLOOR"     // toward -Infinity
	ModeHalfUp   RoundingMode = "HALF_UP"   // ties away from zero — PostgreSQL round()
	ModeHalfDown RoundingMode = "HALF_DOWN" // ties toward zero
	ModeHalfEven RoundingMode = "HALF_EVEN" // ties to even last digit (banker's)
)

// NumericMinSigDigits — minimum significant digits preserved by automatic
// division scale — mirrors PostgreSQL NUMERIC_MIN_SIG_DIGITS (16).
const NumericMinSigDigits = 16

// The reference constants — fresh values on every call: the immutability
// contract never shares a mutable magnitude.
func ZERO() Decimal { return raw(big.NewInt(0), 0, false) }
func ONE() Decimal  { return raw(big.NewInt(1), 0, false) }
func TEN() Decimal  { return raw(big.NewInt(10), 0, false) }

func divisionByZero(what string) {
	throw(CodeDivisionByZero, "Decimal "+what+" by zero")
}

// divRound divides |n| by |d| applying mode to the discarded remainder.
// Returns the signed quotient and whether a remainder existed — exact mirror
// of the reference divRound.
func divRound(n, d *big.Int, mode RoundingMode) (*big.Int, bool) {
	neg := (n.Sign() < 0) != (d.Sign() < 0)
	na := new(big.Int).Abs(n)
	da := new(big.Int).Abs(d)
	q, r := new(big.Int).QuoRem(na, da, new(big.Int))
	if r.Sign() == 0 {
		if neg {
			q.Neg(q)
		}
		return q, false
	}
	// half = sign of (r/d − 0.5)
	half := new(big.Int).Sub(new(big.Int).Mul(r, big.NewInt(2)), da)
	halfSign := half.Sign()
	var roundUp bool
	switch mode {
	case ModeUp:
		roundUp = true
	case ModeDown:
		roundUp = false
	case ModeCeiling:
		roundUp = !neg
	case ModeFloor:
		roundUp = neg
	case ModeHalfUp:
		roundUp = halfSign >= 0
	case ModeHalfDown:
		roundUp = halfSign > 0
	case ModeHalfEven:
		roundUp = halfSign > 0 || (halfSign == 0 && q.Bit(0) == 1)
	default:
		throw(CodeInvalidRounding, "Unknown rounding mode: "+string(mode))
	}
	if roundUp {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q, true
}

// scaleUp multiplies v by 10^k — exact, no rounding.
func scaleUp(v *big.Int, k int) *big.Int {
	if k == 0 {
		return new(big.Int).Set(v)
	}
	return new(big.Int).Mul(v, pow10(k))
}

func mergePeriodic(a, b Decimal) bool { return a.periodic || b.periodic }

// ─── scale ops ───────────────────────────────────────────────────────────────

// Rescale re-expresses d at newScale. Growing is exact; shrinking applies
// mode (default ModeHalfUp, matching PostgreSQL round()).
func Rescale(d any, newScale int, mode ...RoundingMode) Decimal {
	x := Dec(d)
	if newScale < 0 {
		throw(CodeInvalidScale, "rescale target must be a non-negative integer")
	}
	m := ModeHalfUp
	if len(mode) > 0 {
		m = mode[0]
	}
	if newScale == x.scale {
		return x
	}
	if newScale > x.scale {
		return raw(scaleUp(x.v, newScale-x.scale), newScale, x.periodic)
	}
	v, _ := divRound(x.v, pow10(x.scale-newScale), m)
	return raw(v, newScale, x.periodic)
}

// Normalize strips trailing fractional zeros — 1.230 → 1.23, 12.000 → 12.
func Normalize(d any) Decimal {
	x := Dec(d)
	v := new(big.Int).Set(x.v)
	scale := x.scale
	ten := big.NewInt(10)
	zero := big.NewInt(0)
	for scale > 0 && new(big.Int).Rem(v, ten).Cmp(zero) == 0 {
		v.Quo(v, ten)
		scale--
	}
	if v.Cmp(x.v) == 0 && scale == x.scale {
		return x
	}
	return raw(v, scale, x.periodic)
}

// Round — d rounded to scale fractional digits (default ModeHalfUp).
func Round(d any, scale int, mode ...RoundingMode) Decimal { return Rescale(d, scale, mode...) }

// Trunc — integer part, toward zero.
func Trunc(d any) Decimal { return Rescale(d, 0, ModeDown) }

// Floor — largest integer <= d.
func Floor(d any) Decimal { return Rescale(d, 0, ModeFloor) }

// Ceil — smallest integer >= d.
func Ceil(d any) Decimal { return Rescale(d, 0, ModeCeiling) }

// ─── arithmetic ──────────────────────────────────────────────────────────────

func Add(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	s := max(x.scale, y.scale)
	return raw(
		new(big.Int).Add(scaleUp(x.v, s-x.scale), scaleUp(y.v, s-y.scale)),
		s,
		mergePeriodic(x, y),
	)
}

func Sub(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	s := max(x.scale, y.scale)
	return raw(
		new(big.Int).Sub(scaleUp(x.v, s-x.scale), scaleUp(y.v, s-y.scale)),
		s,
		mergePeriodic(x, y),
	)
}

func Mul(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	return raw(new(big.Int).Mul(x.v, y.v), x.scale+y.scale, mergePeriodic(x, y))
}

func Neg(d any) Decimal {
	x := Dec(d)
	return raw(new(big.Int).Neg(x.v), x.scale, x.periodic)
}

func Abs(d any) Decimal {
	x := Dec(d)
	if x.v.Sign() < 0 {
		return raw(new(big.Int).Neg(x.v), x.scale, x.periodic)
	}
	return x
}

// digitCount — number of base-10 digits of a bigint magnitude.
func digitCount(v *big.Int) int64 {
	return int64(len(new(big.Int).Abs(v).String()))
}

// quotientAtLeast — compare |a.v|/10^a.scale / (|b.v|/10^b.scale) >= 10^(4w)
// exactly, via bigint cross-multiplication — mirror of the reference:
// |a|/|b| >= 10^(4w)  ⟺  |a.v| * 10^(b.scale) >= |b.v| * 10^(a.scale + 4w)
func quotientAtLeast(ax *big.Int, ascale int, bx *big.Int, bscale int, w int64) bool {
	lhs := new(big.Int).Mul(new(big.Int).Abs(ax), pow10(bscale))
	k := int64(ascale) + 4*w
	rhs := new(big.Int).Abs(bx)
	if k >= 0 {
		rhs.Mul(rhs, pow10(int(k)))
		return lhs.Cmp(rhs) >= 0
	}
	return new(big.Int).Mul(lhs, pow10(int(-k))).Cmp(rhs) >= 0
}

// quotientWeight — exact base-10000 weight of |x / y|'s first significant
// digit group. Starts from a digit-count estimate then refines by exact
// bigint comparison — mirror of the reference quotientWeight.
func quotientWeight(x, y Decimal) int64 {
	xIntDigits := digitCount(x.v) - int64(x.scale)
	yIntDigits := digitCount(y.v) - int64(y.scale)
	w := (xIntDigits-yIntDigits-1)/4 - 1 // start low, climb
	for quotientAtLeast(x.v, x.scale, y.v, y.scale, w+1) {
		w++
	}
	return w
}

// floorDiv4 — true floor division by 4: Go integer division truncates toward
// zero, the weight computation needs mathematical floor for negative dividends.
func floorDiv4(n int64) int64 {
	q := n / 4
	if n%4 != 0 && n < 0 {
		return q - 1
	}
	return q
}

// base10000Head — weight and first digit of the first nonzero base-10000
// group of a value v × 10^-scale: the normalized-head extraction PostgreSQL
// performs in select_div_scale. Zero yields the PG zero-fallback (0, 0).
// weight = floor(msd_pos / 4) where msd_pos is the power of ten of the most
// significant decimal digit; firstdigit = the 4 decimal digits of the group
// [4w, 4w+3] as a number (leading zeros inside the group count).
func base10000Head(v *big.Int, scale int) (int64, int64) {
	if v.Sign() == 0 {
		return 0, 0
	}
	digits := new(big.Int).Abs(v).String()
	length := int64(len(digits))
	msdPos := length - int64(scale) - 1
	weight := floorDiv4(msdPos)
	var fd int64
	for p := 4*weight + 3; p >= 4*weight; p-- {
		idx := msdPos - p
		var digit int64
		if idx >= 0 && idx < length {
			digit = int64(digits[idx] - '0')
		}
		fd = fd*10 + digit
	}
	return weight, fd
}

// DivisionSemantics — automatic-scale selection semantics for division: the
// two-semantics world ratified 2026-12-16 after the live PG18 harness exposed
// the divergence (mirror of the decimal-rs/decimal-cs contract).
type DivisionSemantics int

const (
	// Exact — the library default, cross-language with the TypeScript
	// reference: the scale derives from the EXACT base-10000 weight of the
	// true quotient, computed by exact bigint comparisons. Numerically
	// identical results to PostgreSQL — the difference is trailing zeros only.
	Exact DivisionSemantics = iota
	// PostgreSql — the verbatim select_div_scale estimation of PostgreSQL:
	// weight/firstdigit of the first nonzero base-10000 group, decrement when
	// fd1 <= fd2, no exact climbing, no zero-dividend shortcut. Byte-exact
	// with what the database itself would produce; use it when app-side
	// computation must mirror DB-side arithmetic exactly.
	PostgreSql
)

// PGDivScale — the verbatim PostgreSQL 18 select_div_scale estimation — NOT
// the exact quotient weight. qweight = weight1 − weight2 over the first
// nonzero base-10000 group of each operand, decremented when firstdigit1 <=
// firstdigit2 (PG's own words: "we can't be sure, but assume that var1 is
// less than var2"); zero dividend needs no shortcut — the (0, 0) fallback
// covers it naturally. rscale = max(16 − 4·qweight, x.scale, y.scale).
// Verified live against PG 18.x by the parity harness.
func PGDivScale(a, b any) int {
	x, y := Dec(a), Dec(b)
	if y.v.Sign() == 0 {
		divisionByZero("division")
	}
	w1, fd1 := base10000Head(x.v, x.scale)
	w2, fd2 := base10000Head(y.v, y.scale)
	qweight := w1 - w2
	if fd1 <= fd2 {
		qweight--
	}
	rscale := int64(NumericMinSigDigits) - 4*qweight
	if int64(x.scale) > rscale {
		rscale = int64(x.scale)
	}
	if int64(y.scale) > rscale {
		rscale = int64(y.scale)
	}
	if rscale < 0 {
		rscale = 0
	}
	return int(rscale)
}

// exactDivScale — exact-mode automatic scale, identical to the TypeScript
// reference: exact quotient weight by bigint climbing comparison,
// zero-dividend shortcut to the operand scales.
func exactDivScale(x, y Decimal) int {
	if y.v.Sign() == 0 {
		divisionByZero("division")
	}
	if x.v.Sign() == 0 {
		return max(x.scale, y.scale)
	}
	rscale := int64(NumericMinSigDigits) - 4*quotientWeight(x, y)
	if int64(x.scale) > rscale {
		rscale = int64(x.scale)
	}
	if int64(y.scale) > rscale {
		rscale = int64(y.scale)
	}
	if rscale < 0 {
		rscale = 0
	}
	return int(rscale)
}

// divideImpl — result.v = round( x.v * 10^(y.scale + scale) / (y.v * 10^x.scale) )
func divideImpl(x, y Decimal, scale int, rounding RoundingMode) Decimal {
	k := y.scale + scale - x.scale
	var v *big.Int
	var remainder bool
	if k >= 0 {
		v, remainder = divRound(new(big.Int).Mul(x.v, pow10(k)), y.v, rounding)
	} else {
		v, remainder = divRound(x.v, new(big.Int).Mul(y.v, pow10(-k)), rounding)
	}
	return raw(v, scale, x.periodic || y.periodic || remainder)
}

// Div — a / b at the automatic scale of the [Exact] default: numerically
// identical to PostgreSQL, trailing zeros may differ. Rounded ModeHalfUp;
// non-terminating quotients are flagged periodic.
//
//	Div(1, 3)   // 0.33333333333333333333 — periodic
//	Div(10, 4)  // 2.5000000000000000
func Div(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	if y.v.Sign() == 0 {
		divisionByZero("division")
	}
	return divideImpl(x, y, exactDivScale(x, y), ModeHalfUp)
}

// DivSemantics — a / b with explicit automatic-scale semantics.
// [PostgreSql] applies the verbatim select_div_scale estimation — byte-exact
// with what PostgreSQL itself produces; [Exact] is the cross-language
// library default.
func DivSemantics(a, b any, semantics DivisionSemantics) Decimal {
	x, y := Dec(a), Dec(b)
	if y.v.Sign() == 0 {
		divisionByZero("division")
	}
	scale := exactDivScale(x, y)
	if semantics == PostgreSql {
		scale = PGDivScale(x, y)
	}
	return divideImpl(x, y, scale, ModeHalfUp)
}

// DivOption — one option of [DivOpts]. Construct via [Scale] (explicit result
// scale) or pass a [RoundingMode] directly (it is an option itself).
type DivOption interface{ applyDiv(*divConfig) }

type divConfig struct {
	scale    int
	hasScale bool
	rounding RoundingMode
}

type scaleOption int

func (s scaleOption) applyDiv(c *divConfig) { c.scale, c.hasScale = int(s), true }

func (r RoundingMode) applyDiv(c *divConfig) { c.rounding = r }

// Scale — explicit result scale for [DivOpts]. Without it the automatic
// exact-mode rule applies, exactly like [Div].
func Scale(n int) DivOption {
	if n < 0 {
		throw(CodeInvalidScale, "division scale must be a non-negative integer")
	}
	return scaleOption(n)
}

// DivOpts — a / b with explicit scale and/or rounding, the mirror of the
// reference div(a, b, scale | { scale, rounding }):
//
//	DivOpts(1, 3, Scale(2))                    // 0.33
//	DivOpts(5, 2, Scale(0), ModeHalfEven)          // 2 — banker's rounding
//	DivOpts(total, 8)                          // automatic exact scale, ModeHalfUp
func DivOpts(a, b any, opts ...DivOption) Decimal {
	x, y := Dec(a), Dec(b)
	if y.v.Sign() == 0 {
		divisionByZero("division")
	}
	cfg := divConfig{rounding: ModeHalfUp}
	for _, opt := range opts {
		opt.applyDiv(&cfg)
	}
	scale := cfg.scale
	if !cfg.hasScale {
		scale = exactDivScale(x, y)
	}
	return divideImpl(x, y, scale, cfg.rounding)
}

// Mod — a mod b: remainder of truncated division at the common scale.
// Truncated semantics mirror the reference (and SQL): -10 mod 3 = -1.
// big.Int.Rem is truncated — big.Int.Mod would be Euclidean, never use it here.
func Mod(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	if y.v.Sign() == 0 {
		divisionByZero("mod")
	}
	s := max(x.scale, y.scale)
	return raw(
		new(big.Int).Rem(scaleUp(x.v, s-x.scale), scaleUp(y.v, s-y.scale)),
		s,
		mergePeriodic(x, y),
	)
}

// ─── comparison ──────────────────────────────────────────────────────────────

// Cmp — numeric comparison ignoring scale: Cmp("1.0", "1.00") == 0.
// Returns -1 | 0 | 1.
func Cmp(a, b any) int {
	x, y := Dec(a), Dec(b)
	s := max(x.scale, y.scale)
	return scaleUp(x.v, s-x.scale).Cmp(scaleUp(y.v, s-y.scale))
}

// Eq — numeric equality ignoring scale: Eq("1.0", "1.00") is true.
func Eq(a, b any) bool { return Cmp(a, b) == 0 }

// StrictEq — exact structural equality: value AND scale must match
// (StrictEq("1.0", "1.00") is false).
func StrictEq(a, b any) bool {
	x, y := Dec(a), Dec(b)
	return x.v.Cmp(y.v) == 0 && x.scale == y.scale
}

func Signum(d any) int { return Dec(d).v.Sign() }

func Min(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	if Cmp(x, y) <= 0 {
		return x
	}
	return y
}

func Max(a, b any) Decimal {
	x, y := Dec(a), Dec(b)
	if Cmp(x, y) >= 0 {
		return x
	}
	return y
}
