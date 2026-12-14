#!/usr/bin/env bash
# El motor del taller: compila si hace falta y corre. Lo lanza Chimu (taller.go); también sirve a mano para probar.
#   taller/motor/motor.sh --shm /dev/shm/x --ancho 960 --alto 540 [--recursos DIR …] [--material M.j3md] [--param K=V …]
# Lo que dice el compilador va a la salida de error: la salida estándar es solo del protocolo (una línea JSON por evento).
set -euo pipefail
AQUI=$(cd "$(dirname "$0")" && pwd)
MISE="mise exec java@temurin-25.0.5.1+2.0.LTS maven@3.10.2 --"
sello="$AQUI/target/.compilado"
if [ ! -f "$sello" ] || [ -n "$(find "$AQUI/src" "$AQUI/pom.xml" -newer "$sello" -print -quit)" ]; then
    echo "motor: compilando…" >&2
    (cd "$AQUI" && $MISE mvn -q -DskipTests package >&2)
    touch "$sello"
fi
exec $MISE java --enable-native-access=ALL-UNNAMED -cp "$AQUI/target/classes:$AQUI/target/lib/*" chimu.taller.Motor "$@"
