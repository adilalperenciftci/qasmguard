# Decisions

## Local operation

Build one executable with Go 1.24 or later. There are no external Go modules. The program reads local files and writes its report to standard output. It has no provider API, execution command, mutation command or upload client. The example workflow lives outside the active workflow directory. The test package owns all mutation code.

The source and the compiled file are equally untrusted. A reviewer must choose a reference file they trust. A difference says that two inputs disagree under the stated model. It cannot attribute a change to a compiler or a person.

## Input

Use the [OpenQASM 2.0 grammar](https://arxiv.org/abs/1707.03429) with register broadcasts, mixed indexed operands, parameter expressions, includes, gate bodies, opaque declarations, measurement, reset, barriers and whole-register equality conditions. Built-in gates and library names are available without a library directive. The reader accepts extra syntax, including block comments, scientific notation and uppercase user names. It is a circuit reader, not a strict conformance validator.

The OpenQASM 3 subset accepts `qubit`, `bit`, measurement initializers and assignment, named constants, gates, barriers, reset, delays, conditional blocks and `else`. It accepts `inv`, `ctrl`, `negctrl` and bounded integer `pow`. Expand custom gates at the call site. Record the call line. Read the classical condition once per block. Global wire indices follow declaration order. Qubit 0 is the low state-vector bit.

Resolve `qelib1.inc` and `stdgates.inc` internally. Other includes stay under the input directory through `os.OpenRoot`. The in-memory parser never reads a file. Fail at the first invalid operand. The combined source limit is 8 MiB. Additional guards include 128 includes, 16 include levels, 4,096 wires and bits combined, 300,000 expanded operations, a 96-level recursion bound and separate work and argument limits.

Use the [OpenQASM 3 gate phase convention](https://openqasm.com/language/gates.html) and [standard library](https://openqasm.com/language/standard_library.html). An added control can turn a global phase into a relative phase. Treat the extension `cu3` as [`cu` with zero extra control phase](https://quantum.cloud.ibm.com/docs/en/api/qiskit/qiskit.circuit.library.CU3Gate). A declared opaque gate has no known action. Its use makes state analysis inconclusive.

## State and cleanup

A complex128 vector has 2^n entries. At 20 qubits one vector takes 16 MiB. Simulate the all-zero input for `scan`. Follow non-negligible measurement and reset outcomes separately. Compute both subspace norms directly. Drop outcomes below 1e-14. Reject norm drift above 1e-8. Cap simulation at 2,048 branches, 128 MiB of live branch vectors and a bounded amount of work. Exceeding a budget produces `uncertain`. A complete terminal readout leaves no wire to inspect.

RES001 weights the final probability of one across branches where the wire is still live. A measurement or reset retires a wire until another gate acts on it. Flag probability above 1e-9. ENT001 tests each wire against the rest of its pure branch. It uses the trace of the squared one-wire reduced density matrix. Purity below 1 − 1e-9 indicates entanglement. Require total affected branch weight above 1e-9. This avoids treating classical mixing alone as entanglement. It does not test separability of an arbitrary mixed state.

OpenQASM does not mark scratch space reliably. Check every unmeasured wire. Always show its register name. The confidence label describes the simulated evidence. A caller may have intended to return the state.

## Equivalence

A permutation renames both inputs and outputs. Classical destinations are fixed by flattened bit index. A terminal measurement can move past independent gates on other wires. Different qubit counts are an interface difference. Pin a known source-to-compiled permutation with `--map` to prevent automatic relabeling.

Through 7 qubits, build both matrices by running every basis column. Search all allowed permutations. Use the complex trace inner product to align a single phase across all columns. Compare the largest column L2 distance against `--atol`. The default is 1e-8. The accepted range is 1e-12 through 1e-3. This is full numerical comparison in double precision.

At 8 to 20 qubits, prefer a consistent positional mapping. Use a permutation-invariant input to prune incompatible marginals when needed. A fixed pilot input selects a candidate. Limit the search to 64 pilot mappings and 100,000 search nodes. Validate the selected candidate separately on 4 to 16 normalized complex Gaussian inputs. Fit one phase on the first validation input and reuse it. Work limits can shorten the run or make it inconclusive. Keep the seed for replay. Use a fresh seed for independent runs.

With zero observed failures in n independent trials, the one-sided 95% upper bound on random-input mismatch probability is `1 − 0.05^(1/n)`. This follows by solving `(1 − p)^n = 0.05`. With 16 trials it is 17.07%. This bound applies to the input distribution and threshold. It does not certify equality or cover adaptive inputs chosen after seeing a seed.

For mid-circuit measurements, resets and conditions, compare final classical word distributions when both files have named readouts. Use four permutation-invariant inputs through 10 qubits and 64 bits. They are all-zero, all-one, all-plus and a complex state indexed by Hamming weight. A probability gap above 1e-7 is a counterexample. Matching distributions, missing matrices or budget limits give `uncertain`. The unitary tolerance flag does not control this test.

Find the candidate interval by trimming matching prefixes and suffixes. Locally compare a single gate against at most six operations on four wires. A removal points to the nearest surviving gate. Report one-based expanded gate numbers. The interval is a review aid. Multiple edits or reordering can widen it.

## Pattern review

- REG001 checks quantum names and indices even when simulation is unavailable.
- XT001 uses a user-supplied undirected graph. Two disjoint edges must share a connecting edge and carry two-wire gates in at least four consecutive inferred layers. Place each operation in its earliest free layer. Barriers synchronize their operands. Conditional blocks fence the schedule. No overlap is inferred inside them.
- IDLE001 checks gaps of 16 layers between operations and runs of idle slots. It also checks explicit delays of at least 1 microsecond or 1,000 device ticks. These two duration thresholds are independent. Report one interval per wire.
- RED001 verifies the full local matrix up to phase at 1e-10 on at most two wires. The window covers 2 through 12 consecutive operations. It also looks for pairs separated by unrelated gates. Stop at barriers and nonunitary boundaries. Show at most 20 matches and state any truncation.

Thresholds are review policies. Hardware time, physical crosstalk, reset fidelity, device identity and malicious intent cannot be inferred from these files. See the [literature table](docs/prior-work.md).

## Evaluation choices

Keep all original benchmark files, including malformed inputs. Count clean alerts by circuit. Never credit an existing alert as a detection in a new block. Test changes only in memory. Report short patterns below the chosen thresholds as misses. Use the published transpiler pairs separately because their exact semantics have no independent labels. Preserve both the initial and revised measurements in the [evaluation notes](docs/evaluation.md).
