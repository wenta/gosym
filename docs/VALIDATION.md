# v0.0.1 validation report

Environment: Go 1.23.2, linux/amd64, AMD EPYC 9V74, benchmark GOMAXPROCS=5. Actual execution in the build environment, not on Apple Silicon.

| Check | Result |
|---|---|
| `./run.sh all` | PASS (gofmt, tests, vet, CLI build and smoke checks, CGO disabled) |
| `go test -race ./...` | PASS (root and CLI) |
| `go test -cover ./...` | root 88.5%, CLI 78.0% statement coverage; example not tested directly |
| Generated properties | 1000 deterministic polynomial cases, checking exact expanded evaluation, derivative and division |
| JSON regression corpus | 6 cases, independent authored expected values |
| `FUZZTIME=5s ./run.sh fuzz` | PASS, 66,527 executions on final kernel (two workers) |
| `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ...` | PASS, Mach-O arm64 executable; not run on macOS |
| `CGO_ENABLED=0 go list -m all` | only gosym.dev/gosym, no external modules |

Internal benchmark sample (`-benchtime=100ms`, no comparison to SymPy):

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| Parse | 34805 | 13170 | 608 |
| DiffWarm | 50714 | 16354 | 859 |
| Polynomial (x+1)^32 | 127012 | 104512 | 3817 |

Benchmark snapshot precedes CLI test addition; kernel unchanged. Short runs are only initial baselines. High allocation counts are a known optimization opportunity. No differential comparison to SymPy, imported upstream PRs, external corpus, formal correctness proof or full-platform runtime tests were performed. CI is configured but has not run on GitHub. Not suitable for untrusted workloads. See ARCHITECTURE and COMPATIBILITY for semantics and limitations.

## 0.0.2 development measurement — structural kernel

Environment: Go 1.25.4, darwin/arm64, Apple M4, benchmark GOMAXPROCS=10. Three default-duration samples of `CGO_ENABLED=0 go test -run='^$' -bench='Benchmark(Parse|DiffWarm)$' -benchmem -count=3`, before and after the structural ordering/hash change in the same worktree and environment.

| Benchmark | Median before | Median after | Allocation count before / after | Bytes before / after |
|---|---:|---:|---:|---:|
| Parse | 14,842 ns/op | 10,876 ns/op | 628 / 598 allocs/op | 13,132 / 13,662 B/op |
| DiffWarm | 21,052 ns/op | 16,491 ns/op | 881 / 837 allocs/op | 16,255 / 17,276 B/op |

The short local sample indicates lower latency and fewer allocation events for these two workloads, while bytes allocated increased by about 4% for Parse and 6% for DiffWarm. This is an internal before/after observation, not a release benchmark or a comparison with another CAS. The dedicated interning and allocation-layout evaluation was completed separately below.

## 0.0.2 interning profile and synchronization decision

Environment: Go 1.25.4, darwin/arm64, Apple M4, benchmark GOMAXPROCS=10. Five default-duration samples per retained baseline and prototype; medians below. Names for the 256-node miss batch were prepared outside the timed region. CPU, allocation and mutex profiles were captured with Go's benchmark profile flags; this local Go distribution did not include the `pprof` reporting tool, so no unobserved stack attribution is claimed.

| Workload | Single mutex retained | `RWMutex` prototype | 16-shard prototype |
|---|---:|---:|---:|
| Intern existing node, sequential | 19.41 ns/op | 18.51 ns/op | 20.44 ns/op |
| Intern existing node, parallel same key | 87.65 ns/op | 108.1 ns/op | 87.93 ns/op |
| Intern existing nodes, parallel 256 keys | 97.73 ns/op | not measured | 49.88 ns/op |
| Create 256 symbols | 23.798 µs/op | 25.413 µs/op | 25.682 µs/op |
| Parse in a fresh context | 10.950 µs/op | not measured | 11.486 µs/op |

The retained hit paths allocate zero bytes. `unsafe.Sizeof(node{})` is 112 bytes on this target. The fresh 256-symbol batch uses 68,088 B and 528 allocations, about 266 B and 2.06 allocations per retained node including map/bucket overhead. Sixteen shards reduced distinct-key contention by about 49% but increased sequential hit time by about 5%, new-node batch time by about 8%, and fresh-context Parse time by about 5%; it also spread storage over more maps. Eight shards used all eight buckets in the fixture but showed no throughput benefit, consistent with cache-line contention between adjacent locks. `RWMutex` worsened the parallel same-key case by about 23%.

Decision: retain the single mutex, context-local node IDs and ordinary Go allocation for 0.0.2. Keep the four interning benchmarks as regression baselines. Revisit sharding or an arena only with a representative long-lived shared-context workload and end-to-end gain, rather than a single favorable microbenchmark.

## 0.0.2 kernel hardening validation snapshot

Environment: Go 1.25.4, darwin/arm64, Apple M4, `GOMAXPROCS=10`, CGO disabled for standard test/build/fuzz/bench runs.

| Check | Result |
|---|---|
| `./run.sh all` | PASS (`gofmt`, tests, `go vet`, CLI build and smoke checks) |
| `./run.sh race` | PASS (`gosym` 6.968s, `cmd/gosym` 1.216s) |
| `CGO_ENABLED=0 go test -cover ./...` | root 85.6%, CLI 78.0% statement coverage |
| `TestPropertyRoundTrip10k` | PASS, 10,000 deterministic generated round-trips (text, DAG JSON, `Import`, SHA-256 fingerprint) |
| `FUZZTIME=10s ./run.sh fuzz` | PASS, 340,956 executions on `FuzzParseRoundtrip` (2 workers, 0 crashes) |
| `go test -fuzz=FuzzUnmarshalDAG -fuzztime=5s` | PASS, 205,494 executions (2 workers, 0 crashes) |
| `CGO_ENABLED=0 go list -m all` | only `gosym.dev/gosym`, zero external dependencies |

Internal benchmark baseline (`CGO_ENABLED=0 go test -run='^$' -bench=. -benchmem -benchtime=200ms`, no comparison to SymPy):

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| Parse | 14047 | 15888 | 589 |
| DiffWarm | 17494 | 17437 | 838 |
| Polynomial | 98133 | 111536 | 4669 |
| InternHit | 20.22 | 0 | 0 |
| InternMissBatch (256 nodes) | 25466 | 68088 | 528 |
| InternHitParallel | 106.8 | 0 | 0 |
| InternDistinctParallel | 112.2 | 0 | 0 |

Note: the bounded 10-minute parser fuzz campaign listed in the 0.0.2 release gate has not yet been executed in this session (only the 10-second parser fuzz and 5-second DAG JSON fuzz runs above).

## 0.0.3 numbers and assumptions validation snapshot

Environment: Go 1.25.4, darwin/arm64, Apple M4, `GOMAXPROCS=10`, CGO disabled for standard test/build/fuzz runs.

| Check | Result |
|---|---|
| `./run.sh all` | PASS (`gofmt`, tests, `go vet`, CLI build and smoke checks) |
| `./run.sh race` | PASS (`gosym` 7.063s, `cmd/gosym` 1.252s) |
| `CGO_ENABLED=0 go test -count=1 -cover ./...` | root 80.2%, CLI 78.0% statement coverage |
| 0.0.3 gate corpus | PASS (`numbers_test.go`, `assumptions_test.go`, `domain_test.go`: curated singularity/branch corpus, strict `x/x` condition, context/scope isolation) |
| `FUZZTIME=5s ./run.sh fuzz` | PASS, 437,588 executions on `FuzzParseRoundtrip` (2 workers, 0 crashes) |
| `CGO_ENABLED=0 go list -m all` | only `gosym.dev/gosym`, zero external dependencies |

## 0.0.4 manipulation validation snapshot

Environment: Go 1.25.4, darwin/arm64, Apple M4, `GOMAXPROCS=10`, CGO disabled for standard test/build runs.

| Check | Result |
|---|---|
| `./run.sh all` | PASS (`gofmt`, tests, `go vet`, CLI build and smoke checks) |
| `./run.sh race` | PASS (`gosym` 10.782s, `cmd/gosym` 1.251s) |
| `CGO_ENABLED=0 go test -count=1 -cover ./...` | root 79.0%, CLI 78.0% statement coverage |
| `TestPropertyAlgebraIdentities10k` | PASS, 10,000 deterministic generated algebra identities (`Collect`, `CombineFractions`, `Cancel`, `RationalizeDenominator`, `IdentityRules`) |
| 0.0.4 gate checks | PASS (rule-level positive/negative tests, unsupported denominator returns `ErrUnsupported`, capture-avoidance, alpha-equivalence, cycle detection) |
| `CGO_ENABLED=0 go list -m all` | only `gosym.dev/gosym`, zero external dependencies |

## 0.1.0 elementary mathematics validation snapshot

Environment: Go 1.25.4, darwin/arm64, Apple M4, `GOMAXPROCS=10`, CGO disabled for standard test/build/cross-build runs.

| Check | Result |
|---|---|
| `./run.sh all` | PASS (`gofmt`, tests, `go vet`, CLI build, smoke checks, `version == 0.1.0`) |
| `./run.sh race` | PASS (`gosym` 15.607s, `cmd/gosym` 1.234s) |
| `./run.sh cross` | PASS (`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, `js/wasm`) |
| `go run ./examples/basic` | PASS (native smoke run) |
| `CGO_ENABLED=0 go test -count=1 -cover ./...` | root 77.6%, CLI 74.1% statement coverage |
| `TestPropertyElementaryCalculus10k` | PASS, 10,000 reproducible differentiation + antidifferentiation checks (`d/dx(Integrate(f)) == f`) |
| Cumulative generated checks | 31,000+ deterministic generated cases across `TestGeneratedPolynomialIdentities` (1k), `TestPropertyRoundTrip10k` (10k), `TestPropertyAlgebraIdentities10k` (10k), and `TestPropertyElementaryCalculus10k` (10k) |
| `CGO_ENABLED=0 go list -m all` | only `gosym.dev/gosym`, zero external dependencies |

## 0.1.0 post-review remediation

Environment: Go 1.25.4, darwin/arm64, Apple M4. Executed locally on 2026-12-19. Go emitted sandbox-only warnings when attempting to refresh its module stat cache outside the workspace; all listed commands exited successfully.

| Check | Result |
|---|---|
| `./run.sh all` | PASS (formatting, tests, vet, CLI build and smoke checks) |
| `go test -count=1 -race ./...` | PASS (`gosym` 14.158s, `cmd/gosym` 1.227s) |
| `./run.sh cross` | PASS (`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, `js/wasm`) |
| `go test -count=1 -cover ./...` | root 78.3%, CLI 76.8% statement coverage; example 0.0% |
| `FUZZTIME=5s ./run.sh fuzz` | PASS, 367,882 executions of `FuzzParseRoundtrip` with two workers |
| Large exact-power round-trip follow-up | PASS: `7000000000^170` retained as a seed and dedicated regression; subsequent 20-second fuzz run completed 655,774 executions with two workers |
| Focused regressions | PASS: malformed/oversized `Derivative` orders, shared composite-operation budgets, cancellation, nested integration expansion cap, conditional text CLI/REPL output, escaped LaTeX identifiers |

The remediation added no dependency and makes no performance or SymPy-parity claim.
