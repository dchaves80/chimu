#!/usr/bin/env bash
# El motor del taller: compila si hace falta y corre. Lo lanza Chimu (taller.go); también sirve a mano para probar.
#   CHIMU_JME=3.10.0-stable taller/motor/motor.sh --shm /dev/shm/x --ancho 960 --alto 540 [--recursos DIR …] [--raiz DIR]
#       [--material M.j3md] [--param K=V …]
# CHIMU_JME: la versión de jME del juego. Cada versión se arma en su carpeta (target/jme-<versión>), con las librerías
# bajadas de Maven Central: el motor nunca compila nada en el proyecto del juego.
# Lo que dice el compilador va a la salida de error: la salida estándar es solo del protocolo (una línea JSON por evento).
set -euo pipefail
AQUI=$(cd "$(dirname "$0")" && pwd)
MISE="mise exec java@temurin-25.0.5.1+2.0.LTS maven@3.10.2 --"
DEF=3.10.0-stable
V=${CHIMU_JME:-$DEF}

armar() { # armar VERSIÓN: compila el motor contra esa versión de jME, si no está al día
    local d="$AQUI/target/jme-$1" sello
    sello="$d/.compilado"
    if [ ! -f "$sello" ] || [ -n "$(find "$AQUI/src" "$AQUI/pom.xml" -newer "$sello" -print -quit)" ]; then
        echo "motor: armando el motor para jME $1…" >&2
        (cd "$AQUI" && $MISE mvn -q -DskipTests -Djme.version="$1" package >&2) || return 1
        touch "$sello"
    fi
}

if ! armar "$V"; then
    [ "$V" = "$DEF" ] && exit 1
    echo "motor: no pude armarlo para jME $V; sigo con jME $DEF" >&2
    V=$DEF
    armar "$V"
fi
D="$AQUI/target/jme-$V"
exec $MISE java --enable-native-access=ALL-UNNAMED -cp "$D/classes:$D/lib/*" chimu.taller.Motor "$@"
