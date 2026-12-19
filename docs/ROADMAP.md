# GoSym master roadmap

**Mission: GoSym should become for Go what SymPy is for Python.**

This is a capability-led plan, not a calendar promise. Releases are gates, not arbitrary batches of generated code. Keep the Go-native API, standalone distribution, exactness where feasible, and independently testable semantics. All versions below 1.0 may change APIs. No Python, CGO, external CAS or Lean as build/test/runtime dependencies. New algorithms may be researched using public upstream code, issues, papers and PRs; all incorporated fixtures must be self-contained Go/JSON and tracked with provenance.

## Release map

| Milestone | Main deliverable | Status |
|---|---|---|
| 0.0.1 | Immutable symbolic kernel, parser, elementary diff, basic Q[x] | implemented, limited |
| 0.0.2 | Kernel hardening and expression interchange | implemented |
| 0.0.3 | Assumptions, domains, exact numbers | implemented |
| 0.0.4 | Rewrite engine, algebraic normalization, substitutions | implemented |
| 0.1.0 | Production-quality elementary algebra and calculus core | implemented |
| 0.2.0 | Univariate and multivariate polynomial engine | planned |
| 0.3.0 | Factorization, rational functions, Gröbner bases | planned |
| 0.4.0 | Matrices and exact linear algebra | planned |
| 0.5.0 | Equation solving and inequalities | planned |
| 0.6.0 | Numeric arbitrary precision and special functions | planned |
| 0.7.0 | Series, limits, asymptotics | planned |
| 0.8.0 | Symbolic integration and transforms | planned |
| 0.9.0 | ODE, recurrences, discrete math and logic | planned |
| 0.10.0 | Geometry, combinatorics, number theory | planned |
| 0.11.0 | Code generation, optimization and scalable execution | planned |
| 0.12.0 | Statistics, units, physics and tensors | planned |
| 0.13.0 | Interactive workflows, visualization, advanced domains | planned |
| 1.0.0 | Stable, broadly usable CAS with documented coverage | planned |
| 1.x–2.x | Close measured gaps against SymPy | planned |

## Phase A — solid core

### 0.0.1 — foundation (this release)
- [x] Context-local immutable DAG and structural interning; canonical scalar Add/Mul/Pow.
- [x] Exact integers and rationals; basic elementary functions and formal derivative.
- [x] Parser/printer, simultaneous symbol substitution, exact and float64 evaluation.
- [x] Budgeted expansion; dense Q[x] polynomial extraction, division, GCD, small-degree rational roots.
- [x] CLI, tests, deterministic generated properties, race/fuzz/benchmark commands, release docs.
- [ ] General simplification, complete domain semantics, production resource control (explicitly deferred).

### 0.0.2 — kernel hardening
- [x] Replace string-based sort keys with stable structural ordering and hash; avoid eager expansion of DAG text.
- [x] Profile interning, key allocation and arena layout; evaluate node IDs and sharded locks vs baseline.
- [x] Introduce typed errors (unsupported, undefined, budget exceeded, malformed, context mismatch).
- [x] Add context.Context cancellation and unified per-operation resource budgets (nodes, depth, bits, work, deadline).
- [x] Design versioned deterministic DAG JSON interchange with validation, import across contexts and stable fingerprints.
- [x] Parser tokens with spans, scientific decimals, optional implicit multiplication (explicit parsing mode), safe limits.
- [x] Property tests for round-trip, ownership, immutability, deterministic ordering, concurrency, error paths.
- Gate: no parser crashes in bounded 10-minute fuzz campaign; 10k generated round-trips; race clean; benchmark and allocation baseline archived; no dependency growth.

### 0.0.3 — numbers and assumptions
- [x] Integer/Rational specialized representation, exact algebraic numbers roadmap, symbolic pi/e/I, infinity and NaN semantics.
- [x] Tri-state true/false/unknown properties: finite, integer, rational, real, complex, zero/nonzero, positive/negative, even/odd.
- [x] Assumption scope and consistency, domain-aware symbol identities, sign inference and implication tests.
- [x] Decide branch conventions, extended real/complex domains, undefined/pole representation, formal vs analytic rewrite modes.
- [x] Domain-preserving conditions or explicit conditional expression results for cancellation and radicals.
- Gate: curated singularity/branch corpus; no x/x=1 without condition in strict mode; assumptions must not leak between contexts.

### 0.0.4 — manipulation
- [x] Pattern AST, wildcards, sequence matching, structural replacement, simultaneous and ordered substitution, capture avoidance.
- [x] Rule registry with preconditions, priorities, trace and budgets; cycle detection and fixed-point convergence controls.
- [x] Collect coefficients, combine fractions, rationalize denominators, cancel with assumptions, power/log/trig identities.
- [x] Free/bound symbols and alpha-equivalence for future sums/integrals/lambdas; separate noncommutative expressions from scalar multiplication.
- Gate: rule-level positive/negative tests, 10k deterministic generated algebra identities; no unsupported operation reported as solved.

### 0.1.0 — elementary mathematics
- [x] Stable provisional expression API, exact elementary simplifications, complex-aware elementary functions.
- [x] General chain/product rule, variable exponents with domain semantics, higher derivatives, validated unevaluated Derivative, gradient/Jacobian/Hessian, and shared resource budgets for composite calculus operations.
- [x] Elementary antidifferentiation of polynomials, sums, selected exp/trig functions with conditions and constant-of-integration convention.
- [x] Pretty text, LaTeX printer, structured CLI JSON, REPL; examples and package docs.
- Gate: advertised core operation families covered by focused tests, 10k+ reproducible checks, correctness audit of explicit singularities and conditional CLI output, native cross-compilation and smoke tests. Statement coverage is reported separately and is not claimed as 100%.

## Phase B — algebra backbone

### 0.2.0 — polynomial engine
- [ ] Coefficient domains Z, Q, finite prime fields, field/ring traits and conversions.
- [ ] Dense and sparse forms, multivariate monomials, lex/grlex/grevlex ordering, expression conversion with generator list.
- [ ] Addition, multiplication, division, pseudo-division, evaluation, differentiation, interpolation and content/primitive part.
- [ ] Euclidean/subresultant GCD, square-free decomposition, resultants/discriminants; modular algorithms and degree/bit budgets.
- [ ] Algorithm selection by sparsity/degree; Karatsuba and modular multiplication experiments.
- Gate: 10k seeded division/reconstruction/GCD identities across domains, prime-field tests, correctness for zero polynomials and invalid domains.

### 0.3.0 — factorization and algebraic systems
- [ ] Rational roots, cyclotomic/binomial patterns, irreducibility tests, finite-field factorization, Hensel lifting and integer factorization; multivariate factorization staged.
- [ ] Rational functions and normalization, partial fractions, polynomial rational cancellation with explicit conditions.
- [ ] Gröbner bases (Buchberger first; F4/F5 only if justified), reduction, ideal membership, elimination.
- [ ] Algebraic numbers (minimal polynomial, isolating intervals, exact comparison), root isolation and real-root counting.
- Gate: reconstruct factors exactly; certify GCD divisibility and Bézout where applicable; S-polynomials reduce to zero; test bounds and timeouts on hard ideals.

### 0.4.0 — matrices
- [ ] Dense/sparse exact matrices and immutable symbolic matrix expressions with shape checks.
- [ ] Fraction-free Gaussian/Bareiss elimination, determinant, rank, RREF, inverse, nullspace and exact linear systems.
- [ ] LU/QR/Cholesky where appropriate, characteristic/minimal polynomial, eigenvalues/eigenspaces and Jordan form staged.
- [ ] Block matrices, Kronecker products, matrix functions and symbolic matrix calculus staged.
- Gate: exact A*inverse(A)=I when invertible; rank/nullity checks; residual/shape tests; singular/underdetermined and 0x0 cases; benchmarks by density.

### 0.5.0 — equation solving
- [ ] Distinguish equations, relations and expressions; explicit solution domains (Q/R/C/Z), finite sets, intervals, conditional sets and unresolved results.
- [ ] Linear systems, quadratic/cubic/quartic formulas or exact root objects, polynomial roots with isolation.
- [ ] Rational and selected transcendental equations, substitution and elimination, Gröbner-based systems.
- [ ] Inequalities and piecewise functions; integer/Diophantine equations first supported families; numeric root finding with bracket/error.
- Gate: each returned candidate checked in original equation, domain restrictions preserved; test completeness only for classes with a proven algorithm; return unresolved instead of empty for unsupported cases.

## Phase C — analysis

### 0.6.0 — numerics and functions
- [ ] Arbitrary-precision floating arithmetic on math/big with controlled rounding, precision propagation and error reporting; arbitrary precision complex.
- [ ] Stable exp/log/trig/hyperbolic/powers with range reduction; gamma/beta, erf, Bessel, zeta, hypergeometric functions staged.
- [ ] Interval arithmetic and adaptive precision as distinct APIs; exact-to-numeric conversion with documented rounding.
- [ ] Orthogonal polynomials and special function derivatives/identities/recurrences.
- Gate: high-precision reference fixtures with source/precision, identities, error bounds and hard cancellation tests; distinguish approximate from certified enclosures.

### 0.7.0 — series and limits
- [ ] Formal power series, truncated arithmetic and composition, Taylor/Laurent series, asymptotic order.
- [ ] One-sided and two-sided limits, infinity, l'Hôpital where valid, dominant balance and asymptotic comparison.
- [ ] Multivariate series and Puiseux expansions later; convergence and uniformity limitations explicit.
- Gate: coefficients checked via derivative/recurrence, expansion remainder semantics, directional limit and nonexistence cases.

### 0.8.0 — integration and transforms
- [ ] Rule-based elementary integration; substitution, by-parts, rational partial fractions, trig substitution, definite elementary integrals.
- [ ] Risch-family algorithms for explicitly supported differential fields, algebraic/rational integration, special-function and heuristic fallbacks.
- [ ] Improper integrals with convergence conditions; adaptive numerical quadrature separately.
- [ ] Laplace, Fourier, Mellin, inverse transforms and convolution with domains/distributions staged.
- Gate: differentiate antiderivatives on valid domains; check definite integral endpoints and singularities; unsupported returns unevaluated integral, never invented result.

### 0.9.0 — equations and discrete calculus
- [ ] ODE classification, separable/linear/exact equations, constant-coefficient higher-order linear ODEs, initial conditions and systems.
- [ ] Differential operators and differential algebra; selected PDE methods with clear limits.
- [ ] Summations/products, telescoping, Gosper/Zeilberger methods, recurrence solvers, generating functions.
- [ ] Boolean logic, CNF/DNF, satisfiability and inference; set operations and relations.
- Gate: substitute ODE solutions, check initial/boundary conditions; recurrence residual; truth-table oracle for small Boolean problems.

## Phase D — domain breadth and performance

### 0.10.0 — discrete and geometric mathematics
- [ ] Number theory: gcd/lcm, modular inverses, CRT, primality, factorization, totient, continued fractions, congruences, partitions.
- [ ] Combinatorics: permutations, combinations, partitions, permutation groups, generating functions and enumeration with budgets.
- [ ] Geometry: points, lines, circles, conics, polygons, intersections, distances and exact predicates; 3D staged.
- [ ] Lie algebra/category theory inventory and selected foundational data structures.
- Gate: exact geometry incidence identities, known small-group order tests, number-theory reference values and factor reconstruction.

### 0.11.0 — compilation and performance
- [ ] CSE, symbolic cost model, controlled e-graph prototype (benchmark against deterministic rewriting before adoption).
- [ ] Generate idiomatic Go functions, exact or float64 targets with explicit precision/domain and identifier escaping; JS/C/Fortran optional later.
- [ ] DAG topological numeric evaluator, compiled execution plan and safe bounded caches, profiling-driven parallel workloads.
- [ ] Pure Go WASM interface, cancellation, memory ceilings, reusable worker pool only where profitable.
- Gate: generated Go code compiled and run against evaluator; reproducible p50/p95/allocations, no correctness regressions. Performance claims require comparable workloads and baseline methodology; 5–20x is aspiration, not measured target guarantee.

### 0.12.0 — applied mathematics
- [ ] Symbolic probability distributions, expectation/variance, moments, conditional probability, random variables and stochastic processes staged.
- [ ] Units, dimensional analysis, conversions with exact scale factors; physical constants with source/version.
- [ ] Vectors, coordinate systems, mechanics, tensors, indexed notation and contractions; quantum/optics extensions staged.
- [ ] Control systems, transfer functions, stability, circuit/network and signal analysis staged.
- Gate: dimension consistency, distribution normalization, independent analytical examples; avoid unsound unit cancellation or index capture.

### 0.13.0 — ecosystem
- [ ] CLI batch mode, JSON protocol, interactive REPL, embeddable HTTP example with strong resource limits.
- [ ] Plotting data generation and pure-Go SVG, rendering optional; no UI runtime dependency in core.
- [ ] Documentation search/index, recipes, examples, interoperability formats (MathML subset, LaTeX subset parsing, SMT-LIB subset).
- [ ] Advanced topics: holonomic functions, cryptography primitives, differential geometry, categories and Lie algebra according to demand.
- Gate: end-to-end examples on three major OSes, documented Go API, published conformance reports and security model.

## 1.0 gate and post-1.0

- [ ] Stable public API, SemVer, deprecation policy, module ownership/publishing, maintainer and security reporting process.
- [ ] High-confidence common use cases: exact algebra, calculus, matrices, polynomial operations, solving, numerical evaluation, documented limits.
- [ ] Feature matrix measured against pinned SymPy reference docs and independently authored regression corpus; no percentage from raw line count.
- [ ] Target 100k+ deterministic property/corpus cases across supported domains (not a substitute for coverage or correctness). Stable performance reports, race/fuzz/cross-build release gates.
- [ ] Complete missing capability inventory with issue links; prioritize user demand and algorithmic feasibility, not raw PR count.
- [ ] In 1.x/2.x improve advanced integration, solvers, PDE, physics, special functions, exact algebraic domains and module breadth. Full SymPy parity is a multi-year research objective, not guaranteed by 1.0.

## Continuous lanes (all milestones)

1. Correctness first: independent properties, curated regression fixtures, boundary tests, explicit unsupported outcomes.
2. Upstream discovery: scan open/merged/rejected SymPy PRs for reproducible failures and algorithms; record license/provenance and independent validation. No automated wholesale merges or executable upstream PRs in a privileged environment.
3. Performance: report cold/warm, same workload, hardware/toolchain, memory and confidence intervals; optimize measured hot paths.
4. Architecture: keep standard library only, separate numeric approximations from exact values, avoid monolithic packages as modules mature.
5. Release discipline: each milestone has meaningful coherent functionality, tests, documented limitations and changelog. Do not publish just because a patch was generated.

## References used to map the target surface

- SymPy 1.14 API reference: https://docs.sympy.org/latest/reference/index.html
- Feature overview: https://docs.sympy.org/latest/tutorials/intro-tutorial/features.html
- Core: https://docs.sympy.org/latest/modules/core.html
- Polynomial domains: https://docs.sympy.org/latest/modules/polys/index.html
- Solvers: https://docs.sympy.org/latest/guides/solving/index.html

These are scope references, not claims of compatibility or copied implementations. Pin exact upstream versions and commits when importing future fixtures.
