# GoSym

**The ambition: become for Go what SymPy is for Python.**

GoSym is an independently implemented computer algebra system (CAS) written entirely in Go. Version **0.0.1** establishes the symbolic kernel and the engineering process, not general-purpose SymPy parity.

- Pure Go, Go 1.23+, standard library only, `CGO_ENABLED=0`.
- No Python, C/C++, Lean, remote API, or external CAS needed at build, test, or runtime.
- Exact rational arithmetic, immutable interned expression DAG, deterministic canonical construction.
- Basic symbolic differentiation, simultaneous substitutions, expansion with a work budget, real float64 evaluation.
- Univariate polynomials over Q, exact division, monic GCD, rational roots of degree <= 2.

## Quick start

```sh
./run.sh all
./bin/gosym diff 'sin(x^2)+x^3' x
./bin/gosym expand '(x+1)^5'
./bin/gosym gcd 'x^4-1' 'x^2-1' x
./bin/gosym roots-q 'x^2-4' x
./bin/gosym substitute 'x^2+y' x '1/2'
./bin/gosym eval 'sin(x)^2+cos(x)^2' x=1.2
```

Or use Go directly: `go test ./...`, `go run ./cmd/gosym help`, `go run ./examples/basic`.
The POSIX shell script is optional (Windows users can use Go commands directly). No downloads are made by the script. `go.mod` uses the provisional module path `gosym.dev/gosym`; no domain ownership or published Go module is claimed. Use a local module replacement until a repository and module path are chosen.

## Go API

```go
package main

import (
    "fmt"
    "gosym.dev/gosym"
)

func main() {
    c := gosym.New()
    x := c.Symbol("x")
    e, err := c.Parse("sin(x^2) + x^3")
    if err != nil { panic(err) }
    d, err := c.Diff(e, x)
    if err != nil { panic(err) }
    fmt.Println(d)
}
```

Expressions belong to one context. Structural equality is `a.Equal(b)` within that context; this is **not** a general mathematical equivalence test. Repeated structurally identical expressions share storage. `Rational` and `Args` return defensive copies. Contexts are safe for concurrent calls but retain interned nodes until the context is collected. Do not copy a Context by value. Passing invalid or foreign expressions to constructors is a programmer error (typed panic); parser and mathematical operations return classified errors. `MustParse` is for trusted expressions.

Errors can be classified with standard `errors.Is` against `ErrUnsupported`, `ErrUndefined`, `ErrBudgetExceeded`, `ErrMalformed` and `ErrContextMismatch`. Use `errors.As` with `*gosym.Error` for the operation, diagnostic message and parser byte offset. Unsupported means GoSym has no result algorithm for the requested case; undefined means the operation has no valid value in its documented domain. Neither category should be treated as an empty solution set or a valid numeric result.

## Scope and semantics

See [architecture](docs/ARCHITECTURE.md) and [compatibility matrix](docs/COMPATIBILITY.md). Symbols are formal commuting scalars; no global real/complex assumption engine yet. Algebraic simplifications preserve identities on the common domain of definition, not the domain itself: e.g. cancellation of identical terms can remove a singularity. `x/x` is deliberately not rewritten to 1, but `0*(1/x)` becomes 0. `0^0 = 1` is the chosen formal polynomial convention. Explicit division by zero propagates `undefined`. No guarantees on branch cuts or piecewise expressions. Float evaluation is real only; exact evaluation returns an error unless substitution produces a rational. Polynomial roots are **rational roots only**, not the complete real or complex solution set. Unknown functions can be represented but are not necessarily executable or differentiable.

The parser accepts ASCII identifiers, integers, exact finite decimals, explicit operators `+ - * / ^ **`, parentheses and named calls. No implicit multiplication, scientific notation, equations, or arbitrary code execution. `String` is intended as a parseable canonical representation within parser limits, not LaTeX or a polished human printer.

This early release is designed for trusted local workloads, not a public untrusted service. Input length/depth, exact power, polynomial degree, and expansion work have partial limits; global memory/time/cancellation budgets and lazy printing are pending. It is not safe to assume arbitrary computations are bounded or mathematically complete.

## Engineering commands

| Command | Purpose |
|---|---|
| `./run.sh all` | formatting check, tests, vet, CLI build and smoke checks |
| `./run.sh test` | Go test suite |
| `./run.sh race` | race detector (requires supported host Go toolchain; this diagnostic may need CGO) |
| `./run.sh fuzz` | parser round-trip fuzzing (set `FUZZTIME`, default 10s) |
| `./run.sh bench` | Go benchmarks with allocation statistics |
| `./run.sh build` | native CLI, CGO disabled |
| `./run.sh demo` | CLI example run |
| `./run.sh cross` | cross-compile CLI for macOS, Linux, Windows, WASM |

## Where we're going

- [Master roadmap](docs/ROADMAP.md): staged path to broad CAS coverage.
- [Compatibility matrix](docs/COMPATIBILITY.md): explicit coverage and missing capabilities.
- [Architecture and decisions](docs/ARCHITECTURE.md).
- [Quality and upstream research policy](docs/QUALITY.md).
- [Release notes](CHANGELOG.md).

BSD-3-Clause; see LICENSE. Independent project, not affiliated with SymPy. No copied upstream source in v0.0.1. Any future adapted source or test must retain applicable attribution and license notices.
