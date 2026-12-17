# qasmguard

qasmguard checks local OpenQASM files for compiler changes, residual qubit states and circuit patterns that deserve review.

```sh
qasmguard scan examples/residual.qasm
```

```text
qasmguard scan  |  findings  |  2 qubits
File  examples/residual.qasm

examples/residual.qasm:7  RES001  Residual state  [high]
  anc[0] remains unmeasured with P(1) = 0.5. Check whether it is an output.
  Rand et al., ReQWIRE (2018)

Skipped  XT001 needs --coupling
```

| Rule | Clean alerts | Changed cases caught | Misses |
|---|---:|---:|---|
| EQ001 · Added X | 0/43¹ | 41/43 | 2 inconclusive readouts |
| RES001 · Residual state | 4/43 | 43/43 | 0 |
| ENT001 · Entangled wire | 1/43 | 43/43 | 0 |
| XT001 · Neighboring pairs | 0/43 | 32/43 | 11 three-layer cases |
| REG001 · Outside allocation | 0/43 | 43/43 | 0 |
| IDLE001 · Idle interval | 7/43 | 32/43 | 11 twelve-layer gaps |
| RED001 · Canceling gates | 9/43 | 43/43 | 0 |

**Limits.** The ideal simulator stops at **20 qubits**. It makes **no hardware measurements**. The schedule is inferred. A finding cannot establish intent. Larger comparisons use random inputs.

¹ Five clean comparisons were inconclusive. Across all rules 18 of 43 valid inputs raised a review alert. We count each as a false alarm. Four additional QASMBench files had invalid registers. See the [full evaluation](docs/evaluation.md) and [case data](docs/evaluation.csv).

## Build and run

Use Go 1.24 or later. The module has no third-party dependencies.

```sh
go build -trimpath -o qasmguard .
./qasmguard scan examples/bell.qasm --coupling examples/line.json
./qasmguard diff examples/bell.qasm test/testdata/diff/compiled.qasm
./qasmguard explain EQ001
```

On Windows use `go build -trimpath -o qasmguard.exe .` and run `.\qasmguard.exe`. The example diff finds an extra X at compiled gate 2, line 6. Exit code 1 is expected.

| Command | Options |
|---|---|
| `scan file.qasm` | `--coupling map.json` enables XT001. |
| `diff source.qasm compiled.qasm` | `--map 1,0` fixes the source-to-compiled wire order. `--seed 42` replays random inputs. `--atol 1e-5` changes the unitary tolerance. |
| `explain RULE` | Print the rule, rationale and publication. |

All commands accept `--format text`, `--format json` or `--format sarif`. The shortcuts `--json` and `--sarif` also work. Output goes to stdout. See the [manual GitHub Actions example](examples/github-actions.yml).

| Exit | Meaning |
|---:|---|
| 0 | No findings in the checks run, a matching comparison, or a successful explanation |
| 1 | Findings, an out-of-range wire, or a circuit mismatch |
| 2 | Invalid syntax, file, option or coupling map |
| 3 | Incomplete analysis or inconclusive comparison. Inspect the limits and any partial findings. |

## Reading a result

- Supply undirected edges as `[[0,1],[1,2],[2,3]]`, `{"edges":[[0,1]]}` or `{"coupling_map":[[0,1]]}`. Wire 0 is the first declared qubit. A missing map skips XT001.
- `scan` starts in the all-zero state. It follows ideal measurement and reset branches. It reports any dirty, unmeasured output. Check the wire name before treating an intentional output as an ancilla.
- `diff` compares all unitary columns through 7 qubits. At 8 to 20 qubits, `probably_equivalent` means the tested states agreed. The 95% upper bound concerns the chance of a mismatch on another random input. It is not the probability that the circuits are equivalent.
- One wire permutation applies to both input and output. Terminal measurements must agree on classical destinations. Dynamic circuits can produce a counterexample. Matching probe distributions leave the comparison `uncertain`.
- The default tolerance is `1e-8`. A rounded angle can exceed it. On 38 published pairs, 14 differences disappeared at `1e-5`. Check the [sensitivity study](docs/evaluation.md#published-compilations) before relaxing the tolerance.

## Tests and references

```sh
go test -count=1 ./...
go vet ./...
go test ./internal/qasm -run '^$' -fuzz '^FuzzParse$' -fuzztime 16m -parallel 3 -timeout 22m
```

The CLI only reads local files. Test mutations stay under [test](test). See the [verification record](docs/verification.md) for the fuzz runs and simulator checks. [Decisions](DECISIONS.md) covers the accepted language, numerical checks and resource limits. [Prior work](docs/prior-work.md) maps the rules to publications. [Roadmap](ROADMAP.md) lists gaps.
