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

The short local sample indicates lower latency and fewer allocation events for these two workloads, while bytes allocated increased by about 4% for Parse and 6% for DiffWarm. This is an internal before/after observation, not a release benchmark or a comparison with another CAS. The full 0.0.2 profiling and allocation-layout roadmap item remains open.
