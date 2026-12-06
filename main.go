package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

func run(args []string, stdout io.Writer) int {
	if len(args) > 0 && args[0] == "prepare" {
		return runPrepare(args[1:], stdout)
	}
	if len(args) > 0 && args[0] == "provenance" {
		return runProvenance(args[1:], stdout)
	}
	if len(args) > 0 && args[0] == "batch" {
		return runBatch(args[1:], stdout)
	}
	fs := flag.NewFlagSet("truthcheck", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ledgerPath := fs.String("ledger-meta", "", "path to base64 LedgerCloseMeta XDR")
	ledgerFormat := fs.String("ledger-format", "base64", "ledger encoding: base64, xdr, rpc, or galexie (zstd batch)")
	ledgerSequence := fs.Uint("ledger-sequence", 0, "required ledger sequence for rpc or galexie input")
	etlPath := fs.String("etl-output", "", "path to Stellar ETL operation output bundle JSON or JSONL movements file")
	etlFormat := fs.String("etl-format", "json", "ETL input format: json (bundle) or jsonl (newline-delimited movements)")
	jsonlTxSuccess := fs.Bool("jsonl-tx-success", true, "claimed transaction success when using --etl-format jsonl")
	jsonlTxIndex := fs.Uint("jsonl-tx-index", 0, "1-based transaction index in ledger when using --etl-format jsonl")
	jsonlOpIndex := fs.Int("jsonl-op-index", -1, "0-based operation index in transaction when using --etl-format jsonl")
	passphrase := fs.String("network-passphrase", "", "network identity used to derive Stellar transaction hashes")
	txHash := fs.String("transaction-hash", "", "transaction hash to verify")
	etlRevision := fs.String("etl-source-revision", "", "provenance label only; not used for verdict")
	threshold := fs.String("threshold", "0", "inclusive minimum in integer stroops for displaying matched movements on PASS (0 disables)")
	outputFormat := fs.String("format", "json", "output report format: json, markdown, or sarif")
	outPath := fs.String("out", "", "optional file path to write the rendered verification report")
	provenanceOut := fs.String("provenance-out", "", "optional file path to write SHA-256 evidence provenance manifest JSON")
	verifyProvenance := fs.String("verify-provenance", "", "optional path to an expected provenance manifest JSON to verify before reporting")
	verbose := fs.Bool("verbose", false, "log step-by-step transfer comparison details")
	fs.BoolVar(verbose, "v", false, "shorthand for -verbose")
	fs.Usage = func() {
		fmt.Fprintln(stdout, "Usage: truthcheck [options]\n       truthcheck prepare --help\n       truthcheck batch --help\n       truthcheck provenance --help\nOffline supported SAC transfer comparison. See docs/WORKFLOW.md for input sources and preparation.")
		fs.SetOutput(stdout)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return writeFormattedReport(stdout, unknown("invalid command options: "+err.Error()), *outputFormat)
	}
	if fs.NArg() != 0 {
		return writeFormattedReport(stdout, unknown("unexpected positional arguments; use --help"), *outputFormat)
	}
	formatNorm := strings.ToLower(strings.TrimSpace(*outputFormat))
	if formatNorm != "json" && formatNorm != "markdown" && formatNorm != "sarif" {
		return writeReport(stdout, unknown("unsupported --format "+*outputFormat+" (expected json, markdown, or sarif)"))
	}
	if err := checkEvidenceDestinations([]string{*ledgerPath, *etlPath, *verifyProvenance}, *outPath, *provenanceOut); err != nil {
		return writeFormattedReport(stdout, unknown(err.Error()), formatNorm)
	}
	emit := func(report EvidenceReport) int {
		return writeFormattedReportTo(stdout, *outPath, report, formatNorm)
	}
	minStroops, err := strconv.ParseInt(*threshold, 10, 64)
	if err != nil || minStroops < 0 || strings.Trim(*threshold, "0123456789") != "" {
		return emit(unknown("--threshold must be a nonnegative decimal integer in stroops within signed 64-bit range"))
	}
	if *ledgerPath == "" || *etlPath == "" || *txHash == "" || *passphrase == "" {
		return emit(unknown("required evidence or identity input missing; provide --ledger-meta, --etl-output, --network-passphrase, and --transaction-hash"))
	}
	if len(*txHash) != 64 {
		return emit(unknown("transaction hash must be 64 hexadecimal characters"))
	}
	if _, err := hex.DecodeString(*txHash); err != nil {
		return emit(unknown("transaction hash is not hexadecimal"))
	}
	ledgerRaw, err := os.ReadFile(*ledgerPath)
	if err != nil {
		return emit(unknown("read canonical ledger evidence: " + err.Error()))
	}
	etlRaw, err := os.ReadFile(*etlPath)
	if err != nil {
		return emit(unknown("read ETL evidence: " + err.Error()))
	}
	lcm, err := readLedgerInput(*ledgerPath, ledgerRaw, *ledgerFormat, *ledgerSequence, *passphrase)
	if err != nil {
		return emit(unknown(err.Error()))
	}
	var bundle ETLBundle
	switch strings.ToLower(strings.TrimSpace(*etlFormat)) {
	case "json":
		bundle, err = decodeETL(*etlPath, etlRaw)
		if err != nil {
			return emit(unknown(err.Error()))
		}
		if bundle.Target == nil && bundle.Control == nil {
			return emit(unknown("ETL bundle has no target or control record; for an original Stellar ETL operation object, use truthcheck prepare --help"))
		}
	case "jsonl":
		if *jsonlTxIndex == 0 || uint64(*jsonlTxIndex) > math.MaxUint32 || *jsonlOpIndex < 0 || *jsonlOpIndex > math.MaxInt32 {
			return emit(unknown("JSONL requires explicit transaction and operation indexes in range"))
		}
		movements, parseErr := ParseJSONLMovements(string(etlRaw))
		if parseErr != nil {
			return emit(unknown("decode JSONL movements: " + parseErr.Error()))
		}
		if len(movements) == 0 {
			return emit(unknown("JSONL input contains no movement records; use a JSON bundle for an explicit empty claim"))
		}
		for i := range movements {
			if movements[i].Type != "" {
				normType, typeErr := ClassifySacEventType(movements[i].Type)
				if typeErr != nil {
					return emit(unknown(fmt.Sprintf("jsonl movement %d: %v", i+1, typeErr)))
				}
				movements[i].Type = normType
			}
		}
		txSuccess := *jsonlTxSuccess
		rec := &ETLRecord{
			TransactionHash:       strings.ToLower(*txHash),
			TransactionIndex:      uint32(*jsonlTxIndex),
			OperationIndex:        int32(*jsonlOpIndex),
			OperationType:         "OperationTypeInvokeHostFunction",
			TransactionSuccessful: &txSuccess,
		}
		rec.OperationOutput.TypeString = "invoke_host_function"
		rec.OperationOutput.Details.AssetBalanceChanges = &movements
		bundle = ETLBundle{
			LedgerSequence: lcm.LedgerSequence(),
			Target:         rec,
		}
	default:
		return emit(unknown("unsupported --etl-format " + *etlFormat + " (expected json or jsonl)"))
	}
	prov := ComputeEvidenceProvenance(uint32(lcm.LedgerSequence()), ledgerRaw, etlRaw)
	if *verifyProvenance != "" {
		expectedRaw, readErr := os.ReadFile(*verifyProvenance)
		if readErr != nil {
			return emit(unknown("read provenance manifest: " + readErr.Error()))
		}
		var expected EvidenceProvenance
		if expected, err = decodeProvenanceManifest(expectedRaw); err != nil {
			return emit(unknown("decode provenance manifest: " + err.Error()))
		}
		if matchErr := VerifyProvenanceMatch(expected, prov); matchErr != nil {
			report := EvidenceReport{Status: "FAIL", Reason: "evidence provenance mismatch: " + matchErr.Error(), LedgerSequence: prov.LedgerSequence}
			attachEvidence(&report, *ledgerPath, *etlPath, prov)
			return emit(report)
		}
	}
	if *provenanceOut != "" {
		manifestBytes, mErr := prov.MarshalManifestJSON()
		if mErr != nil {
			return emit(unknown("encode provenance manifest: " + mErr.Error()))
		}
		if wErr := os.WriteFile(*provenanceOut, append(manifestBytes, '\n'), 0o644); wErr != nil {
			return emit(unknown("write provenance manifest: " + wErr.Error()))
		}
	}
	report := verify(lcm, bundle, strings.ToLower(*txHash), *passphrase)
	if minStroops > 0 && report.IsPass() {
		report.MinimumMovementStroops = strconv.FormatInt(minStroops, 10)
		fullCount := len(report.CanonicalMovements)
		report.CanonicalMovements = FilterMovementsByMinAmount(report.CanonicalMovements, minStroops)
		report.ExportMovements = FilterMovementsByMinAmount(report.ExportMovements, minStroops)
		report.OmittedMovements = fullCount - len(report.CanonicalMovements)
	}
	if *verbose {
		fmt.Fprintf(os.Stderr, "[verbose] Verification complete: status=%s canonical=%d etl=%d\n", report.Status, len(report.CanonicalMovements), len(report.ExportMovements))
	}
	attachEvidence(&report, *ledgerPath, *etlPath, prov)
	report.ETLSourceRevision = *etlRevision
	return emit(report)
}

type BatchBundleReport struct {
	LedgerSequence uint32                   `json:"ledger_sequence"`
	Summary        BatchVerificationSummary `json:"summary"`
	Reports        []EvidenceReport         `json:"reports"`
}

func runBatch(args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("truthcheck batch", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ledgerPath := fs.String("ledger-meta", "", "path to canonical LedgerCloseMeta XDR")
	ledgerFormat := fs.String("ledger-format", "base64", "ledger encoding: base64, xdr, rpc, or galexie")
	ledgerSequence := fs.Uint("ledger-sequence", 0, "required ledger sequence for rpc or galexie input")
	etlPath := fs.String("etl-output", "", "path to ETL bundle JSON containing target and/or control records")
	passphrase := fs.String("network-passphrase", "", "network identity passphrase")
	outPath := fs.String("out", "", "optional path to write batch JSON report")
	fs.Usage = func() {
		fmt.Fprintln(stdout, "Usage: truthcheck batch --ledger-meta <path> --etl-output <bundle.json> --network-passphrase <pass> [--out <report.json>]")
		fs.SetOutput(stdout)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return writeReport(stdout, unknown("invalid batch options: "+err.Error()))
	}
	if fs.NArg() != 0 {
		return writeReport(stdout, unknown("unexpected batch positional arguments; use batch --help"))
	}
	if err := checkEvidenceDestinations([]string{*ledgerPath, *etlPath}, *outPath); err != nil {
		return writeReport(stdout, unknown(err.Error()))
	}
	if *ledgerPath == "" || *etlPath == "" || *passphrase == "" {
		return writeReport(stdout, unknown("batch requires --ledger-meta, --etl-output, and --network-passphrase"))
	}
	ledgerRaw, err := os.ReadFile(*ledgerPath)
	if err != nil {
		return writeReport(stdout, unknown("read canonical ledger evidence: "+err.Error()))
	}
	etlRaw, err := os.ReadFile(*etlPath)
	if err != nil {
		return writeReport(stdout, unknown("read ETL evidence: "+err.Error()))
	}
	lcm, err := readLedgerInput(*ledgerPath, ledgerRaw, *ledgerFormat, *ledgerSequence, *passphrase)
	if err != nil {
		return writeReport(stdout, unknown(err.Error()))
	}
	bundle, err := decodeETL(*etlPath, etlRaw)
	if err != nil {
		return writeReport(stdout, unknown(err.Error()))
	}
	var records []*ETLRecord
	if bundle.Target != nil {
		records = append(records, bundle.Target)
	}
	if bundle.Control != nil {
		records = append(records, bundle.Control)
	}
	if len(records) == 0 {
		return writeReport(stdout, unknown("ETL bundle contains no target or control records"))
	}
	batchRep := BatchBundleReport{
		LedgerSequence: uint32(lcm.LedgerSequence()),
		Summary:        BatchVerificationSummary{Total: len(records)},
	}
	prov := ComputeEvidenceProvenance(lcm.LedgerSequence(), ledgerRaw, etlRaw)
	for _, rec := range records {
		rep := verify(lcm, bundle, strings.ToLower(rec.TransactionHash), *passphrase)
		attachEvidence(&rep, *ledgerPath, *etlPath, prov)
		switch rep.Status {
		case "PASS":
			batchRep.Summary.Passed++
		case "FAIL":
			batchRep.Summary.Failed++
		default:
			batchRep.Summary.Unknown++
		}
		batchRep.Reports = append(batchRep.Reports, rep)
	}
	encoded, err := json.MarshalIndent(batchRep, "", "  ")
	if err != nil {
		return 1
	}
	encoded = append(encoded, '\n')
	if *outPath != "" {
		if err := os.WriteFile(*outPath, encoded, 0o644); err != nil {
			return writeReport(stdout, unknown("write batch report: "+err.Error()))
		}
	}
	if _, err := stdout.Write(encoded); err != nil {
		return 1
	}
	if batchRep.Summary.Failed > 0 {
		return 2
	}
	if batchRep.Summary.Unknown > 0 {
		return 3
	}
	return 0
}

func writeFormattedReportTo(w io.Writer, outPath string, report EvidenceReport, format string) int {
	var rendered []byte
	switch format {
	case "markdown":
		rendered = []byte(report.FormatMarkdownScorecard())
	case "sarif":
		sarifBytes, err := report.FormatSARIF()
		if err != nil {
			return 1
		}
		rendered = append(sarifBytes, '\n')
	default:
		jsonBytes, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return 1
		}
		rendered = append(jsonBytes, '\n')
	}
	if outPath != "" {
		if err := os.WriteFile(outPath, rendered, 0o644); err != nil {
			return writeFormattedReport(w, unknown("write verification report: "+err.Error()), format)
		}
	}
	if _, err := w.Write(rendered); err != nil {
		return 1
	}
	return statusExitCode(report.Status)
}

func runProvenance(args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("truthcheck provenance", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ledgerPath := fs.String("ledger-meta", "", "path to canonical ledger metadata evidence")
	etlPath := fs.String("etl-output", "", "path to ETL export evidence")
	ledgerSequence := fs.Uint("ledger-sequence", 0, "ledger sequence recorded in the provenance manifest")
	verifyPath := fs.String("verify", "", "optional existing provenance manifest JSON to verify against")
	outPath := fs.String("out", "", "optional path to write the provenance manifest JSON")
	fs.Usage = func() {
		fmt.Fprintln(stdout, "Usage: truthcheck provenance --ledger-meta <path> --etl-output <path> --ledger-sequence <seq> [--verify <manifest.json>] [--out <manifest.json>]")
		fs.SetOutput(stdout)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return writeReport(stdout, unknown("invalid provenance options: "+err.Error()))
	}
	if fs.NArg() != 0 {
		return writeReport(stdout, unknown("unexpected provenance positional arguments; use provenance --help"))
	}
	if uint64(*ledgerSequence) > math.MaxUint32 {
		return writeReport(stdout, unknown("ledger sequence exceeds uint32"))
	}
	if err := checkEvidenceDestinations([]string{*ledgerPath, *etlPath, *verifyPath}, *outPath); err != nil {
		return writeReport(stdout, unknown(err.Error()))
	}
	if *ledgerPath == "" || *etlPath == "" || *ledgerSequence == 0 {
		return writeReport(stdout, unknown("provenance requires --ledger-meta, --etl-output, and --ledger-sequence"))
	}
	ledgerRaw, err := os.ReadFile(*ledgerPath)
	if err != nil {
		return writeReport(stdout, unknown("read canonical ledger evidence: "+err.Error()))
	}
	etlRaw, err := os.ReadFile(*etlPath)
	if err != nil {
		return writeReport(stdout, unknown("read ETL evidence: "+err.Error()))
	}
	prov := ComputeEvidenceProvenance(uint32(*ledgerSequence), ledgerRaw, etlRaw)
	if *verifyPath != "" {
		expectedRaw, err := os.ReadFile(*verifyPath)
		if err != nil {
			return writeReport(stdout, unknown("read provenance manifest: "+err.Error()))
		}
		expected, err := decodeProvenanceManifest(expectedRaw)
		if err != nil {
			return writeReport(stdout, unknown("decode provenance manifest: "+err.Error()))
		}
		if err := VerifyProvenanceMatch(expected, prov); err != nil {
			return writeReport(stdout, EvidenceReport{
				Status:               "FAIL",
				Reason:               "provenance verification failed: " + err.Error(),
				LedgerSequence:       prov.LedgerSequence,
				LedgerEvidenceSHA256: prov.CanonicalSHA256,
				ETLEvidenceSHA256:    prov.ExportInputSHA256,
			})
		}
	}
	manifestBytes, err := prov.MarshalManifestJSON()
	if err != nil {
		return writeReport(stdout, unknown("encode provenance manifest: "+err.Error()))
	}
	if *outPath != "" {
		if err := os.WriteFile(*outPath, append(manifestBytes, '\n'), 0o644); err != nil {
			return writeReport(stdout, unknown("write provenance manifest: "+err.Error()))
		}
	}
	if _, err := stdout.Write(append(manifestBytes, '\n')); err != nil {
		return 1
	}
	return 0
}

func writeFormattedReport(w io.Writer, report EvidenceReport, format string) int {
	switch format {
	case "markdown":
		if _, err := io.WriteString(w, report.FormatMarkdownScorecard()); err != nil {
			return 1
		}
		return statusExitCode(report.Status)
	case "sarif":
		sarifBytes, err := report.FormatSARIF()
		if err != nil {
			return 1
		}
		if _, err := w.Write(append(sarifBytes, '\n')); err != nil {
			return 1
		}
		return statusExitCode(report.Status)
	default:
		return writeReport(w, report)
	}
}

func statusExitCode(status string) int {
	switch status {
	case "PASS":
		return 0
	case "FAIL":
		return 2
	default:
		return 3
	}
}

func writeReport(w io.Writer, report EvidenceReport) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return 1
	}
	return statusExitCode(report.Status)
}

func main() { os.Exit(run(os.Args[1:], os.Stdout)) }
