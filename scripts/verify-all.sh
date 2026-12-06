#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

PASS="Public Global Stellar Network ; September 2015"
LEDGER="docs/evidence/ledger-64558277-metadata.xdr.base64"
BUNDLE="docs/evidence/stellar-etl-62e06b1-ledger-64558277-reproduction.json"
FAIL_TX="575f16436ec1d6eabfc8f66e2dec553e61b53ed85914b50736c842a0d567266b"
PASS_TX="afbf759fa9317cc7a8e28812c8b5b0245e9d31e55e9e9d8cb6a72e5eb832d57d"

echo "1/5 Running full Go test suite..."
go test ./...

BIN="$(mktemp -t truthcheck-verify-XXXXXX)"
PROV="$(mktemp -t truthcheck-prov-XXXXXX.json)"
trap 'rm -f "$BIN" "$PROV"' EXIT

echo "2/5 Building truthcheck binary..."
go build -trimpath -buildvcs=false -o "$BIN" .

sha256sum -c docs/evidence/SHA256SUMS
python3 scripts/verify_flagship.py "$BIN"

echo "3/5 Verifying Mainnet passing control transaction (expect exit 0)..."
"$BIN" \
  --ledger-meta "$LEDGER" \
  --etl-output "$BUNDLE" \
  --network-passphrase "$PASS" \
  --transaction-hash "$PASS_TX" \
  --format markdown >/dev/null

echo "4/5 Verifying Mainnet failing target transaction (expect exit 2)..."
set +e
"$BIN" \
  --ledger-meta "$LEDGER" \
  --etl-output "$BUNDLE" \
  --network-passphrase "$PASS" \
  --transaction-hash "$FAIL_TX" \
  --format sarif >/dev/null
RC=$?
set -e
if [ "$RC" -ne 2 ]; then
  echo "Expected exit code 2 for failing target tx, got $RC" >&2
  exit 1
fi

echo "5/5 Verifying provenance manifest roundtrip and batch bundle audit..."
"$BIN" provenance \
  --ledger-meta "$LEDGER" \
  --etl-output "$BUNDLE" \
  --ledger-sequence 64558277 \
  --out "$PROV" >/dev/null

"$BIN" provenance \
  --ledger-meta "$LEDGER" \
  --etl-output "$BUNDLE" \
  --ledger-sequence 64558277 \
  --verify "$PROV" >/dev/null

set +e
"$BIN" batch \
  --ledger-meta "$LEDGER" \
  --etl-output "$BUNDLE" \
  --network-passphrase "$PASS" >/dev/null
BRC=$?
set -e
if [ "$BRC" -ne 2 ]; then
  echo "Expected exit code 2 for mixed PASS+FAIL batch bundle, got $BRC" >&2
  exit 1
fi

echo "All Stellar Truthcheck verification checks passed."
