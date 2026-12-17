OPENQASM 3.0;
include "stdgates.inc";
qubit data;
qubit anc;
bit result;
h data;
cx data, anc;
result = measure data;
