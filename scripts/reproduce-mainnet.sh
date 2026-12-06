#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
bin="$(mktemp -t truthcheck-mainnet-XXXXXX)"
trap 'rm -f "$bin"' EXIT

printf 'Truthcheck source revision: '
git rev-parse HEAD
if [[ -n "$(git status --porcelain)" ]]; then
  printf 'Source includes local changes. Record the diff to reproduce this run.\n' >&2
fi
go version
python3 --version
go mod download
go mod verify
go build -trimpath -buildvcs=false -o "$bin" .
sha256sum -c docs/evidence/SHA256SUMS
python3 scripts/verify_flagship.py "$bin"
