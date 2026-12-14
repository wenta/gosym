# Changelog

## 0.0.2 — in progress

- Replaced text-based canonical operand sorting with deterministic structural ordering.
- Replaced string/child-ID interning keys with deterministic structural hashes, collision-checked hash buckets and exact structural comparison.
- Made expression text formatting lazy and concurrency-safe; construction no longer expands DAG text eagerly.
- Added independent tests for construction-order determinism, cross-context hash stability, lazy formatting and structural payload separation.
- Added repository ignores for generated build, coverage, profiling and local-tool artifacts.
- Added GitHub Actions gates for formatting, tests, vet, native smoke checks, the race detector, parser fuzzing and cross-builds.
- Added typed library errors with stable categories for unsupported operations, undefined results, exhausted budgets, malformed inputs and context mismatches, including parser byte offsets and `errors.Is`/`errors.As` support.
- Added allocation and concurrency benchmarks for interning. Profiling retained the single-mutex, ordinary-allocation design after `RWMutex` and sharded prototypes showed unfavorable end-to-end tradeoffs; measurements and rejected alternatives are documented.

## 0.0.1 — initial development snapshot

- Pure Go immutable context-local expression DAG and exact rational kernel.
- Canonical scalar arithmetic and basic elementary-function reductions.
- Expression parser, differentiation, substitution, real evaluation, expansion.
- Univariate rational polynomial arithmetic, division, GCD, rational low-degree roots.
- CLI, Go example, deterministic properties, fuzzing, race checks, benchmarks, roadmap and compatibility matrix.
- Known limitations: no assumption engine, general simplification, complete solvers, integration, or production resource isolation. Module path provisional; not published.
