# Prior work

Reviewed 17 December 2026. “Unverified” means I found no confirmed public implementation for that paper. A link identifies what I found. I did not run the hardware experiments.

| Publication | Threat or failure | Method in the paper | Open code | Use here |
|---|---|---|---|---|
| Deshpande et al., [Towards an Antivirus for Quantum Computers](https://arxiv.org/abs/2203.02649), HOST 2022 | Co-located work can disturb a computation | Look for suspicious instruction patterns before execution | Unverified | XT001, RED001 |
| Deshpande et al., [Design of Quantum Computer Antivirus](https://caslab.io/publications/deshpande2023design.pdf), HOST 2023 | Repeated gate patterns can induce crosstalk | Match a library of malicious subcircuits in a circuit representation | Unverified | XT001, RED001 |
| Harper et al., [Crosstalk Attacks and Defence in a Shared Quantum Computing Environment](https://arxiv.org/abs/2402.02753), 2024 preprint | Concurrent operations on nearby pairs | Characterize noise, test spectator qubits, separation and allocation | Unverified | XT001 |
| Mi, Deng and Szefer, [Securing Reset Operations in NISQ Quantum Computers](https://caslab.io/publications/mi2022securing.pdf), CCS 2022 | Incomplete reset can retain information | Compare post-reset measurements for different inputs and test repeated or randomized resets | [Yes](https://github.com/caslab-code/qc-secure-resets) | RES001 motivation only |
| Tan and Szefer, [I Know What You Are Reading](https://caslab.io/publications/tan2025know.pdf), QSec 2025 | Neighboring readout can reveal a state | Compare observed readout distributions under different neighboring states | Unverified | Hardware only |
| Roy, Das and Ghosh, [Hardware Trojans in Quantum Circuits, Their Impacts, and Defense](https://arxiv.org/abs/2402.01552), 2024 | An untrusted compiler inserts a gate | Train a convolutional classifier on circuit examples | Unverified | EQ001 threat model |
| Burgholzer and Wille, [Advanced Equivalence Checking for Quantum Circuits](https://arxiv.org/abs/2004.08420), 2020 and [compilation flow study](https://arxiv.org/abs/2009.02376) with Raymond | Rewrites and layout changes complicate verification | Combine simulation and decision diagrams, account for mappings | [MQT QCEC](https://github.com/munich-quantum-toolkit/qcec) | EQ001 method |
| Rand et al., [ReQWIRE](https://arxiv.org/abs/1901.10118), QPL 2018 | Discarding a dirty or entangled ancilla | Verify assertions about the state at disposal | [QWIRE](https://github.com/inQWIRE/QWIRE) | RES001, ENT001 |
| Smith et al., [Error Mitigation in Quantum Computers through Instruction Scheduling](https://arxiv.org/abs/2105.01760), 2021 | Errors accumulate in idle windows | Find slack and evaluate rescheduling with calibration circuits | Unverified | IDLE001 |
| Nam et al., [Automated optimization of large quantum circuits with continuous parameters](https://www.nature.com/articles/s41534-018-0072-4), 2018 | Gates can cancel while adding physical cost | Find inverse gates and simplify circuits | [Benchmark files](https://github.com/njross/optimizer), optimizer code unverified | RED001 |
| Cross et al., [Open Quantum Assembly Language](https://arxiv.org/abs/1707.03429), 2017 and [OpenQASM 3](https://arxiv.org/abs/2104.14722), 2021 | A reference can exceed the declared allocation | Enforce register type, declaration and index range | [Language files](https://github.com/openqasm/openqasm) | REG001 |
| Mi, Deng and Szefer, [Device- and Locality-Specific Fingerprinting of Shared NISQ Quantum Computers](https://arxiv.org/abs/2202.12731), HASP 2021 | Noise can distinguish devices and regions | Classify idle tomography measurements | Unverified | Hardware only |
| Martina et al., [Learning the noise fingerprint of quantum devices](https://arxiv.org/abs/2109.11405), 2021 | Noise signatures can identify processors | Learn a classifier from time series of measured probabilities | [Yes](https://github.com/trianam/learningQuantumNoiseFingerprint) | Hardware only |

## Scope of the rules

EQ001 compares ideal actions with a supplied reference. A difference does not establish intent. RES001 checks the final probability of one. ENT001 uses the one-qubit reduced state of a pure trajectory. These are numerical checks for the all-zero input. They cannot test residual charge, higher energy levels or measurement noise.

XT001 looks for adjacent active edges in a schedule inferred from the input. IDLE001 measures gaps in that schedule and explicit delays. RED001 looks for identity subsequences. REG001 enforces the declared allocation. The thresholds, schedule and choice of identity windows are local review policies. None of the papers calibrates them for this tool.

## Related open tools

[MQT QCEC](https://github.com/munich-quantum-toolkit/qcec) provides several complementary equivalence engines. [Quantum Static Analyzer](https://github.com/qcase-lab/quantum-static-analyzer) inspects Qiskit programs and compilation context. [QShield](https://github.com/katepallewarprathmesh-sketch/QShield) offers circuit checks, policy and CI integrations. qasmguard targets local OpenQASM files in one Go executable. It combines small state-vector comparisons, a cleanup check and a small set of review rules. No provider account or calibration data is used.
