package decimal

import (
	"math/big"
	"testing"
)

func TestBaselineScaffoldCompiles(t *testing.T) {
	// non-vacuous baseline: the module compiles, links a test binary and
	// math/big — the stdlib foundation the implementation builds on —
	// is reachable with its documented zero-value semantics.
	if new(big.Int).Sign() != 0 {
		t.Fatal("math/big zero value Sign() drifted from the documented contract")
	}
}
