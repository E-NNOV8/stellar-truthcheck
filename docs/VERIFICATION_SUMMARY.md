# Stellar TruthCheck — Offline Verification Summary

## Reproducible Verification

Run the complete canonical-vs-ETL test suite and provenance checks in one command:

```bash
./scripts/verify-all.sh
```

Use `./scripts/reproduce-mainnet.sh` for the shorter Mainnet proof. See [flagship evidence](EVIDENCE.md) for tool versions, input sources, and hosted runs.

## Implemented Capabilities on `HEAD`
- Offline `LedgerCloseMeta` XDR parsing (base64, raw XDR, RPC JSON, Galexie zstd).
- Strict `PASS` (exit 0), `FAIL` (exit 2), and `UNKNOWN` (exit 3) failure semantics.
- Canonical `TransactionMeta` v4 SAC event extraction and comparison for `transfer`, `mint`, `burn`, and `clawback` (verified against each asset's deterministic Stellar Asset Contract ID).
- Independent JSONL indexer movement adapter (`--etl-format jsonl`), multi-transaction batch bundle CLI (`truthcheck batch`), SHA-256 provenance CLI (`truthcheck provenance` / `--verify-provenance`), `--out <file>`, Markdown scorecards, and OASIS SARIF v2.1.0 CI exports.

## Honest Scope & Limitations
- Verifies consistency against caller-supplied `LedgerCloseMeta` and ETL movement bundles; does not independently re-execute Stellar Core or authenticate SCP quorum signatures.
- Historical Mainnet ledger `64,558,277` discrepancy is reproduced from the pinned Stellar ETL transformer source rather than a live Hubble production dump.
