# Architecture and decisions

## Current kernel

`Context` owns immutable nodes. `Expr` is a comparable pointer handle; private node fields keep rational values and edges immutable. Each node has a deterministic 64-bit structural hash over its kind, payload and child hashes. Interning uses hash buckets and verifies the complete context-local structure, so collisions cannot equate distinct expressions. Canonical commutative operations flatten and structurally sort operands, combine rational coefficients and repeated positive powers, and intern results. Text is formatted and cached only on the first `String` call. The mutex serializes insertion; traversal and lazy formatting are safe for concurrent use. Context retention is deliberate but needs bounded contexts or eviction/lifetime redesign for long-running workloads.

`parse.go` tokenizes ASCII input into tokens with half-open byte spans and parses via precedence climbing, with right-associative powers, unary signs binding below powers, exact scientific decimals, explicit multiplication by default, and optional implicit multiplication via `ParseOptions`. `budget.go` provides `context.Context` cancellation and unified per-operation `Budget` limits (nodes, depth, bits, work, deadline/timeout) wired into `*Context` operation variants. `interchange.go` implements versioned deterministic DAG JSON serialization (`gosym-dag` v1) with strict validation and cycle detection, cross-context `Import`, and stable SHA-256 fingerprints (`gosym-dag-v1:...`). `calculus.go` implements per-operation DAG memoization, formal differentiation, simultaneous substitution, real evaluation and budgeted expansion. `polynomial.go` uses dense rational coefficients in ascending order, exact Euclidean division and monic GCD. Zero polynomial degree is -1. Root solving only covers rational roots for degree at most two.

```
CLI / native Go API
   -> parsing, expression constructors
   -> context-local immutable DAG
   -> calculus / expansion / substitution / evaluation
   -> polynomial conversion and exact algorithms
   -> canonical expression output
```

## Decisions and debt

- Use standard library `math/big`; never expose mutable internal values. No runtime bridge to another CAS.
- Canonical structural equality is not symbolic equivalence. No implicit assumptions about sign, domain or branch cuts. Formal simplifications may remove singularities; strict-domain mode is deferred.
- Structural hashes are deterministic implementation details, not cryptographic hashes or a public interchange fingerprint. Public fingerprints (`Context.Fingerprint`) hash the canonical versioned DAG JSON (`gosym-dag` v1) with SHA-256 and are independent of context-local node IDs and construction order.
- Interning profiling found zero allocations on hits and a 112-byte node layout. `ID` accounts for 8 bytes and remains as a useful context-local diagnostic identity; interchange must not depend on it. A 16-shard prototype improved parallel distinct-key hits but regressed fresh-context parsing and new-node insertion, while `RWMutex` regressed the hot parallel-hit case. Both were rejected in favor of the measured single-mutex baseline. A node arena was not adopted: stable pointer handles and whole-context lifetime already give simple ownership, and the measured allocation profile does not justify the added allocator and concurrency complexity yet. See `VALIDATION.md` for data.
- Exact power folding capped at 1024 exponent magnitude and estimated 65536 bits; larger powers remain symbolic. Other operations do not yet have comprehensive bit/node/time ceilings.
- Numbers specialize exact integers (`*big.Int`) separately from reduced non-integer rationals (`*big.Rat`), while preserving canonical equality (`Int(6) == Rat(12/2)`). Exact algebraic numbers (minimal polynomial + isolating intervals) remain staged for 0.3.0.
- Symbolic constants `pi`, `E`, `I` and extended values `oo`, `-oo`, `zoo`, `undefined`/`nan` follow strict indeterminate semantics (`0*oo`, `oo-oo`, `oo^0`, `1^oo` yield `Undefined`).
- `assumptions.go` implements Kleene tri-state logic (`True`/`False`/`Unknown`), deductive implication closure with contradiction rejection, and context-local/scoped assumptions (`Scope`) that never leak across contexts. By convention `PropPositive`/`PropNegative`/`PropReal`/`PropComplex` denote finite values, so `Positive => Real => Complex => Finite` holds universally.
- `domain.go` defines principal branch conventions (`log` with $\arg(z) \in (-\pi, \pi]$, `z^a = exp(a*log(z))`) and `Simplify(e, mode)` returning `ConditionalResult`. In `ModeStrict`, pole-removing cancellations (such as `x/x -> 1` or `exp(log(x)) -> x`) never drop domain restrictions silently: they require proven assumptions or emit explicit `Condition`s. `ModeFormal` omits cancellation side conditions for unknown symbols while still preserving `Undefined` for known singularities and branch cuts for complex radicals/logs.
- Input is capped at 16 KiB, parser recursion at 128; expansion uses a term-pair budget, polynomial degrees capped at 256. These are not a complete resource sandbox.
- Future packages should separate expression IR, domain system, algebra, calculus, matrices and optimization as their APIs mature. Do not introduce empty placeholder packages.
- Error-returning methods classify unsupported mathematics, undefined results, exhausted budgets, malformed inputs and canceled operations with `*gosym.Error`; callers can use `errors.Is` with the stable category values (and `context.Canceled` / `context.DeadlineExceeded` via `Unwrap`) and `errors.As` to inspect operation details and parser byte spans. Invalid or foreign expression handles remain API contract violations and panic with a typed context-mismatch error; cross-context copying is explicit via `Context.Import` or DAG JSON interchange.
- Unknown functions remain symbolic. Real float evaluation does not support complex results, guaranteed intervals or arbitrary precision transcendentals. No assumption engine yet.
- Build/test/runtime use Go only. Race detector is a diagnostic exception because the host toolchain may require CGO; it is not linked into the product.
