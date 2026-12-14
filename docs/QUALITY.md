# Quality and upstream research policy

## Acceptance

Every release must pass `go test ./...`, `go vet ./...`, formatting check and native build with CGO disabled. Run the race detector when supported, fuzz parsers, run deterministic generated identities, and store benchmark environment details. Add regression tests before fixing a bug. Future work: coverage per public operation, bounded adversarial inputs, CI OS smoke matrix, reproducible corpus and benchmark reports. Counts measure test executions, not a proof of correctness.

GitHub Actions runs the Linux quality and native smoke gate, race detector, a bounded parser fuzz smoke test and the repository's cross-build target matrix. A successful workflow is evidence for that revision and runner only; it is not a full runtime test on every generated target.

## Upstream PR intake

Track upstream repository, exact commit or PR URL, affected domain, bug/feature, license/attribution, preconditions, example, independent expected outcome, test and decision. Classify candidates by mathematical correctness, user impact, maturity, implementation cost, regression risk and overlap. Never assume an open PR is correct. Do not execute arbitrary upstream code in a privileged environment. Reimplement with Go-native data structures; review any adapted source and retain applicable copyright notices. Use independent algebraic identities, published references, exact rational witnesses and explicit numeric tolerances. No Python or external CAS needed by the repository. Any separately obtained reference output is data, must be pinned and provenance-tracked, and is not authoritative when it conflicts with mathematical facts.

Template:

```
ID: GS-...
Source URL / revision:
License and attribution:
Operation / domain / preconditions:
Input and expected outcome:
Independent validation method:
Regression fixture path:
Decision: candidate | rejected | ported | verified
```

## Performance

`go test -bench=. -benchmem` is an internal baseline, not a comparison with SymPy. Compare the same expression, exactness, domain, cold/warm cache policy, parsing inclusion, output materialization and CPU/thread counts before publishing speedups. Keep performance baselines separate from correctness gates.
