# Verification record

17 December 2026, Windows amd64. Go 1.27.5 was used for the binary and the fuzz runs. `go test -count=1 ./...` and `go vet ./...` passed under Go 1.24.13 and 1.27.5. The Linux amd64 cross-build completed. Only the Windows binary was executed.

## Parser

Two local runs completed without a crash. Counts are executions, including repeats. The second run used the final parser and exercised statement fragments under both version headers. It started with the first run's cached corpus.

```sh
go test ./internal/qasm -run '^$' -fuzz '^FuzzParse$' -fuzztime 16m -parallel 3 -timeout 22m
```

| Run | Time | Executions | Initial corpus | Final corpus | Result |
|---|---:|---:|---:|---:|---|
| Initial | 16m | 60,794,056 | 7 | 476 | PASS |
| Final | 16m | 42,968,130 | 476 | 705 | PASS |

The [OpenQASM 2 examples at d1a1002](https://github.com/openqasm/openqasm/tree/d1a100251bb5794e81cb46e55a69651ac9181554/examples) supplied 13 valid and 2 deliberately invalid inputs. The CLI read the 13 valid files. It rejected the unknown gate and the missing semicolon. These examples are separate from the evaluation corpus.

## Simulation and comparisons

- Bell and GHZ amplitudes and reduced-state purity, including a 20-wire GHZ state.
- All eight columns of a three-wire QFT against the discrete Fourier formula.
- The marked state 11 after one two-wire Grover iteration.
- Complex states followed by gates and their adjoints, positive and negative controls, and the relative phase of controlled U.
- Branch probabilities, overwritten results, reset, feedback, terminal measurement, excess width and opaque operations.
- A 20-qubit GHZ circuit against a version with a decomposed Hadamard and a global phase. With seed 20261217 the 16 probes agreed. Maximum L2 distance was 3.208e-15.

See [evaluation](evaluation.md) for clean alerts, changed inputs and rounded compiler outputs.

## Interfaces

The README example matched stdout byte for byte after line-ending normalization. Scan, diff and explain SARIF samples passed the [SARIF 2.1.0 schema](https://json.schemastore.org/sarif-2.1.0.json). The manual workflow passed actionlint 1.7.12. No GitHub Actions job was started.

Project statement coverage was 89.6% with `go test -count=1 -coverpkg=github.com/adilalperenciftci/qasmguard/... -coverprofile=coverage.out ./...` and `go tool cover -func=coverage.out`.
