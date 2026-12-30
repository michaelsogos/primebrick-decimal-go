// Battle-test matrix for the Go port — mirror of the TypeScript reference
// matrix (primebrick-decimal/test/decimal.test.ts). Adding coverage for a
// new behaviour = append rows to the tables below.
package decimal

import (
	"math/big"
	"testing"
)

// ─── parse / serialize matrix ────────────────────────────────────────────────

var parseCases = []struct {
	input string
	v     string // bigint magnitude as string (arbitrary precision safe)
	scale int
	str   string
}{
	{"0", "0", 0, "0"},
	{"42", "42", 0, "42"},
	{"-42", "-42", 0, "-42"},
	{"+42", "42", 0, "42"},
	{"0.5", "5", 1, "0.5"},
	{".5", "5", 1, "0.5"},
	{"5.", "5", 0, "5"},
	{"-0.5", "-5", 1, "-0.5"},
	{"-.5", "-5", 1, "-0.5"},
	{"12.3400", "123400", 4, "12.3400"},
	{"0.10", "10", 2, "0.10"},
	{"9007199254740993", "9007199254740993", 0, "9007199254740993"},
	{"1234567890.123456789", "1234567890123456789", 9, "1234567890.123456789"},
	{"1.5e3", "1500", 0, "1500"},
	{"1.5E+3", "1500", 0, "1500"},
	{"1e-3", "1", 3, "0.001"},
	{"-2.5e-2", "-25", 3, "-0.025"},
	{"000123.4500", "1234500", 4, "123.4500"},
}

func TestParseMatrix(t *testing.T) {
	for _, c := range parseCases {
		d := FromPG(c.input)
		wantV, _ := new(big.Int).SetString(c.v, 10)
		if d.V().Cmp(wantV) != 0 {
			t.Errorf("parse %q: v = %s, want %s", c.input, d.V(), c.v)
		}
		if d.Scale() != c.scale {
			t.Errorf("parse %q: scale = %d, want %d", c.input, d.Scale(), c.scale)
		}
		if d.String() != c.str {
			t.Errorf("parse %q: string = %q, want %q", c.input, d.String(), c.str)
		}
		if ToPG(d) != c.str {
			t.Errorf("parse %q: ToPG = %q, want %q", c.input, ToPG(d), c.str)
		}
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"NaN": CodeNonFinite, "Infinity": CodeNonFinite, "-Infinity": CodeNonFinite,
		"abc": CodeInvalidInput, "": CodeInvalidInput, "  ": CodeInvalidInput,
		"0x10": CodeInvalidInput, "1.2.3": CodeInvalidInput, "--5": CodeInvalidInput,
		"e5": CodeInvalidInput, "1e": CodeInvalidInput, ".": CodeInvalidInput, "-": CodeInvalidInput,
	}
	for input, code := range cases {
		input, code := input, code
		func() {
			defer func() {
				r := recover()
				if r == nil {
					t.Errorf("parse %q: expected panic %s, got none", input, code)
					return
				}
				e, ok := r.(*DecimalError)
				if !ok || e.Code != code {
					t.Errorf("parse %q: panic = %v, want code %s", input, r, code)
				}
			}()
			FromPG(input)
		}()
	}
}

// ─── coercion matrix ─────────────────────────────────────────────────────────

func TestDecCoercion(t *testing.T) {
	d := Dec("1.23")
	if Dec(d) != d {
		t.Error("Decimal pass-through must be the same value")
	}
	numberCases := []struct {
		n   float64
		str string
	}{
		{0.1, "0.1"},
		{0.3, "0.3"},
		{1.5, "1.5"},
		{-12.25, "-12.25"},
		{42, "42"},
		{1e21, "1000000000000000000000"},
	}
	for _, c := range numberCases {
		if got := Dec(c.n).String(); got != c.str {
			t.Errorf("Dec(%v) = %q, want %q", c.n, got, c.str)
		}
	}
	if got := Dec(42).String(); got != "42" {
		t.Errorf("Dec(int 42) = %q", got)
	}
	if got := FromBigInt(big.NewInt(12345), 3).String(); got != "12.345" {
		t.Errorf("FromBigInt(12345, 3) = %q, want 12.345", got)
	}
	if got := FromNumber(0.1).String(); got != "0.1" {
		t.Errorf("FromNumber(0.1) = %q — shortest round-trip broken", got)
	}
	// variables force RUNTIME float64 evaluation: in Go 0.1+0.2 as a constant
	// expression is exact at compile time, unlike a JavaScript runtime double
	a, b := 0.1, 0.2
	if got := FromNumber(a + b).String(); got != "0.30000000000000004" {
		t.Errorf("FromNumber(0.1+0.2) = %q — the float is imprecise and the string must be honest", got)
	}
}

// ─── wire format ─────────────────────────────────────────────────────────────

func TestWireFormat(t *testing.T) {
	if got := Dec("2.2").ToWireString(); got != "2.2d" {
		t.Errorf("ToWireString = %q, want 2.2d", got)
	}
	if got := ToWire("0.5"); got != "0.5d" {
		t.Errorf("ToWire = %q, want 0.5d", got)
	}
	if got := FromWire("2.2d").String(); got != "2.2" {
		t.Errorf("FromWire(2.2d) = %q", got)
	}
	if got := FromWire("2.2").String(); got != "2.2" {
		t.Errorf("FromWire(2.2) = %q", got)
	}
}

// ─── arithmetic matrix ───────────────────────────────────────────────────────

func TestArithmeticMatrix(t *testing.T) {
	addCases := [][3]string{
		{"0.3", "0.6", "0.9"},
		{"1", "2.05", "3.05"},
		{"-1.5", "1.5", "0.0"},
		{"99999999999999999999", "1", "100000000000000000000"},
		{"0.001", "0.0001", "0.0011"},
	}
	for _, c := range addCases {
		if got := Add(c[0], c[1]).String(); got != c[2] {
			t.Errorf("%s + %s = %q, want %s", c[0], c[1], got, c[2])
		}
	}
	subCases := [][3]string{
		{"1", "0.9", "0.1"},
		{"0", "0.001", "-0.001"},
		{"2.50", "0.5", "2.00"},
		{"-5", "-5", "0"},
	}
	for _, c := range subCases {
		if got := Sub(c[0], c[1]).String(); got != c[2] {
			t.Errorf("%s - %s = %q, want %s", c[0], c[1], got, c[2])
		}
	}
	mulCases := [][3]string{
		{"0.1", "0.1", "0.01"},
		{"1.5", "4", "6.0"},
		{"-2", "3.5", "-7.0"},
		{"99999999999999999999", "99999999999999999999", "9999999999999999999800000000000000000001"},
		{"2.5", "0.4", "1.00"},
	}
	for _, c := range mulCases {
		if got := Mul(c[0], c[1]).String(); got != c[2] {
			t.Errorf("%s * %s = %q, want %s", c[0], c[1], got, c[2])
		}
	}
}

// ─── division ────────────────────────────────────────────────────────────────

func TestDivisionContract(t *testing.T) {
	if got := Div(1, 3).String(); got != "0.33333333333333333333" {
		t.Errorf("Div(1,3) = %q", got)
	}
	if !IsPeriodic(Div(1, 3)) {
		t.Error("Div(1,3) must be flagged periodic")
	}
	if got := Div(10, 4).String(); got != "2.5000000000000000" {
		t.Errorf("Div(10,4) = %q", got)
	}
	if IsPeriodic(Div(10, 4)) {
		t.Error("Div(10,4) must not be periodic — the quotient terminates")
	}
	if got := Div("1.00", 8).String(); got != "0.12500000000000000000" {
		t.Errorf("Div(1.00,8) = %q", got)
	}
	// explicit scale
	if got := DivOpts(1, 3, Scale(2)).String(); got != "0.33" {
		t.Errorf("DivOpts(1,3,scale 2) = %q", got)
	}
	if got := DivOpts(1, 3, Scale(6)).String(); got != "0.333333" {
		t.Errorf("DivOpts(1,3,scale 6) = %q", got)
	}
	if got := DivOpts(7, 2, Scale(0)).String(); got != "4" {
		t.Errorf("DivOpts(7,2,scale 0) = %q — 3.5 HALF_UP → 4", got)
	}
	if got := DivOpts(-7, 2, Scale(0)).String(); got != "-4" {
		t.Errorf("DivOpts(-7,2,scale 0) = %q", got)
	}
	// rounding modes
	rounding := []struct {
		a, b     any
		mode     RoundingMode
		expected string
	}{
		{5, 2, ModeHalfEven, "2"},
		{3, 2, ModeHalfEven, "2"},
		{5, 2, ModeHalfDown, "2"},
		{7, 2, ModeDown, "3"},
		{-7, 2, ModeDown, "-3"},
		{-7, 2, ModeUp, "-4"},
		{-7, 2, ModeFloor, "-4"},
		{-7, 2, ModeCeiling, "-3"},
	}
	for _, c := range rounding {
		if got := DivOpts(c.a, c.b, Scale(0), c.mode).String(); got != c.expected {
			t.Errorf("DivOpts(%v,%v,scale 0,%s) = %q, want %s", c.a, c.b, c.mode, got, c.expected)
		}
	}
	// division by zero
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("Div(1,0) must panic")
			}
		}()
		Div(1, 0)
	}()
	// periodic propagation
	third := Div(1, 3)
	if !IsPeriodic(Add(third, ONE())) {
		t.Error("periodic must propagate through add")
	}
	if !IsPeriodic(Mul(third, ZERO())) {
		t.Error("periodic must propagate through mul")
	}
	if IsPeriodic(Add(ONE(), ONE())) {
		t.Error("1+1 must not be periodic")
	}
}

func TestModMatrix(t *testing.T) {
	cases := [][3]string{
		{"10", "3", "1"},
		{"10.5", "3", "1.5"},
		{"-10", "3", "-1"},
		{"7.5", "2.5", "0.0"},
	}
	for _, c := range cases {
		if got := Mod(c[0], c[1]).String(); got != c[2] {
			t.Errorf("%s mod %s = %q, want %s — truncated semantics", c[0], c[1], got, c[2])
		}
	}
}

// ─── comparison / equality ───────────────────────────────────────────────────

func TestComparisonMatrix(t *testing.T) {
	if !Eq("1.0", "1.00") {
		t.Error("Eq(1.0, 1.00) must be true — scale-blind")
	}
	if Cmp("1.0", "1.00") != 0 {
		t.Error("Cmp(1.0, 1.00) must be 0")
	}
	if StrictEq("1.0", "1.00") {
		t.Error("StrictEq(1.0, 1.00) must be false — structural")
	}
	if Cmp("-1", "0") != -1 {
		t.Error("Cmp(-1, 0) must be -1")
	}
	if Cmp("0.1", "0.09") != 1 {
		t.Error("Cmp(0.1, 0.09) must be 1")
	}
	if Signum("-0.5") != -1 || Signum("0") != 0 || Signum("42") != 1 {
		t.Error("Signum broken")
	}
	if got := Min("1.5", 2).String(); got != "1.5" {
		t.Errorf("Min = %q", got)
	}
	if got := Max("1.5", 2).String(); got != "2" {
		t.Errorf("Max = %q", got)
	}
}

// ─── scale ops ───────────────────────────────────────────────────────────────

func TestScaleOpsMatrix(t *testing.T) {
	if got := Rescale("1.5", 4).String(); got != "1.5000" {
		t.Errorf("Rescale up = %q", got)
	}
	cases := []struct {
		d     any
		scale int
		mode  RoundingMode
		want  string
	}{
		{"2.5", 0, ModeHalfUp, "3"},
		{"2.5", 0, ModeHalfEven, "2"},
		{"2.5", 0, ModeDown, "2"},
		{"-2.5", 0, ModeFloor, "-3"},
		{"-2.5", 0, ModeCeiling, "-2"},
	}
	for _, c := range cases {
		if got := Rescale(c.d, c.scale, c.mode).String(); got != c.want {
			t.Errorf("Rescale(%v,%d,%s) = %q, want %s", c.d, c.scale, c.mode, got, c.want)
		}
	}
	if got := Normalize("1.230").String(); got != "1.23" {
		t.Errorf("Normalize(1.230) = %q", got)
	}
	if got := Normalize("12.000").String(); got != "12" {
		t.Errorf("Normalize(12.000) = %q", got)
	}
	if got := Normalize("0.00").String(); got != "0" {
		t.Errorf("Normalize(0.00) = %q", got)
	}
	if got := Round("2.567", 2).String(); got != "2.57" {
		t.Errorf("Round(2.567,2) = %q", got)
	}
	if got := Round("2.564", 2).String(); got != "2.56" {
		t.Errorf("Round(2.564,2) = %q", got)
	}
	if got := Trunc("2.9").String(); got != "2" {
		t.Errorf("Trunc(2.9) = %q", got)
	}
	if got := Trunc("-2.9").String(); got != "-2" {
		t.Errorf("Trunc(-2.9) = %q", got)
	}
	if got := Floor("-2.1").String(); got != "-3" {
		t.Errorf("Floor(-2.1) = %q", got)
	}
	if got := Ceil("-2.1").String(); got != "-2" {
		t.Errorf("Ceil(-2.1) = %q", got)
	}
	if got := Neg("1.5").String(); got != "-1.5" {
		t.Errorf("Neg = %q", got)
	}
	if got := Abs("-1.5").String(); got != "1.5" {
		t.Errorf("Abs = %q", got)
	}
}

// ─── PG numeric parity golden values (verified live — the oracle harness in
// parity_test.rs re-derives them from the database; these are the reference
// matrix values, exact-mode semantics) ────────────────────────────────────────

func TestPGParityGoldenExactMode(t *testing.T) {
	cases := [][3]string{
		{"1", "3", "0.33333333333333333333"},
		{"10", "4", "2.5000000000000000"},
		{"1.00", "8", "0.12500000000000000000"},
		{"2", "1", "2.0000000000000000"},
		{"1", "7", "0.14285714285714285714"},
		{"100", "3", "33.3333333333333333"},
	}
	for _, c := range cases {
		if got := Div(c[0], c[1]).String(); got != c[2] {
			t.Errorf("Div(%s,%s) = %q, want %s (reference golden)", c[0], c[1], got, c[2])
		}
	}
	// round-trip: toPG output re-parses identically
	for _, s := range []string{"1234567890.123456789", "-0.00000000000000001", "9007199254740993"} {
		d := FromPG(s)
		if got := FromPG(ToPG(d)).String(); got != d.String() {
			t.Errorf("round-trip of %s = %q", s, got)
		}
	}
}
