package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// EvidenceProvenance captures deterministic SHA-256 digests of the canonical
// ledger metadata and ETL export inputs used in an offline verification run.
type EvidenceProvenance struct {
	LedgerSequence    uint32 `json:"ledger_sequence"`
	CanonicalSHA256   string `json:"canonical_sha256"`
	ExportInputSHA256 string `json:"export_input_sha256"`
}

// ComputeEvidenceProvenance hashes the raw canonical and export byte slices.
func ComputeEvidenceProvenance(ledgerSeq uint32, canonicalBytes, exportBytes []byte) EvidenceProvenance {
	cSum := sha256.Sum256(canonicalBytes)
	eSum := sha256.Sum256(exportBytes)
	return EvidenceProvenance{
		LedgerSequence:    ledgerSeq,
		CanonicalSHA256:   hex.EncodeToString(cSum[:]),
		ExportInputSHA256: hex.EncodeToString(eSum[:]),
	}
}

// VerifyProvenanceMatch checks that recomputed digests match an expected provenance manifest.
func VerifyProvenanceMatch(expected, actual EvidenceProvenance) error {
	if expected.LedgerSequence != actual.LedgerSequence {
		return fmt.Errorf("ledger sequence mismatch: expected %d, got %d", expected.LedgerSequence, actual.LedgerSequence)
	}
	if expected.CanonicalSHA256 != actual.CanonicalSHA256 {
		return fmt.Errorf("canonical metadata sha256 mismatch: expected %s, got %s", expected.CanonicalSHA256, actual.CanonicalSHA256)
	}
	if expected.ExportInputSHA256 != actual.ExportInputSHA256 {
		return fmt.Errorf("export input sha256 mismatch: expected %s, got %s", expected.ExportInputSHA256, actual.ExportInputSHA256)
	}
	return nil
}

// MarshalManifestJSON serializes the provenance digest manifest as indented JSON.
func (p EvidenceProvenance) MarshalManifestJSON() ([]byte, error) {
	return json.MarshalIndent(p, "", "  ")
}

func decodeProvenanceManifest(raw []byte) (EvidenceProvenance, error) {
	var manifest EvidenceProvenance
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		return manifest, err
	}
	err := json.Unmarshal(raw, &manifest)
	return manifest, err
}

func attachEvidence(report *EvidenceReport, ledgerPath, etlPath string, prov EvidenceProvenance) {
	report.LedgerEvidencePath, _ = filepath.Abs(ledgerPath)
	report.ETLEvidencePath, _ = filepath.Abs(etlPath)
	report.LedgerEvidenceSHA256 = prov.CanonicalSHA256
	report.ETLEvidenceSHA256 = prov.ExportInputSHA256
}

// checkEvidenceDestinations catches accidental reuse of input paths or another output.
func checkEvidenceDestinations(inputs []string, outputs ...string) error {
	for _, output := range outputs {
		if output == "" {
			continue
		}
		absoluteOutput, err := filepath.Abs(output)
		if err != nil {
			return err
		}
		outputInfo, _ := os.Stat(output)
		for _, input := range inputs {
			if input == "" {
				continue
			}
			absoluteInput, err := filepath.Abs(input)
			if err != nil {
				return err
			}
			inputInfo, _ := os.Stat(input)
			if absoluteOutput == absoluteInput || (outputInfo != nil && inputInfo != nil && os.SameFile(outputInfo, inputInfo)) {
				return fmt.Errorf("output %q overlaps an evidence input or another output", output)
			}
		}
		inputs = append(inputs, output)
	}
	return nil
}
