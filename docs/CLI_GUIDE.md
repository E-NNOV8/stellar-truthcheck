# Stellar TruthCheck Offline Verification Guide

Use `truthcheck --help` for verification options and `truthcheck prepare --help`
to wrap one original Stellar ETL operation. The [input workflow](WORKFLOW.md)
shows how to select and prepare that row. Verification requires trusted,
complete ledger-close metadata.

From the repository root after building `./truthcheck`:

```sh
ledger=docs/evidence/ledger-64558277-metadata.xdr.base64
claims=docs/evidence/stellar-etl-62e06b1-ledger-64558277-reproduction.json
network='Public Global Stellar Network ; September 2015'
control=afbf759fa9317cc7a8e28812c8b5b0245e9d31e55e9e9d8cb6a72e5eb832d57d
target=575f16436ec1d6eabfc8f66e2dec553e61b53ed85914b50736c842a0d567266b

./truthcheck --ledger-meta "$ledger" --etl-output "$claims" \
  --network-passphrase "$network" --transaction-hash "$control"

./truthcheck --ledger-meta "$ledger" --etl-output "$claims" \
  --network-passphrase "$network" --transaction-hash "$target" \
  --format sarif --out target.sarif

./truthcheck batch --ledger-meta "$ledger" --etl-output "$claims" \
  --network-passphrase "$network" --out batch.json
```

The control returns PASS / 0. The target returns FAIL / 2 because it reports
transfers for a failed transaction. Batch reports both verdicts and exits 2 if any
record fails, 3 if any record is UNKNOWN and none fail, or 0 if every record
passes. An explicitly empty movement list can match a failed transaction with
no committed transfers. Its report still sets `transaction_success` to `false`.

`--threshold` accepts an integer from 0 to 9223372036854775807 in stroops of
each movement's own asset (10,000,000 stroops per unit). Zero disables it.
A value of 151300000 includes the control's 15.1300000 USDC movement.
151300001 omits it from the display and records the number omitted. Truthcheck
compares all movements first and preserves the available evidence on FAIL
and UNKNOWN. The flag applies to single verification.

For JSONL, supply `--etl-format jsonl`, `--jsonl-tx-index` (one-based),
`--jsonl-op-index` (zero-based) and, for a failed claim, `--jsonl-tx-success=false`.
Each nonblank line must contain a supported movement object. Use a JSON
bundle to express an explicit empty claim.

Use `truthcheck provenance --help` for byte digests. The standalone command
records the ledger sequence supplied by the caller. During verification,
`--verify-provenance` checks that sequence against the decoded ledger and
checks both file digests. Obtain the expected manifest from a source you
trust. See [evidence and reproduction](EVIDENCE.md).
