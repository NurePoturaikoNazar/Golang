#!/bin/sh
set -eu
URL="${1:?url}"; EXPECTED="${2:?sha256}"; OUT="${3:-models/yolo11n.onnx}"
mkdir -p "$(dirname "$OUT")"
TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT
curl -fL --retry 3 -o "$TMP" "$URL"
ACTUAL="$(sha256sum "$TMP" | cut -d' ' -f1)"
if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "SHA-256 не збігається: очікувалось $EXPECTED, отримано $ACTUAL" >&2
  exit 1
fi
mv "$TMP" "$OUT"; trap - EXIT
echo "модель збережено: $OUT"
