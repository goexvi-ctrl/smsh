#!/usr/bin/env smsh
# Demo: a typical POSIX-ish maintenance script, run entirely on builtins.
set -eu

WORKDIR=${1:?usage: demo.sh workdir}
LOGFILE="$WORKDIR/build.log"

log() {
    echo "[$(date +%H:%M:%S)] $*" >> "$LOGFILE"
}

die() {
    echo "error: $*" >&2
    exit 1
}

setup() {
    rm -rf "$WORKDIR"
    mkdir -p "$WORKDIR/src" "$WORKDIR/dist"
    : > "$LOGFILE"
    log "workspace created"
}

generate_sources() {
    i=1
    while [ "$i" -le 5 ]; do
        {
            echo "// module $i"
            seq $((i * 10)) $((i * 10 + i))
        } > "$WORKDIR/src/mod$i.txt"
        i=$((i + 1))
    done
    log "generated $(ls "$WORKDIR/src" | wc -l | tr -d ' ') source files"
}

build() {
    total=0
    for f in "$WORKDIR"/src/*.txt; do
        base=$(basename "$f" .txt)
        lines=$(grep -cv '^//' "$f")
        total=$((total + lines))
        cp "$f" "$WORKDIR/dist/$base.out"
        log "built $base ($lines lines)"
    done
    echo "$total" > "$WORKDIR/dist/total"
}

verify() {
    read -r total < "$WORKDIR/dist/total"
    expect=$((2 + 3 + 4 + 5 + 6))  # each module has i+1 numbered lines
    case "$total" in
        ''|*[!0-9]*) die "total is not a number: '$total'" ;;
    esac
    [ "$total" -eq "$expect" ] || die "expected $expect lines, got $total"
    echo "verify: OK ($total lines across $(ls "$WORKDIR/dist" | grep -c '\.out$') modules)"
}

setup
generate_sources
build
verify
echo "--- log tail ---"
tail -n 3 "$LOGFILE" | cut -d ] -f 2-
echo "done."
