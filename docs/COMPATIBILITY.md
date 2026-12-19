# Capability matrix (v0.1.0)

Reference surface: SymPy 1.14 documentation. This matrix is qualitative, not a measured parity percentage. `Partial` means only explicitly described cases are supported.

| Area | Status | Implemented / gap | Next milestone |
|---|---|---|---|
| Integer/rational | Partial | Specialized exact integer (`*big.Int`) and reduced rational (`*big.Rat`), symbolic constants `pi`/`E`/`I`, extended `oo`/`-oo`/`zoo`/`nan` semantics; capped power folding; exact algebraic numbers planned for 0.3 | 0.3 |
| Symbolic core | Partial | Commutative scalar DAG, `Binder` (`Lambda`, `FreeSymbols`/`BoundSymbols`, `AlphaEqual`), `NonCommProduct` (`NonCommMul`), structural equality and hash-bucket interning, stable structural ordering, lazy text, typed failure categories, context cancellation and unified operation budgets, versioned DAG JSON interchange, cross-context `Import`, SHA-256 fingerprints, Add/Mul/Pow | 0.1 |
| Parsing | Partial | Lexer tokens with byte spans, explicit infix (default) and optional implicit multiplication mode, ASCII, finite and scientific decimals, functions, safe byte/token/depth/digit/exponent limits | 0.1 |
| Printing | Partial | Canonical text (`String`), Unicode pretty text (`Pretty`), LaTeX printer (`LaTeX`) with literal identifier escaping, structured CLI `--json` and interactive `repl`; strict-mode conditions are retained in JSON and text output | 0.13 |
| Simplification | Partial | Folding, like terms, positive powers, domain-aware `Simplify` (`ModeStrict`/`ModeFormal`), `RuleRegistry` fixed-point engine with trace/cycle detection, `Collect`, `CombineFractions`, `Cancel`, `RationalizeDenominator`, power/log/trig identity rules | 0.1 |
| Assumptions | Partial | Tri-state (`True`/`False`/`Unknown`) properties (`finite`, `integer`, `rational`, `real`, `complex`, `zero`/`nonzero`, `positive`/`negative`, `even`/`odd`), deductive closure with consistency checks, isolated context-local assumptions and nested `Scope`, sign/parity inference, `ModeStrict`/`ModeFormal` `Simplify` with `ConditionalResult` | 0.0.4 |
| Substitution | Partial | Capture-avoiding simultaneous symbol replacement, structural `SubstituteAll`, `SubstituteOrdered`, pattern AST (`Wild`, `WildSeq`, AC/ordered matching) and `Replace` | 0.1 |
| Differentiation | Partial | General chain/product/power rules, variable exponents with domain conditions (`DiffConditional`), inverse trig/hyperbolic, higher derivatives (`DiffN`), validated unevaluated `Derivative` (`DiffFormal`, `EvaluateDerivatives`), `Gradient`, `Jacobian`, `Hessian`; composite `*Context` variants share cancellation and resource budgets | 0.6/0.7 |
| Integration | Partial | Elementary antidifferentiation (`Integrate`, `IntegrateContext`, `Scope.Integrate`) of constants, polynomials, sums, affine powers, exp/log/trig/hyperbolic and `1/(1+u^2)` with domain conditions and C=0 convention; unsupported returns `ErrUnsupported` | 0.8 |
| Polynomials | Partial | Q[x], <=256 degree, add/mul/divrem/GCD | 0.2 |
| Factorization | Missing | No general factor function | 0.3 |
| Rational functions | Missing | No normalized rational function domain | 0.3 |
| Gröbner / algebraic numbers | Missing | No implementation | 0.3 |
| Matrix algebra | Missing | No implementation | 0.4 |
| Solvers | Partial | Rational roots only, degree <=2; no equations API | 0.5 |
| Inequalities/sets | Missing | No implementation | 0.5/0.9 |
| Numerics | Partial | Exact rational, real float64 (`EvalFloat`), and complex128 (`EvalComplex`) | 0.6 |
| Special functions | Missing | Elementary functions only | 0.6 |
| Limits/series | Missing | No implementation | 0.7 |
| Integral transforms | Missing | No implementation | 0.8 |
| ODE/PDE | Missing | No implementation | 0.9 |
| Discrete calculus/logic | Missing | No implementation | 0.9 |
| Number theory/combinatorics | Missing | No domain API | 0.10 |
| Geometry | Missing | No implementation | 0.10 |
| Codegen/optimization | Missing | DAG sharing only | 0.11 |
| Statistics/units/physics/tensors | Missing | No implementation | 0.12 |
| Plotting/interactive/advanced topics | Missing | CLI only | 0.13+ |

API is native Go, not a translation of Python call syntax. Do not claim compatibility for an entire SymPy module merely because one operation exists.
