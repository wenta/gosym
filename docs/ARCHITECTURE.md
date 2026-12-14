# Architecture and decisions

## Current kernel

`Context` owns immutable nodes. `Expr` is a comparable pointer handle; private node fields keep rational values and edges immutable. Interning uses a context-local key composed from node kind, name, exact rational and child IDs. Canonical commutative operations flatten and sort operands, combine rational coefficients and repeated positive powers, and intern results. The mutex serializes insertion; traversal is lock-free over immutable nodes. Context retention is deliberate but needs bounded contexts or eviction/lifetime redesign for long-running workloads.

`parse.go` is a precedence-climbing parser, with right-associative powers and unary signs binding below powers. `calculus.go` implements per-operation DAG memoization, formal differentiation, simultaneous substitution, real evaluation and budgeted expansion. `polynomial.go` uses dense rational coefficients in ascending order, exact Euclidean division and monic GCD. Zero polynomial degree is -1. Root solving only covers rational roots for degree at most two.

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
- Eager string formatting and string sort keys are straightforward but expensive and can amplify DAGs; prioritize lazy printer/structural ordering before large workloads.
- Exact power folding capped at 1024 exponent magnitude and estimated 65536 bits; larger powers remain symbolic. Other operations do not yet have comprehensive bit/node/time ceilings.
- Input is capped at 16 KiB, parser recursion at 128; expansion uses a term-pair budget, polynomial degrees capped at 256. These are not a complete resource sandbox.
- Future packages should separate expression IR, domain system, algebra, calculus, matrices and optimization as their APIs mature. Do not introduce empty placeholder packages.
- Error-returning methods handle unsupported maths; invalid/foreign expression handles currently panic as API contract violations. Add typed errors and explicit context imports in 0.0.2.
- Unknown functions remain symbolic. Real float evaluation does not support complex results, guaranteed intervals or arbitrary precision transcendentals. No assumption engine yet.
- Build/test/runtime use Go only. Race detector is a diagnostic exception because the host toolchain may require CGO; it is not linked into the product.
