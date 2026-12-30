# primebrick-decimal-go

Exact base-10 decimal arithmetic for Go — `v × 10^-scale` on `math/big`,
PostgreSQL `numeric` parity, **zero runtime dependencies**.

The Go port of the Primebrick decimal contract (TypeScript reference:
`@primebrick/decimal`): functional API, PG-faithful division scale,
self-describing wire format. Go is the one language of the constellation
whose standard library already carries arbitrary-precision integers —
nothing external is needed, so nothing external is admitted.

```go
import decimal "github.com/michaelsogos/primebrick-decimal-go/v3"
```

## Status

Baseline scaffold — the implementation lands with the conformance-measured
waves, battle-tested against the TypeScript reference matrix and a live
PostgreSQL oracle. The authoring machinery (pinned toolchain, enforcement
chain, gitflow) is documented in `AGENTS.md`.

## License

MIT — see [LICENSE](LICENSE).
