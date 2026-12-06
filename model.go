package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

const sdkVersion = "github.com/stellar/go-stellar-sdk v0.8.0"

type ExportMovement struct {
	Amount      string `json:"amount"`
	AssetCode   string `json:"asset_code"`
	AssetIssuer string `json:"asset_issuer"`
	AssetType   string `json:"asset_type"`
	From        string `json:"from"`
	To          string `json:"to"`
	Type        string `json:"type"`
}

type OperationOutput struct {
	TypeString string `json:"type_string"`
	Details    struct {
		AssetBalanceChanges *[]ExportMovement `json:"asset_balance_changes"`
	} `json:"details"`
}

type ETLRecord struct {
	TransactionHash       string          `json:"transaction_hash"`
	TransactionIndex      uint32          `json:"transaction_index"`
	OperationIndex        int32           `json:"operation_index"`
	OperationType         string          `json:"operation_type"`
	TransactionSuccessful *bool           `json:"transaction_successful"`
	FeeChargedStroops     string          `json:"fee_charged_stroops"`
	OperationOutput       OperationOutput `json:"stellar_etl_operation_output"`
}

func (r *ETLRecord) UnmarshalJSON(raw []byte) error {
	type record ETLRecord
	input := struct {
		*record
		OperationIndex *int32 `json:"operation_index"`
	}{record: (*record)(r)}
	if err := json.Unmarshal(raw, &input); err != nil {
		return err
	}
	// Operation zero is valid, so an omitted or null index needs its own value.
	r.OperationIndex = -1
	if input.OperationIndex != nil {
		r.OperationIndex = *input.OperationIndex
	}
	return nil
}

type ETLBundle struct {
	LedgerSequence uint32     `json:"ledger_sequence"`
	Target         *ETLRecord `json:"target"`
	Control        *ETLRecord `json:"control"`
}

type movementKey struct {
	eventType string
	assetType string
	assetCode string
	issuer    string
	from      string
	to        string
	stroops   int64
}

type EvidenceReport struct {
	Status                 string           `json:"status"`
	Reason                 string           `json:"reason"`
	NetworkPassphrase      string           `json:"network_passphrase,omitempty"`
	LedgerSequence         uint32           `json:"ledger_sequence,omitempty"`
	LedgerHash             string           `json:"ledger_hash,omitempty"`
	TransactionHash        string           `json:"transaction_hash,omitempty"`
	TransactionIndex       uint32           `json:"transaction_index,omitempty"`
	OperationIndex         int32            `json:"operation_index,omitempty"`
	TransactionSuccess     *bool            `json:"transaction_success,omitempty"`
	TransactionResult      string           `json:"transaction_result,omitempty"`
	FeeChargedStroops      string           `json:"fee_charged_stroops,omitempty"`
	CanonicalMovements     []ExportMovement `json:"canonical_committed_transfers,omitempty"`
	ExportMovements        []ExportMovement `json:"etl_asset_balance_changes,omitempty"`
	LedgerEvidencePath     string           `json:"ledger_evidence_path,omitempty"`
	LedgerEvidenceSHA256   string           `json:"ledger_evidence_sha256,omitempty"`
	ETLEvidencePath        string           `json:"etl_evidence_path,omitempty"`
	ETLEvidenceSHA256      string           `json:"etl_evidence_sha256,omitempty"`
	ETLSourceRevision      string           `json:"etl_source_revision,omitempty"`
	MinimumMovementStroops string           `json:"minimum_display_movement_stroops,omitempty"`
	OmittedMovements       int              `json:"omitted_matching_movements,omitempty"`
	SDK                    string           `json:"sdk,omitempty"`
}

func unknown(reason string) EvidenceReport { return EvidenceReport{Status: "UNKNOWN", Reason: reason} }

// ToJSON serializes the EvidenceReport to indented JSON.
func (r EvidenceReport) ToJSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// IsPass returns true if the verification status is PASS.
func (r EvidenceReport) IsPass() bool {
	return r.Status == "PASS"
}

// IsFail returns true if the verification status is FAIL.
func (r EvidenceReport) IsFail() bool {
	return r.Status == "FAIL"
}

// FormatMarkdownScorecard formats the verification report into a markdown summary scorecard.
func (r EvidenceReport) FormatMarkdownScorecard() string {
	var sb strings.Builder
	sb.WriteString("# Stellar TruthCheck Verification Scorecard\n\n")
	sb.WriteString(fmt.Sprintf("- **Status**: %s\n", r.Status))
	if r.Reason != "" {
		sb.WriteString(fmt.Sprintf("- **Reason**: %s\n", r.Reason))
	}
	sb.WriteString(fmt.Sprintf("- **Ledger Sequence**: %d\n", r.LedgerSequence))
	if r.TransactionSuccess != nil {
		fmt.Fprintf(&sb, "- Canonical transaction succeeded: %t\n", *r.TransactionSuccess)
	}
	sb.WriteString(fmt.Sprintf("- **Canonical Transfers**: %d\n", len(r.CanonicalMovements)))
	sb.WriteString(fmt.Sprintf("- **ETL Balance Changes**: %d\n", len(r.ExportMovements)))
	if r.MinimumMovementStroops != "" {
		fmt.Fprintf(&sb, "- Display minimum: %s stroops per movement (inclusive). Matching movements omitted: %d.\n",
			r.MinimumMovementStroops, r.OmittedMovements)
	}
	return sb.String()
}

// FormatSARIF exports the verification result as a SARIF v2.1.0 compliant JSON report.
func (r EvidenceReport) FormatSARIF() ([]byte, error) {
	level := "note"
	if r.Status == "FAIL" {
		level = "error"
	} else if r.Status == "UNKNOWN" {
		level = "warning"
	}

	ruleID := "truthcheck/ledger-parity"
	message := fmt.Sprintf("Stellar TruthCheck %s: %s", r.Status, r.Reason)
	if r.Reason == "" {
		message = fmt.Sprintf("Stellar TruthCheck %s for ledger %d", r.Status, r.LedgerSequence)
	}

	properties := map[string]interface{}{
		"status":                        r.Status,
		"ledgerSequence":                r.LedgerSequence,
		"transactionHash":               r.TransactionHash,
		"ledgerEvidenceSHA256":          r.LedgerEvidenceSHA256,
		"etlEvidenceSHA256":             r.ETLEvidenceSHA256,
		"minimumDisplayMovementStroops": r.MinimumMovementStroops,
		"omittedMatchingMovements":      r.OmittedMovements,
	}
	if r.TransactionSuccess != nil {
		properties["transactionSuccess"] = *r.TransactionSuccess
	}

	report := map[string]interface{}{
		"$schema": "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json",
		"version": "2.1.0",
		"runs": []map[string]interface{}{
			{
				"tool": map[string]interface{}{
					"driver": map[string]interface{}{
						"name":           "stellar-truthcheck",
						"version":        "1.0.0",
						"informationUri": "https://github.com/E-NNOV8/stellar-truthcheck",
						"rules": []map[string]interface{}{
							{
								"id":   ruleID,
								"name": "LedgerParityValidation",
								"shortDescription": map[string]string{
									"text": "Stellar canonical vs ETL balance change equivalence check",
								},
							},
						},
					},
				},
				"results": []map[string]interface{}{
					{
						"ruleId":     ruleID,
						"level":      level,
						"message":    map[string]string{"text": message},
						"properties": properties,
					},
				},
			},
		},
	}
	return json.MarshalIndent(report, "", "  ")
}
