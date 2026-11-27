# Stellar TruthCheck — Offline Verification Summary

## Reproducible Verification

Run the complete canonical-vs-ETL test suite and provenance checks in one command:

```bash
./scripts/reproduce-mainnet.sh
```

## Implemented Capabilities on `HEAD`
- Offline `LedgerCloseMeta` XDR parsing (base64, raw XDR, RPC JSON, Galexie zstd).
- Strict `PASS` (exit 0), `FAIL` (exit 2), and `UNKNOWN` (exit 3) failure semantics.
- Supported SAC event classification (`transfer`, `mint`, `burn`, `clawback`), memo validation, asset issuer validation, and min-amount/asset-code filtering.
- Independent JSONL indexer movement adapter (`ParseJSONLMovements`), multi-transaction batch aggregation (`VerifyTransferBatch`), SHA-256 provenance digests (`ComputeEvidenceProvenance`), Markdown scorecards, and OASIS SARIF v2.1.0 CI exports.

## Honest Scope & Limitations
- Verifies consistency against caller-supplied `LedgerCloseMeta` and ETL movement bundles; does not independently re-execute Stellar Core or authenticate SCP quorum signatures.
- Historical Mainnet ledger `64,558,277` discrepancy is reproduced from the pinned Stellar ETL transformer source rather than a live Hubble production dump.
