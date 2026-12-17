# QASMBench inputs

These are all 43 source files in [small at 357b942](https://github.com/pnnl/QASMBench/tree/357b942396d5c2b7cbc1c229c585a6ef5ccaebac/small) whose names end in `.qasm` and do not end in `_transpiled.qasm`. Their bytes match the upstream Git blobs. See the [license](LICENSE) and [QASMBench paper](https://doi.org/10.1145/3550488).

Four original files read undeclared registers in the last measurement block. The first bad references are in hhl_n10 (line 186801), vqe_uccsd_n4 (225), vqe_uccsd_n6 (2286) and vqe_uccsd_n8 (10813). Keep them intact as parser regression tests.

The compiled directory holds all 38 matching `_transpiled.qasm` files for valid inputs at that revision. Their original subdirectories are omitted. The compiled files use the same license. The pair study keeps their numerical differences separate from the labeled edits.
