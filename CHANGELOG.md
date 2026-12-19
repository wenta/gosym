# Changelog

## 0.1.0 — elementary mathematics (Phase A complete)

- Bumped `Version` to `0.1.0`, completing Phase A (solid core).
- Added complex-aware elementary function reductions (`exp(I*pi)`, `sin`/`cos`/`tan` at multiples of `pi/2` and `pi/4`, `sinh`/`cosh`/`tanh`, `asin`/`acos`/`atan`, `asinh`/`acosh`/`atanh`) and complex numeric evaluation (`EvalComplex`, `EvalComplexContext`).
- Added variable-exponent differentiation with domain semantics (`DiffConditional`, `Scope.DiffConditional`), derivatives of inverse trig/hyperbolic functions, higher derivatives (`DiffN`, `DiffNContext`), validated unevaluated `Derivative` (`DiffFormal`, `EvaluateDerivatives`), and vector calculus (`Gradient`, `Jacobian`, `Hessian`). Composite calculus APIs now have context-aware variants and charge nested work to one shared budget.
- Added elementary antidifferentiation (`Integrate`, `IntegrateContext`, `Scope.Integrate`) for constants, polynomials, sums, affine powers, selected exp/log/trig/hyperbolic functions, and `1/(1+u^2)` with domain conditions and the C=0 convention; unsupported integrands return `ErrUnsupported`.
- Added `Expr.Pretty()` Unicode printer, `Expr.LaTeX()` printer with safe literal identifier escaping, package documentation (`doc.go`), structured CLI `--json` output, new CLI commands (`integrate`, `cancel`, `collect`, `grad`, `pretty`, `latex`), interactive `repl`, and updated `examples/basic`. Text CLI and REPL output retain all strict-mode domain conditions.
- Added 0.1.0 gate tests (`elementary_test.go`, expanded `cmd/gosym/main_test.go`) including 10,000 reproducible calculus checks (`TestPropertyElementaryCalculus10k`), singularity audits, malformed derivative and budget regressions, conditional CLI output checks, large exact-number parser/printer round-trips, and cross-build verification.

## 0.0.4 — manipulation

- Added `Binder` (`Bind`, `Lambda`) with `FreeSymbols` shadowing, `BoundSymbols`, `AlphaEqual`, and capture-avoiding `Substitute`, plus order-preserving `NonCommProduct` (`NonCommMul`) separated from scalar multiplication (including parser and DAG JSON interchange support).
- Added Pattern AST (`Exact`, `Wild`, `WildSeq`, `PatAdd`, `PatMul`, `PatNCMul`, `PatPow`, `PatCall`, `PatBind`), backtracking AC and ordered sequence matching, `Replace`, `SubstituteAll`, and `SubstituteOrdered`.
- Added `RuleRegistry` with deterministic priority ordering, preconditions, execution `Trace`, `Budget`/cancellation, exact cycle detection, and `MaxSteps` fixed-point convergence controls.
- Added algebraic manipulation operations (`Collect`, `CombineFractions`, `Cancel`, `RationalizeDenominator`) and domain-guarded identity rule sets (`PowerRules`, `LogRules`, `TrigRules`, `IdentityRules`).
- Added 0.0.4 positive/negative rule tests and 10,000 deterministic generated algebra identity checks (`TestPropertyAlgebraIdentities10k`).

## 0.0.3 — numbers and assumptions

- Specialized exact integer (`*big.Int`, `BigInt`, `IsInteger`, `Int64`) vs reduced non-integer rational (`*big.Rat`) storage with canonical equality.
- Added symbolic constants (`pi`, `E`, `I`) and extended infinity/indeterminate semantics (`oo`, `-oo`, `zoo`, `nan`/`undefined`) across kernel arithmetic, parser, DAG JSON interchange, differentiation, and float evaluation.
- Added tri-state (`True`/`False`/`Unknown`) mathematical properties (`finite`, `integer`, `rational`, `real`, `complex`, `zero`/`nonzero`, `positive`/`negative`, `even`/`odd`), deductive implication closure with consistency checks, context-local assumptions (`Assume`, `SymbolWith`, `Ask`), nested `Scope` isolation, and compound sign/parity inference.
- Added `ModeStrict` and `ModeFormal` rewrite modes, `Condition` / `ConditionalResult`, and domain-aware `Simplify` for pole cancellation, radicals (`sqrt(x^2)`), and `log`/`exp`/`abs` branch conventions.
- Added unit tests and a curated singularity/branch corpus (`numbers_test.go`, `assumptions_test.go`, `domain_test.go`) verifying `x/x` strict-mode conditions and no assumption leakage between contexts or scopes.

## 0.0.2 — kernel hardening

- Replaced text-based canonical operand sorting with deterministic structural ordering.
- Replaced string/child-ID interning keys with deterministic structural hashes, collision-checked hash buckets and exact structural comparison.
- Made expression text formatting lazy and concurrency-safe; construction no longer expands DAG text eagerly.
- Added independent tests for construction-order determinism, cross-context hash stability, lazy formatting and structural payload separation.
- Added repository ignores for generated build, coverage, profiling and local-tool artifacts.
- Added GitHub Actions gates for formatting, tests, vet, native smoke checks, the race detector, parser fuzzing and cross-builds.
- Added typed library errors with stable categories for unsupported operations, undefined results, exhausted budgets, malformed inputs and context mismatches, including parser byte offsets and `errors.Is`/`errors.As` support.
- Added allocation and concurrency benchmarks for interning. Profiling retained the single-mutex, ordinary-allocation design after `RWMutex` and sharded prototypes showed unfavorable end-to-end tradeoffs; measurements and rejected alternatives are documented.
- Added `context.Context` cancellation (`ErrCanceled` / `Error.Unwrap`) and unified per-operation `Budget` limits (nodes, depth, rational bits, work units, deadline/timeout) across calculus, polynomial, parsing, and interchange `*Context` APIs.
- Added versioned deterministic DAG JSON interchange (`MarshalDAG`/`UnmarshalDAG`, format `gosym-dag` v1) with strict schema/cycle validation, cross-context `Import`, and stable SHA-256 fingerprints (`Fingerprint`).
- Upgraded the parser with a span-tracking lexer (`Tokenize`, `Token`, `Span`), exact scientific decimal literals, explicit-by-default vs optional implicit multiplication (`ParseOptions.ImplicitMul`), and configurable byte/token/depth/digit/exponent safety limits.
- Added 0.0.2 unit, fuzz (`FuzzUnmarshalDAG`), and property tests covering 10,000 generated round-trips, context ownership, immutability, deterministic ordering, concurrency, and error paths.

## 0.0.1 — initial development snapshot

- Pure Go immutable context-local expression DAG and exact rational kernel.
- Canonical scalar arithmetic and basic elementary-function reductions.
- Expression parser, differentiation, substitution, real evaluation, expansion.
- Univariate rational polynomial arithmetic, division, GCD, rational low-degree roots.
- CLI, Go example, deterministic properties, fuzzing, race checks, benchmarks, roadmap and compatibility matrix.
- Known limitations: no assumption engine, general simplification, complete solvers, integration, or production resource isolation. Module path provisional; not published.
