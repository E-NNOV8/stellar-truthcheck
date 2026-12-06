package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	e2eMainnetPassphrase = "Public Global Stellar Network ; September 2015"
	e2eMainnetFailTx     = "575f16436ec1d6eabfc8f66e2dec553e61b53ed85914b50736c842a0d567266b"
	e2eMainnetPassTx     = "afbf759fa9317cc7a8e28812c8b5b0245e9d31e55e9e9d8cb6a72e5eb832d57d"
)

func buildCLIBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "truthcheck-e2e")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build truthcheck binary: %v\n%s", err, string(out))
	}
	return bin
}

func runCLIBinary(t *testing.T, bin string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run %s %v: %v (stderr=%s)", bin, args, err, stderr.String())
		}
	}
	return stdout.String(), code
}

func TestE2E_CLI_MainnetFormats(t *testing.T) {
	bin := buildCLIBinary(t)
	ledgerMeta := filepath.Join("docs", "evidence", "ledger-64558277-metadata.xdr.base64")
	etlBundle := filepath.Join("docs", "evidence", "stellar-etl-62e06b1-ledger-64558277-reproduction.json")

	// 1. Failing target transaction in JSON format -> exit 2
	out, code := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetFailTx,
		"--format", "json",
	)
	if code != 2 {
		t.Fatalf("expected exit 2 for failing target tx, got %d\n%s", code, out)
	}
	var report EvidenceReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("invalid json output: %v", err)
	}
	if report.Status != "FAIL" {
		t.Fatalf("expected FAIL status, got %q", report.Status)
	}

	// 2. Failing target transaction in Markdown format -> exit 2
	mdOut, mdCode := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetFailTx,
		"--format", "markdown",
	)
	if mdCode != 2 {
		t.Fatalf("expected exit 2 for markdown output, got %d", mdCode)
	}
	if !strings.Contains(mdOut, "# Stellar TruthCheck Verification Scorecard") || !strings.Contains(mdOut, "**Status**: FAIL") {
		t.Fatalf("unexpected markdown scorecard output:\n%s", mdOut)
	}

	// 3. Passing control transaction in SARIF format -> exit 0
	sarifOut, sarifCode := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetPassTx,
		"--format", "sarif",
	)
	if sarifCode != 0 {
		t.Fatalf("expected exit 0 for passing control tx SARIF, got %d\n%s", sarifCode, sarifOut)
	}
	var sarif map[string]interface{}
	if err := json.Unmarshal([]byte(sarifOut), &sarif); err != nil {
		t.Fatalf("invalid SARIF output: %v\n%s", err, sarifOut)
	}
	if sarif["version"] != "2.1.0" {
		t.Fatalf("expected SARIF 2.1.0, got %v", sarif["version"])
	}
}

func TestE2E_CLI_JSONLAdapter(t *testing.T) {
	bin := buildCLIBinary(t)
	ledgerMeta := filepath.Join("docs", "evidence", "ledger-64558277-metadata.xdr.base64")
	tmpDir := t.TempDir()

	validJSONL := filepath.Join(tmpDir, "control.jsonl")
	line := `{"amount":"15.1300000","asset_code":"USDC","asset_issuer":"GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN","asset_type":"credit_alphanum4","from":"GCNOWLX3ICSI5JVM4M443Y2WGOTJROVQLRWOEXGOJ6GM6J4CLNJ4IEQA","to":"CCDCTXGN7FPCGSPV4PEVNZODDNHUMDQ3SAKFHYW6TCCDK3JXSX4UVS3Y","type":"transfer"}` + "\n"
	if err := os.WriteFile(validJSONL, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	out, code := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", validJSONL,
		"--etl-format", "jsonl",
		"--jsonl-tx-index", "299",
		"--jsonl-op-index", "0",
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetPassTx,
	)
	if code != 0 {
		t.Fatalf("expected exit 0 for matching JSONL control transfer, got %d\n%s", code, out)
	}

	// Unsupported SAC event type in JSONL -> exit 3 (UNKNOWN)
	badTypeJSONL := filepath.Join(tmpDir, "bad_type.jsonl")
	badLine := `{"amount":"15.1300000","asset_code":"USDC","asset_issuer":"GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN","asset_type":"credit_alphanum4","from":"GCNOWLX3ICSI5JVM4M443Y2WGOTJROVQLRWOEXGOJ6GM6J4CLNJ4IEQA","to":"CCDCTXGN7FPCGSPV4PEVNZODDNHUMDQ3SAKFHYW6TCCDK3JXSX4UVS3Y","type":"unknown_event"}` + "\n"
	if err := os.WriteFile(badTypeJSONL, []byte(badLine), 0o644); err != nil {
		t.Fatal(err)
	}
	badOut, badCode := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", badTypeJSONL,
		"--etl-format", "jsonl",
		"--jsonl-tx-index", "299",
		"--jsonl-op-index", "0",
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetPassTx,
	)
	if badCode != 3 || !strings.Contains(badOut, "unsupported SAC event topic") {
		t.Fatalf("expected unsupported SAC event to yield UNKNOWN, got %d, %s", badCode, badOut)
	}
}

func TestE2E_CLI_ProvenanceSubcommandAndVerification(t *testing.T) {
	bin := buildCLIBinary(t)
	ledgerMeta := filepath.Join("docs", "evidence", "ledger-64558277-metadata.xdr.base64")
	etlBundle := filepath.Join("docs", "evidence", "stellar-etl-62e06b1-ledger-64558277-reproduction.json")
	tmpDir := t.TempDir()
	manifestPath := filepath.Join(tmpDir, "provenance.json")

	// Generate provenance manifest via subcommand
	out, code := runCLIBinary(t, bin, "provenance",
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--ledger-sequence", "64558277",
		"--out", manifestPath,
	)
	if code != 0 {
		t.Fatalf("expected exit 0 from provenance generation, got %d\n%s", code, out)
	}

	// Verify matching provenance manifest during verification run
	_, verifyCode := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetPassTx,
		"--verify-provenance", manifestPath,
	)
	if verifyCode != 0 {
		t.Fatalf("expected exit 0 when provenance manifest matches, got %d", verifyCode)
	}

	// Tamper with manifest and verify CLI catches mismatch with exit 2 (FAIL)
	tamperedPath := filepath.Join(tmpDir, "tampered.json")
	tampered := `{"ledger_sequence":64558277,"canonical_sha256":"0000","export_input_sha256":"0000"}`
	if err := os.WriteFile(tamperedPath, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	failOut, failCode := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetPassTx,
		"--verify-provenance", tamperedPath,
	)
	if failCode != 2 {
		t.Fatalf("expected exit 2 when provenance manifest is tampered, got %d\n%s", failCode, failOut)
	}
	if !strings.Contains(failOut, "evidence provenance mismatch") {
		t.Fatalf("expected provenance mismatch reason, got:\n%s", failOut)
	}
	// A byte-for-byte manifest pins the input representation even if JSON still decodes identically.
	raw, err := os.ReadFile(etlBundle)
	if err != nil {
		t.Fatal(err)
	}
	substituted := filepath.Join(tmpDir, "substituted.json")
	if err := os.WriteFile(substituted, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(tmpDir, "substitution-report.json")
	out, code = runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta, "--etl-output", substituted,
		"--network-passphrase", e2eMainnetPassphrase, "--transaction-hash", e2eMainnetPassTx,
		"--verify-provenance", manifestPath, "--out", reportPath)
	written, err := os.ReadFile(reportPath)
	if code != 2 || err != nil || string(written) != out || !strings.Contains(out, "export input sha256 mismatch") {
		t.Fatalf("substitution exit %d, output %s, report error %v", code, out, err)
	}

	// Output paths that alias evidence must preserve its bytes.
	out, code = runCLIBinary(t, bin, "batch",
		"--ledger-meta", ledgerMeta, "--etl-output", substituted,
		"--network-passphrase", e2eMainnetPassphrase, "--out", substituted)
	preserved, err := os.ReadFile(substituted)
	if code != 3 || err != nil || string(preserved) != string(append(raw, '\n')) || !strings.Contains(out, "overlaps") {
		t.Fatalf("colliding output exit %d, output %s, evidence read error %v", code, out, err)
	}

}

func TestE2E_CLI_BatchAndReportOutFile(t *testing.T) {
	bin := buildCLIBinary(t)
	ledgerMeta := filepath.Join("docs", "evidence", "ledger-64558277-metadata.xdr.base64")
	etlBundle := filepath.Join("docs", "evidence", "stellar-etl-62e06b1-ledger-64558277-reproduction.json")
	tmpDir := t.TempDir()

	// 1. Single verification with --out writes markdown scorecard to disk
	mdOutFile := filepath.Join(tmpDir, "scorecard.md")
	_, code := runCLIBinary(t, bin,
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--transaction-hash", e2eMainnetPassTx,
		"--format", "markdown",
		"--out", mdOutFile,
	)
	if code != 0 {
		t.Fatalf("expected exit 0 for control tx with --out, got %d", code)
	}
	mdBytes, err := os.ReadFile(mdOutFile)
	if err != nil {
		t.Fatalf("failed to read --out file: %v", err)
	}
	if !strings.Contains(string(mdBytes), "**Status**: PASS") {
		t.Fatalf("unexpected --out markdown content:\n%s", string(mdBytes))
	}

	// 2. Batch subcommand verifies both target (FAIL) and control (PASS) -> exit 2
	batchOutFile := filepath.Join(tmpDir, "batch.json")
	batchOut, batchCode := runCLIBinary(t, bin, "batch",
		"--ledger-meta", ledgerMeta,
		"--etl-output", etlBundle,
		"--network-passphrase", e2eMainnetPassphrase,
		"--out", batchOutFile,
	)
	if batchCode != 2 {
		t.Fatalf("expected exit 2 for mixed PASS+FAIL Mainnet bundle, got %d\n%s", batchCode, batchOut)
	}
	var parsed BatchBundleReport
	if err := json.Unmarshal([]byte(batchOut), &parsed); err != nil {
		t.Fatalf("invalid batch JSON: %v", err)
	}
	if parsed.Summary.Total != 2 || parsed.Summary.Passed != 1 || parsed.Summary.Failed != 1 {
		t.Fatalf("unexpected batch summary: %+v", parsed.Summary)
	}
	written, err := os.ReadFile(batchOutFile)
	if err != nil || string(written) != batchOut {
		t.Fatalf("batch report file differs from stdout: %v", err)
	}
	ledgerRaw, err := os.ReadFile(ledgerMeta)
	if err != nil {
		t.Fatal(err)
	}
	etlRaw, err := os.ReadFile(etlBundle)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"FAIL", "PASS"} {
		rep := parsed.Reports[i]
		if rep.Status != want || rep.LedgerEvidenceSHA256 != sha256Hex(ledgerRaw) ||
			rep.ETLEvidenceSHA256 != sha256Hex(etlRaw) || rep.LedgerEvidencePath == "" || rep.ETLEvidencePath == "" {
			t.Fatalf("batch member lacks the expected verdict or evidence reference: %+v", rep)
		}
	}
}
