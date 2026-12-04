#!/usr/bin/env bash
# Demo reproducible: el servicio de ejemplo tiene tres errores de presupuesto; la salida se compara con la esperada.
set -euo pipefail
bin="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
mkdir -p demo-out
echo "### deadlinebudget ./examples/service/"
set +e
"$bin" ./examples/service/ 2> demo-out/raw.txt
rc=$?
set -e
sed "s|$PWD/||" demo-out/raw.txt | tee demo-out/diagnostics.txt
echo "código de salida: $rc (3 = hay diagnósticos)"
[ "$rc" -eq 3 ]
diff -u examples/service/expected.txt demo-out/diagnostics.txt
echo
echo "### como herramienta de go vet"
set +e
go vet -vettool="$bin" ./examples/service/ 2> demo-out/vet.txt
vrc=$?
set -e
grep -c 'DB00' demo-out/vet.txt | xargs echo "diagnósticos vía go vet:"
[ "$vrc" -ne 0 ]
echo
echo "### salida JSON (primer hallazgo)"
"$bin" -json ./examples/service/ | sed -n 1,12p
echo
echo "demo OK"
