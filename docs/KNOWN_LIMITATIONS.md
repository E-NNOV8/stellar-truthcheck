# Known limitations

Truthcheck verifies selected SAC movement claims against caller-supplied ledger metadata.

## Supported today

- `LedgerCloseMeta` versions 1 and 2.
- `TransactionMeta` version 4.
- The preserved Stellar ETL invoke-host-function operation-output shape.
- Stellar Asset Contract `transfer`, `mint`, `burn`, and `clawback` events in the implemented topic and data shapes. The preserved Mainnet proof covers transfers. The other event types have fixture-based tests.
- Native, credit-alphanum4, and credit-alphanum12 identities where supported by the event parser.
- Positive exact integer stroop amounts within the current signed-64-bit comparison range.

## Not supported or not established

- Actual Hubble/BigQuery production rows; the exact historical Hubble row is unavailable.
- General operation/effect coverage, classic operations, arbitrary contract events, and other SAC event shapes.
- Other ETL schemas, indexers, or arbitrary cross-indexer compatibility.
- Metadata versions/events outside the supported shapes. Unsupported or incomplete evidence must produce UNKNOWN or an explicit error, not PASS.
- Cryptographic authentication of apply-metadata bytes against Stellar consensus, SCP-quorum verification, or independent Core re-execution.
- Automatic ledger retrieval, Hubble/BigQuery access, network querying, or production pipeline integration.
- Operator adoption or recurring demand validation.

The caller must supply complete ledger-close metadata from a trusted source. The ledger header commits the transaction set and results but not the apply-metadata event bytes directly. The AWS and OnFinality copies matched byte-for-byte for the preserved ledger, but may share upstream data or infrastructure.

A matching provenance manifest establishes file-byte equality. Obtain the expected
manifest independently of the files being checked. A manifest created from
substituted files can match those files. If apply events and the corresponding
ETL claims are both removed consistently, the verifier cannot infer the omitted
events from the header alone.

Batch accepts one ledger and up to two records with distinct transaction hashes.
The JSONL adapter accepts the documented movement shape with caller-supplied
transaction and operation context. SARIF files contain a ledger result and its
evidence digests. GitHub code-scanning ingestion has not been demonstrated.
