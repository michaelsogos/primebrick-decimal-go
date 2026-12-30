// Live PostgreSQL parity harness — mirror of the decimal-rs pg_parity.rs
// oracle (itself a mirror of the decimal-cs D-W05 oracle). Every case asks
// PostgreSQL 18 itself to compute the operation and casts the result to text
// in SQL (`SELECT (a::numeric OP b::numeric)::text`), then compares
// byte-for-byte with the library's canonical output. No frozen goldens, no
// derived assumptions: the database is the oracle directly.
//
// Oracle access design (lane plan GO-W01b receipts): the harness drives
// `psql` in ONE batch session per test — the server produces the text bytes,
// the client is a dumb pipe. A driver would decode numeric itself: a layer
// that can lie inside the measurement chain. Zero Go module dependencies.
//
// Division is the two-semantics world (user-ratified 2026-12-16): PG-mode
// must match the oracle BYTE-EXACT — that is its contract; the exact default
// must be the same NUMBER (scale-blind) and never carry more scale than PG —
// the divergence is trailing zeros only.
//
// Connection: env var PBDG_PG_DSN (fail-closed — missing means FAIL with
// instructions, never a silent skip). Any PostgreSQL 18 instance is a valid
// oracle; the canonical shape is the ephemeral container auto-provisioned by
// scripts/chain-container.sh — see AGENTS.md.
package decimal

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const dsnEnvVar = "PBDG_PG_DSN"

// oracle runs one batch psql session: every query produces exactly one row,
// output lines map to queries in order. psql -At: unaligned, tuples-only —
// the bytes are the server's own text output, untouched.
type oracle struct {
	dsn string
}

func connectOracle(t *testing.T) *oracle {
	t.Helper()
	dsn := os.Getenv(dsnEnvVar)
	if dsn == "" {
		t.Fatalf("%s is not set — the live PG parity harness requires a PostgreSQL 18 oracle. "+
			"The canonical shape is auto-provisioned by scripts/chain-container.sh; manual shape: "+
			"docker network create primebrick-decimal-test && docker run -d --name pbdg-oracle-manual --network primebrick-decimal-test "+
			"-e POSTGRES_PASSWORD=postgres postgres:18.4, then run the chain wired to the same network with "+
			"%s=\"host=pbdg-oracle-manual user=postgres password=postgres dbname=postgres\". See AGENTS.md.",
			dsnEnvVar, dsnEnvVar)
	}
	o := &oracle{dsn: dsn}
	// oracle version proof — the contract is PostgreSQL 18.x
	rows := o.computeBatch(t, []string{"SHOW server_version"})
	if !strings.HasPrefix(rows[0], "18") {
		t.Fatalf("the oracle must be PostgreSQL 18.x, got %s", rows[0])
	}
	return o
}

func (o *oracle) computeBatch(t *testing.T, queries []string) []string {
	t.Helper()
	var script strings.Builder
	for _, q := range queries {
		script.WriteString(q)
		script.WriteString(";\n")
	}
	cmd := exec.Command("psql", o.dsn, "-At", "-q", "-v", "ON_ERROR_STOP=1")
	cmd.Stdin = strings.NewReader(script.String())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle psql batch failed — is the oracle reachable at the DSN? err=%v out=%s", err, string(out))
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(queries) {
		t.Fatalf("oracle returned %d rows for %d queries — batch misalignment", len(lines), len(queries))
	}
	return lines
}

// operand matrix — scales 0-23, magnitudes across base-10000 group
// boundaries, mixed signs, zero dividend/divisor-adjacent shapes, the huge
// 24-digit integer that exercises arbitrary precision beyond int64.
// Mirrors the decimal-rs oracle matrix exactly.
var operandsA = []string{
	"0.1", "3", "123.456", "0.001", "999999999999999999999999.5", "-7.25",
	"1000000", "0.000001", "0", "0.00", "2", "10", "1.00",
}

var operandsB = []string{
	"3", "0.7", "11.11", "-2", "0.001", "12345678901234567890123", "8",
	"0.25", "1", "0.0001",
}

// 650-case cross-product: 13 × 10 operands × 5 operators, byte-exact against
// the live oracle (division: both semantics per the ratified contract).
func TestPgParityArithmetic(t *testing.T) {
	o := connectOracle(t)
	type testCase struct {
		a, b, op string
	}
	var cases []testCase
	var queries []string
	for _, a := range operandsA {
		for _, b := range operandsB {
			for _, op := range []string{"+", "-", "*", "/", "%"} {
				cases = append(cases, testCase{a, b, op})
				queries = append(queries, fmt.Sprintf("SELECT ('%s'::numeric %s '%s'::numeric)::text", a, op, b))
			}
		}
	}
	if len(cases) != 650 {
		t.Fatalf("the cross-product matrix is 13×10×5 by construction, got %d", len(cases))
	}
	rows := o.computeBatch(t, queries)

	var failures []string
	for i, c := range cases {
		pg := rows[i]
		if c.op == "/" {
			// PG-mode: byte-exact — that is its contract.
			pgMode := DivSemantics(c.a, c.b, PostgreSql).String()
			if pgMode != pg {
				failures = append(failures, fmt.Sprintf("PG-mode %s / %s: go=%s pg=%s", c.a, c.b, pgMode, pg))
			}
			// Exact default: same NUMBER scale-blind, never more scale than PG.
			exact := Div(c.a, c.b)
			pgValue := Dec(pg)
			if Cmp(exact, pgValue) != 0 {
				failures = append(failures, fmt.Sprintf("exact %s / %s: numeric value differs — go=%s pg=%s", c.a, c.b, exact, pg))
			} else if exact.Scale() > pgValue.Scale() {
				failures = append(failures, fmt.Sprintf(
					"exact %s / %s: scale %d exceeds PG scale %d — exact mode must never invent precision beyond the oracle",
					c.a, c.b, exact.Scale(), pgValue.Scale()))
			}
			continue
		}
		var ours string
		switch c.op {
		case "+":
			ours = Add(c.a, c.b).String()
		case "-":
			ours = Sub(c.a, c.b).String()
		case "*":
			ours = Mul(c.a, c.b).String()
		case "%":
			ours = Mod(c.a, c.b).String()
		}
		if ours != pg {
			failures = append(failures, fmt.Sprintf("%s %s %s: go=%s pg=%s", c.a, c.op, c.b, ours, pg))
		}
	}
	if len(failures) > 0 {
		t.Fatalf("%d parity failure(s) of %d:\n%s", len(failures), len(cases), strings.Join(failures, "\n"))
	}
}

// round(x, s) parity — PG round() is HALF_UP by definition; 40 cases.
func TestPgParityRound(t *testing.T) {
	o := connectOracle(t)
	values := []string{"2.5", "3.5", "-2.5", "-3.5", "2.45", "2.44", "-2.445", "0.125", "123.456789", "9999999.995"}
	scales := []int{0, 1, 2, 3}
	var queries []string
	type rc struct {
		v string
		s int
	}
	var cases []rc
	for _, v := range values {
		for _, s := range scales {
			cases = append(cases, rc{v, s})
			queries = append(queries, fmt.Sprintf("SELECT round('%s'::numeric, %d)::text", v, s))
		}
	}
	rows := o.computeBatch(t, queries)
	var failures []string
	for i, c := range cases {
		ours := Round(c.v, c.s, ModeHalfUp).String()
		if ours != rows[i] {
			failures = append(failures, fmt.Sprintf("round(%s, %d): go=%s pg=%s", c.v, c.s, ours, rows[i]))
		}
	}
	if len(failures) > 0 {
		t.Fatalf("%d round parity failure(s):\n%s", len(failures), strings.Join(failures, "\n"))
	}
}

// The TIC golden cases verbatim — the original golden set, against the live
// oracle instead of frozen memory, in PG-mode (byte-exact contract).
func TestPgParityTicGolden(t *testing.T) {
	o := connectOracle(t)
	cases := [][3]string{
		{"1", "/", "3"},
		{"10", "/", "4"},
		{"1.00", "/", "8"},
		{"2", "/", "1"},
		{"1", "/", "7"},
		{"100", "/", "3"},
		{"10.5", "%", "3"},
		{"-10", "%", "3"},
		{"7.5", "%", "2.5"},
	}
	var queries []string
	for _, c := range cases {
		queries = append(queries, fmt.Sprintf("SELECT ('%s'::numeric %s '%s'::numeric)::text", c[0], c[1], c[2]))
	}
	rows := o.computeBatch(t, queries)
	var failures []string
	for i, c := range cases {
		var ours string
		if c[1] == "/" {
			ours = DivSemantics(c[0], c[2], PostgreSql).String()
		} else {
			ours = Mod(c[0], c[2]).String()
		}
		if ours != rows[i] {
			failures = append(failures, fmt.Sprintf("%s %s %s: go=%s pg=%s", c[0], c[1], c[2], ours, rows[i]))
		}
	}
	if len(failures) > 0 {
		t.Fatalf("%d TIC parity failure(s):\n%s", len(failures), strings.Join(failures, "\n"))
	}
}
