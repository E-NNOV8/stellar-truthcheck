#!/usr/bin/env bash
set -euo pipefail

echo "Running Stellar TruthCheck full verification suite..."
go test -v ./...
echo "All canonical vs ETL parity and provenance checks passed."
