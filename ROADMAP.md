# Open questions

- Extend OpenQASM 3 to loops, runtime arithmetic, arrays and slices, subroutines, physical wire operands, pulse calibration and fractional gate powers.
- Compare general dynamic circuits as quantum instruments. Account for overwritten results, different initial and final layouts and added or removed ancillas. Four readout probes can only disprove equivalence.
- Improve localization for many simultaneous rewrites. Add more tests of incomplete wire searches on symmetric inputs.
- Study larger circuits with a second simulation method. The current state vector stops at 20 qubits.
- Validate idle and overlap thresholds on independently labeled schedules. The current checks infer unit-time layers from one file.
- Evaluate cleanup with caller-supplied output contracts and mixed-state entanglement tests. Keep output intent separate from measured state.
- Extend identity checks beyond 12 gates and two wires. Measure the effect on false alarms before changing the policy.

Physical reset leakage, readout crosstalk and device fingerprints require observations outside this offline tool. No hardware rule is enabled for them.
