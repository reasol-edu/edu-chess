#!/bin/bash
# Prepara en dist/ los paquetes que se descargan: scripts/package.sh <versión> [windows|linux|macos…]
# Se usa igual aquí (make dist) y en GitHub Actions. El de macOS sirve para los dos procesadores y necesita un Mac (lipo).
set -euo pipefail
cd "$(dirname "$0")/.."
V=${1:?falta la versión}; shift
[ $# -gt 0 ] || { set -- windows linux; [ "$(uname)" != Darwin ] || set -- windows linux macos; }
OUT=$PWD/dist; mkdir -p "$OUT"
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT

compile() { # sistema procesador archivo
  CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w -X main.version=$V" -o "$3" ./cmd/edu-chess
}
folder() { # nombre del paquete, instrucciones
  D=$TMP/$1; mkdir -p "$D"
  cp LICENSE NOTICE.md "$D/"
  sed "s/@VERSION@/$V/" "packaging/$2" > "$D/LEEME.txt"
}
for os; do
  case $os in
    windows)
      folder "edu-chess-$V-windows" windows.txt
      compile windows amd64 "$D/edu-chess.exe"
      # El Bloc de notas antiguo necesita saltos de línea de Windows
      sed 's/$/\r/' "$D/LEEME.txt" > "$D/x" && mv "$D/x" "$D/LEEME.txt"
      rm -f "$OUT/$(basename "$D").zip"; (cd "$TMP" && zip -qr "$OUT/$(basename "$D").zip" "$(basename "$D")") ;;
    linux)
      for arch in amd64 arm64; do
        folder "edu-chess-$V-linux-$arch" linux.txt
        compile linux $arch "$D/edu-chess"
        cp packaging/edu-chess.service "$D/"
        tar -C "$TMP" -czf "$OUT/$(basename "$D").tar.gz" "$(basename "$D")"
      done ;;
    macos)
      folder "edu-chess-$V-macos" macos.txt
      compile darwin amd64 "$TMP/intel"; compile darwin arm64 "$TMP/apple"
      lipo -create -output "$D/edu-chess" "$TMP/intel" "$TMP/apple"
      codesign --force --sign - "$D/edu-chess" # firma local: sin ella, los Mac con Apple Silicon no lo abren
      rm -f "$OUT/$(basename "$D").zip"; (cd "$TMP" && zip -qr "$OUT/$(basename "$D").zip" "$(basename "$D")") ;;
    *) echo "no sé hacer el paquete de $os" >&2; exit 1 ;;
  esac
done
ls -l "$OUT"
