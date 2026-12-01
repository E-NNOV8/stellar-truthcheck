package main

import (
	"testing"

	"github.com/stellar/go-stellar-sdk/xdr"
)

func buildSacEvent(t *testing.T, passphrase, assetStr string, topicName string, addrHex byte, amount uint64, spoofContract bool) xdr.ContractEvent {
	t.Helper()
	assets, err := xdr.BuildAssets(assetStr)
	if err != nil || len(assets) != 1 {
		t.Fatalf("build asset %q: %v", assetStr, err)
	}
	cid, err := assets[0].ContractID(passphrase)
	if err != nil {
		t.Fatalf("contract id: %v", err)
	}
	var cHash xdr.ContractId
	copy(cHash[:], cid[:])
	if spoofContract {
		cHash[0] ^= 0xff
	}

	var rawAddr xdr.Hash
	for i := range rawAddr {
		rawAddr[i] = addrHex
	}
	scAddr := xdr.ScAddress{
		Type:       xdr.ScAddressTypeScAddressTypeContract,
		ContractId: &xdr.ContractId{},
	}
	copy(scAddr.ContractId[:], rawAddr[:])

	sym := xdr.ScSymbol(topicName)
	str := xdr.ScString(assetStr)
	data := xdr.ScVal{
		Type: xdr.ScValTypeScvI128,
		I128: &xdr.Int128Parts{Hi: 0, Lo: xdr.Uint64(amount)},
	}
	topics := xdr.ScVec{
		{Type: xdr.ScValTypeScvSymbol, Sym: &sym},
		{Type: xdr.ScValTypeScvAddress, Address: &scAddr},
		{Type: xdr.ScValTypeScvString, Str: &str},
	}

	return xdr.ContractEvent{
		ContractId: &cHash,
		Type:       xdr.ContractEventTypeContract,
		Body: xdr.ContractEventBody{
			V: 0,
			V0: &xdr.ContractEventV0{
				Topics: topics,
				Data:   data,
			},
		},
	}
}

func TestCanonicalSacMintBurnClawbackExtractionAndComparison(t *testing.T) {
	pass := "Public Global Stellar Network ; September 2015"
	usdc := "USDC:GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN"

	mintEv := buildSacEvent(t, pass, usdc, "mint", 0x11, 250_0000000, false)
	burnEv := buildSacEvent(t, pass, usdc, "burn", 0x22, 100_0000000, false)
	clawEv := buildSacEvent(t, pass, usdc, "clawback", 0x33, 50_0000000, false)

	meta := xdr.TransactionMeta{
		V: 4,
		V4: &xdr.TransactionMetaV4{
			Operations: []xdr.OperationMetaV2{
				{Events: []xdr.ContractEvent{mintEv, burnEv, clawEv}},
			},
		},
	}

	movements, err := committedTransfers(meta, 0, 1, pass, true)
	if err != nil {
		t.Fatalf("unexpected error extracting SAC events: %v", err)
	}
	if len(movements) != 3 {
		t.Fatalf("expected 3 movements, got %d", len(movements))
	}
	if movements[0].Type != "mint" || movements[0].Amount != "250.0000000" || movements[0].To == "" {
		t.Fatalf("unexpected mint movement: %+v", movements[0])
	}
	if movements[1].Type != "burn" || movements[1].Amount != "100.0000000" || movements[1].From == "" {
		t.Fatalf("unexpected burn movement: %+v", movements[1])
	}
	if movements[2].Type != "clawback" || movements[2].Amount != "50.0000000" || movements[2].From == "" {
		t.Fatalf("unexpected clawback movement: %+v", movements[2])
	}

	// Exact match -> PASS
	passRep := compareTransfers(true, movements, movements)
	if passRep.Status != "PASS" {
		t.Fatalf("expected PASS for matching mint/burn/clawback, got %+v", passRep)
	}

	// Changing clawback to burn -> FAIL (movementKey distinguishes event types)
	tampered := append([]ExportMovement(nil), movements...)
	tampered[2].Type = "burn"
	failRep := compareTransfers(true, movements, tampered)
	if failRep.Status != "FAIL" {
		t.Fatalf("expected FAIL when clawback mislabeled as burn, got %+v", failRep)
	}

	// Spoofed SAC contract ID -> error
	spoofEv := buildSacEvent(t, pass, usdc, "mint", 0x44, 10_0000000, true)
	spoofMeta := xdr.TransactionMeta{
		V: 4,
		V4: &xdr.TransactionMetaV4{
			Operations: []xdr.OperationMetaV2{{Events: []xdr.ContractEvent{spoofEv}}},
		},
	}
	if _, err := committedTransfers(spoofMeta, 0, 1, pass, true); err == nil {
		t.Fatal("expected error for spoofed SAC contract ID on mint event")
	}
}
