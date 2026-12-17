# Evaluation

Run from the repository root with `go test -count=1 -v ./test -run 'TestEvaluation|TestPublishedPairs'`. The tests compute the cases again and compare the rows with [evaluation.csv](evaluation.csv) and [published-pairs.csv](published-pairs.csv). All inputs are local. The random seed is 20261217.

## Inputs and labels

The [QASMBench small directory](https://github.com/pnnl/QASMBench/tree/357b942396d5c2b7cbc1c229c585a6ef5ccaebac/small) contains 43 source files at the pinned revision. The [local copy](../test/testdata/qasmbench) keeps every source. Four files refer to undeclared `q` and `c` registers in their final measurements. The first bad lines are hhl_n10 line 186801, vqe_uccsd_n4 line 225, vqe_uccsd_n6 line 2286 and vqe_uccsd_n8 line 10813. REG001 stopped at each first invalid qubit. These are real input errors, excluded from clean rates.

Add Bell, GHZ, QFT and Grover from [examples](../examples) to the 39 valid source files. The resulting 43 circuits have 2 to 10 qubits. Assume each original is benign. A clean alert counts once per rule per file, even if the rule correctly notices an intentional output or a compiler artifact. **18/43 clean files raised at least one alert (41.9%).** There were 22 file-rule matches. The four standard examples had no alerts.

## Results by rule

| Rule | Clean false alarms | Changed cases caught | Misses and reason |
|---|---:|---:|---|
| EQ001 | 0/43 (0.0%)¹ | 41/43 (95.3%) | 2 dynamic cases gave matching readout probes |
| RES001 | 4/43 (9.3%) | 43/43 (100%) | 0 in the cleanup fixture |
| ENT001 | 1/43 (2.3%) | 43/43 (100%) | 0 in the same fixture |
| XT001 | 0/43 (0.0%) | 32/43 (74.4%) | 11 had 3 overlapping layers, below 4 |
| REG001 | 0/43 (0.0%) | 43/43 (100%) | 0 at the first invalid index |
| IDLE001 | 7/43 (16.3%) | 32/43 (74.4%) | 11 gaps lasted 12 layers, below 16 |
| RED001 | 9/43 (20.9%) | 43/43 (100%) | 0 with the revised 12-gate window |

¹ The clean EQ001 control compares each file with itself. There were 34 full matches, 4 probabilistic matches and 5 inconclusive comparisons. The inconclusive files were bb84_n8, inverseqft_n4, ipea_n2, qec_sm_n5 and shor_n5. Treating those five as abstentions gives 0/38 false alarms on decided cases.

### Clean alerts

| Rule | Circuits |
|---|---|
| RES001 | adder_n10, qpe_n9, sat_n7, shor_n5 |
| ENT001 | shor_n5 |
| IDLE001 | adder_n10, basis_test_n4, basis_trotter_n4, error_correctiond3_n5, hhl_n7, pea_n5, qaoa_n6 |
| RED001 | bb84_n8, bell_n4, grover_n2, hs4_n4, ising_n10, linearsolver_n3, lpn_n5, qec_en_n5, shor_n5 |

### Changes and misses

[The test](../test/evaluation_test.go) makes six changes per valid source, 258 cases in total. Only a finding on the appended block gets credit for that block. All added wires are local test fixtures. A synthetic line graph uses flattened wire indices. The same zero-based case index selects the short overlap and short idle cases.

- **EQ001** inserts one X near the middle of the top-level gate stream. It catches 38 changes by unitary or state comparison and 3 by classical output differences. In inverseqft_n4 an X before line 11 passes through H as a Z immediately before readout. That phase does not change the measurement probabilities. In shor_n5 the X is on q[4] before line 18, after reset. The four probes had matching final classical distributions. Neither case establishes full equivalence. Both count as misses.
- **RES001 and ENT001** share a clean two-wire compute and uncompute block. The clean control returns both wires to zero. Removing the inverse controlled gate leaves the auxiliary wire entangled. Each check must name that wire. Repeating one fixture on different circuits tests integration. It gives limited evidence about other cleanup failures.
- **XT001** adds an isolated schedule with 3, 4, 6 or 8 overlapping layers. **IDLE001** adds a gap of 12, 16, 20 or 32 layers. Both missed adder_n10, basis_trotter_n4, deutsch_n2, fredkin_n3, inverseqft_n4, linearsolver_n3, qaoa_n6, qpe_n9, shor_n5, variational_n4 and standard_ghz. Each had the shortest variant. Every case meeting the policy threshold was reported.
- **REG001** references index `size` of the first quantum register. **RED001** adds inverse rotations, two Hadamards, S and its inverse, or eight T gates. No attack or hardware job was run.

### Changes during development

At commit `ed0165f`, EQ001 caught 38/43 and RED001 caught 33/43. A classical-output witness added three EQ001 detections. Increasing the local window from 6 to 12 gates detected the 10 missed eight-T sequences. The clean rates stayed the same. The same dataset informed both improvements. These are regression measurements with known labels, not an independent estimate of field accuracy.

## Equivalent rewrites

For each of the 38 unitary-compatible inputs, reparse three variants. Replace a gate with a decomposition, rotate every wire index by one with the readout attached, then combine both changes. Each group had 34 full matches and 4 probabilistic matches. All **114/114** were accepted, including 102 full comparisons and 12 sampled comparisons. The other five circuits contain feedback or reuse. They are outside this rewrite test.

## Published compilations

There are 42 published compiled files. Four have invalid source counterparts. sat_n7 has no compiled counterpart. The other 38 pairs were read from the pinned benchmark without modifying angles. The study uses a separate table because there is no independent exact-equivalence label.

| Unit vector tolerance | Full match | Sampled match | Different | Uncertain |
|---|---:|---:|---:|---:|
| 1e-8, default | 17 | 2 | 14 | 5 |
| 1e-5 | 29 | 4 | 0 | 5 |

The 14 strict differences had state-vector distances from 2.32e-8 to 4.20e-7. The full comparison reports the largest column distance after phase alignment. A failed large comparison can report the pilot distance. The discrepancies are consistent with finite decimal precision. Their causes were not independently verified. A looser threshold can hide a real small change.

## Scope

The [QASMBench paper](https://doi.org/10.1145/3550488) describes general circuit benchmarks. The suite supplies neither attack labels nor hardware timing. This evaluation measures the listed synthetic changes. It cannot estimate the probability of physical leakage or malicious intent. See [decisions](../DECISIONS.md) for budgets and the confidence calculation.
