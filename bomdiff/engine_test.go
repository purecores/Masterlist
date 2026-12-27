package bomdiff

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

type mapCatalog map[string]CatalogPart

func (m mapCatalog) Lookup(code string) (CatalogPart, bool) {
	p, ok := m[code]
	return p, ok
}

func TestCorrugatorUniversalMachineAndLocationFamily(t *testing.T) {
	cases := []struct {
		desc     string
		file     string
		l2       []string
		wantMach string
		wantName string
	}{
		{"RS-I C4 CONTROL", "20557599 2001.xlsx", []string{"E031RS0001", "E_0451X"}, "RS", "原纸架 (RS)"},
		{"SP-M SPLICER", "SP_BOM.xlsx", []string{"E031SP0001", "E_0151X"}, "SP", "接纸机 (SP)"},
		{"SF-M SINGLE FACER", "SF.xlsx", []string{"E031SF0001", "I031SF0001", "E_0251X"}, "SF", "单面机 (SF)"},
		{"QF-S SINGLE FACER", "QF.xlsx", []string{"E031QF0001", "E_0251X"}, "QF", "单面机 (QF)"},
		{"CF-E SINGLE FACER", "CF.xlsx", []string{"E031CF0001", "E_0251X"}, "CF", "单面机 (CF)"},
		{"PH-E PREHEATER", "PH.xlsx", []string{"E031PH0001", "E_0351X"}, "PH", "烘缸 (PH)"},
		{"BB-E BRIDGE", "BB.xlsx", []string{"E031BB0001", "E_0351X"}, "BB", "天桥 (BB)"},
		{"GU-M GLUE UNIT", "GU.xlsx", []string{"E031GU0001", "E_0451X"}, "GU", "涂胶机 (GU)"},
		{"DF-300 DOUBLE FACER HOT PLATE", "DF.xlsx", []string{"E031DF0001", "E_0551X", "E_0571X"}, "DF", "双面机 (DF)"},
		{"SR-M SLITTER SCORER", "SR.xlsx", []string{"E031SR0001", "E_0651X", "E_0671X"}, "SR", "纵切 (SR)"},
		{"HQ-C CUT-OFF KNIFE", "HQ.xlsx", []string{"E031HQ0001", "E_0751X"}, "HQ", "横切 (HQ)"},
		{"SQ-M CUT-OFF", "SQ.xlsx", []string{"E031SQ0001", "E_0751X"}, "SQ", "横切 (SQ)"},
		{"AS-E DOWNSTACKER", "AS.xlsx", []string{"E031AS0001", "E_0851X"}, "AS", "堆码机 (AS)"},
		{"US-M UPSTACKER", "US.xlsx", []string{"E031US0001", "E_0851X"}, "US", "堆码机 (US)"},
		{"CCC LINE CONTROL", "CCC.xlsx", []string{"E031CCC0001", "E_0951X"}, "CCC", "产线主控 (CCC)"},
		{"CCD DRY END CONTROL", "CCD.xlsx", []string{"E031CCD0001", "E_0951X"}, "CCD", "产线主控 (CCD)"},
		// Guard against common English words "AS" / "US" falsely matching stacker codes
		{"ELECTRICAL AS REQUIRED US VERSION", "bom.xlsx", []string{"E031PH0001"}, "PH", "烘缸 (PH)"},
		{"REEL STAND AB3350", "bom.xlsx", nil, "RS", "原纸架 (RS)"},
	}
	for _, tc := range cases {
		got := DetectMachineType(BomMeta{MachineDesc: tc.desc, FileName: tc.file}, tc.l2)
		if got != tc.wantMach {
			t.Errorf("DetectMachineType(%q, %v) = %q, want %q", tc.desc, tc.l2, got, tc.wantMach)
		}
		if name := MachineDisplayName(got); name != tc.wantName {
			t.Errorf("MachineDisplayName(%q) = %q, want %q", got, name, tc.wantName)
		}
	}

	// Verify location family affinity works generically for ANY corrugated machine
	sfFrame := ResolveL2GroupInfo("E031SF0001", "FRAME ELEC", nil)
	sfInstall := ResolveL2GroupInfo("I031SF0001", "FRAME INSTALL", nil)
	if sfFrame.LocationFamily != sfInstall.LocationFamily {
		t.Fatalf("expected E031SF0001 and I031SF0001 to share location family, got %q vs %q", sfFrame.LocationFamily, sfInstall.LocationFamily)
	}

	op1 := ResolveL2GroupInfo("E_0671X", "OPERATOR BOX", nil)
	op2 := ResolveL2GroupInfo("E_0672X", "AUX BOX", nil)
	cab := ResolveL2GroupInfo("E_0651X", "MAIN CABINET", nil)
	if op1.LocationFamily != op2.LocationFamily {
		t.Fatalf("expected E_0671X and E_0672X to share opbox family, got %q vs %q", op1.LocationFamily, op2.LocationFamily)
	}
	if op1.LocationFamily == cab.LocationFamily {
		t.Fatalf("expected operator box and main cabinet to have distinct families, both %q", op1.LocationFamily)
	}
}

func TestAdaptiveKitAndThreePassLocationReallocation(t *testing.T) {
	// Simulate a Single Facer (SF) VC BOM vs EPLAN BOM:
	// - Shared kit 111537716 exists on both sides -> stays intact.
	// - Unmatched EPLAN L3 kit 851277209 exists ONLY on EPLAN side containing leaf 100001 (qty 4)
	//   while VC side has 100001 (qty 4) inside a different S-number -> KitAdaptive auto-explodes 851277209!
	// - Terminal 200001 in VC E031SF0001 (qty 10) is in EPLAN I031SF0001 (same family!) -> Pass 1.5 exact_same_family
	//   even though E_0251X also has 200001 (qty 10) for E_0251X.
	// - Cable 300001: VC needs 20 M, EPLAN has 19.5 M -> within 5%/1m cable tolerance -> cable_minor.
	// - Multi-hop substitute chain: 500001 -> 500002 -> 500003.
	rawVC := RawBomDataset{
		Meta: BomMeta{FileName: "SF_VC.xlsx", OrderNo: "90001", MachineDesc: "SF-M SINGLE FACER"},
		Rows: []RawBomRow{
			{RowIndex: 10, Level: 1, Component: "L1_SF", Description: "SINGLE FACER"},
			{RowIndex: 11, Level: 2, Component: "E031SF0001", Description: "FRAME ELECTRICAL"},
			{RowIndex: 12, Level: 3, Component: "990001", Description: "VC FRAME KIT", Qty: 1, UoM: "PC"},
			{RowIndex: 13, Level: 4, Component: "100001", Description: "PROXIMITY SENSOR", Qty: 4, UoM: "PC"},
			{RowIndex: 14, Level: 4, Component: "200001", Description: "TERMINAL 2.5MM2", Qty: 10, UoM: "PC"},
			{RowIndex: 15, Level: 4, Component: "300001", Description: "CABLE 4X1.5MM2", Qty: 20, UoM: "M"},
			{RowIndex: 16, Level: 4, Component: "500001", Description: "OLD CONTACTOR", Qty: 2, UoM: "PC"},
			{RowIndex: 17, Level: 2, Component: "E_0251X", Description: "MAIN CABINET"},
			{RowIndex: 18, Level: 3, Component: "111537716", Description: "RELAY SYSTEM 16A", Qty: 6, UoM: "PC"},
			{RowIndex: 19, Level: 4, Component: "111537717", Description: "RELAY BASE", Qty: 6, UoM: "PC"},
			{RowIndex: 20, Level: 3, Component: "990002", Description: "CAB TERMINAL KIT", Qty: 1, UoM: "PC"},
			{RowIndex: 21, Level: 4, Component: "200001", Description: "TERMINAL 2.5MM2", Qty: 10, UoM: "PC"},
		},
	}

	rawEplan := RawBomDataset{
		Meta: BomMeta{FileName: "SF_EPLAN.xlsx", OrderNo: "90002", MachineDesc: "SF-M SINGLE FACER"},
		Rows: []RawBomRow{
			{RowIndex: 10, Level: 1, Component: "L1_SF", Description: "SINGLE FACER"},
			{RowIndex: 11, Level: 2, Component: "E031SF0001", Description: "FRAME ELECTRICAL"},
			{RowIndex: 12, Level: 3, Component: "851277209", Description: "INSTALL ACC KIT", Qty: 1, UoM: "PC"},
			{RowIndex: 13, Level: 4, Component: "100001", Description: "PROXIMITY SENSOR", Qty: 4, UoM: "PC"},
			{RowIndex: 14, Level: 3, Component: "300001", Description: "CABLE 4X1.5MM2", Qty: 19.5, UoM: "M"},
			{RowIndex: 15, Level: 3, Component: "500003", Description: "NEW CONTACTOR", Qty: 2, UoM: "PC"},
			{RowIndex: 16, Level: 2, Component: "I031SF0001", Description: "FRAME INSTALL"},
			{RowIndex: 17, Level: 3, Component: "200001", Description: "TERMINAL 2.5MM2", Qty: 10, UoM: "PC"},
			{RowIndex: 18, Level: 2, Component: "E_0251X", Description: "MAIN CABINET"},
			{RowIndex: 19, Level: 3, Component: "111537716", Description: "RELAY SYSTEM 16A", Qty: 6, UoM: "PC"},
			{RowIndex: 20, Level: 4, Component: "111537717", Description: "RELAY BASE", Qty: 6, UoM: "PC"},
			{RowIndex: 21, Level: 3, Component: "200001", Description: "TERMINAL 2.5MM2", Qty: 10, UoM: "PC"},
		},
	}

	cat := mapCatalog{
		"100001": {PartNo: "100001", Manufacturer: "IFM", Spec: "IF5539", Category: "Sensor", SAPPrice: 420, SAPStatus: "50", SAPSpare: "V"},
		"200001": {PartNo: "200001", Manufacturer: "Wago", Spec: "2002-1201", Category: "Terminal Block", SAPPrice: 4.5, SAPStatus: "50"},
		"300001": {PartNo: "300001", Manufacturer: "Lapp", Spec: "OLFLEX 4G1.5", Category: "Cable & Wire", SAPPrice: 12, SAPStatus: "50"},
		"500001": {PartNo: "500001", Manufacturer: "Siemens", Spec: "3RT2016-1BB41", Category: "Relay & Contactor", SAPPrice: 180, SAPStatus: "98", SAPFollowUp: "500002"},
		"500002": {PartNo: "500002", Manufacturer: "Siemens", Spec: "3RT2016-1BB42", Category: "Relay & Contactor", SAPPrice: 185, SAPStatus: "98", SAPFollowUp: "500003"},
		"500003": {PartNo: "500003", Manufacturer: "Siemens", Spec: "3RT2016-1BB43", Category: "Relay & Contactor", SAPPrice: 190, SAPStatus: "50"},
	}

	bomA := ParseBomDataset(rawVC, nil)
	bomB := ParseBomDataset(rawEplan, nil)
	if bomA.Meta.MachineType != "SF" {
		t.Fatalf("expected SF machine type, got %q", bomA.Meta.MachineType)
	}

	// Verify 2-hop SAP auto-substitute discovery (500001 -> 500002 -> 500003)
	autoRules, links := BuildSAPAutoSubstitutes(cat, bomA, bomB, ScopeElectrical)
	if len(links) != 1 || links[0].FromMaterial != "500001" || links[0].ToMaterial != "500003" {
		t.Fatalf("expected 2-hop SAP link 500001->500003, got %+v", links)
	}

	// Compare with Adaptive Kit + Multi-hop sub + Cable tolerance
	opts := DefaultComparisonOptions()
	opts.ApplySubstitutes = true
	opts.Substitutes = append(autoRules, SubstituteRule{FromMaterial: "500001", ToMaterial: "500002", Enabled: true}, SubstituteRule{FromMaterial: "500002", ToMaterial: "500003", Enabled: true})

	comp := CompareBoms(bomA, bomB, opts, cat)
	if comp.Summary.OnlyACount != 0 || comp.Summary.OnlyBCount != 0 {
		t.Fatalf("expected 0 false only_a/only_b with KitAdaptive + multi-hop sub, got onlyA=%d onlyB=%d rows=%+v", comp.Summary.OnlyACount, comp.Summary.OnlyBCount, comp.Rows)
	}
	if comp.Summary.CableMinorCount != 1 {
		t.Fatalf("expected 1 cable_minor row for 20M vs 19.5M, got %d", comp.Summary.CableMinorCount)
	}
	if comp.Summary.CoreDiffCount != 0 {
		t.Fatalf("expected 0 core diffs, got %d", comp.Summary.CoreDiffCount)
	}

	// Reallocate onto VC template: verify Pass 1.5 same-family match and 100% fulfillment
	ropts := DefaultReallocationOptions()
	ropts.ApplySubstitutes = true
	ropts.Substitutes = opts.Substitutes
	realloc := ReallocateToTemplate(bomA, bomB, "A", ropts, cat)
	if realloc.Summary.ShortageRowCount != 0 || realloc.Summary.SurplusItemCount != 0 {
		t.Fatalf("expected 0 shortages and 0 surplus with adaptive kit + 3-pass realloc, got short=%d surplus=%d", realloc.Summary.ShortageRowCount, realloc.Summary.SurplusItemCount)
	}
	if realloc.Summary.SameFamilyFullCount != 1 {
		t.Fatalf("expected 1 same-family allocation (I031SF0001 -> E031SF0001), got %d", realloc.Summary.SameFamilyFullCount)
	}
	if realloc.Summary.FulfillmentRate != 100 {
		t.Fatalf("expected 100%% fulfillment rate, got %.1f%%", realloc.Summary.FulfillmentRate)
	}
}

func TestFuzzySuspectPairingAndMasterlistCategorization(t *testing.T) {
	cat := mapCatalog{
		"851100001": {PartNo: "851100001", Manufacturer: "Siemens", Spec: "3RT2016-1BB41", EplanHeading: "Contactor", Category: "Relay & Contactor", SAPPrice: 210},
		"851200002": {PartNo: "851200002", Manufacturer: "Siemens", Spec: "3RT2016-1BB41", EplanHeading: "Contactor", Category: "Relay & Contactor", SAPPrice: 215},
		"851300003": {PartNo: "851300003", Manufacturer: "Phoenix Contact", Spec: "ZBF 5", EplanHeading: "Marking material", Category: "Accessories", SAPPrice: 1.2},
	}

	// Verify Masterlist low-price accessory is NOT misclassified as core
	if c := ClassifyMaterial("851300003", "SOME GENERIC PART", "PC", cat); c != CatConsumable {
		t.Fatalf("expected consumable for low-price accessory, got %q", c)
	}

	bomA := ParseBomDataset(RawBomDataset{
		Rows: []RawBomRow{
			{RowIndex: 1, Level: 2, Component: "E_0451X"},
			{RowIndex: 2, Level: 3, Component: "851100001", Description: "CONTACTOR 9A 24VDC", Qty: 3, UoM: "PC"},
		},
	}, nil)
	bomB := ParseBomDataset(RawBomDataset{
		Rows: []RawBomRow{
			{RowIndex: 1, Level: 2, Component: "E_0451X"},
			{RowIndex: 2, Level: 3, Component: "851200002", Description: "CONTACTOR 9A 24VDC NEW", Qty: 3, UoM: "PC"},
		},
	}, nil)

	comp := CompareBoms(bomA, bomB, DefaultComparisonOptions(), cat)
	pairs := SuggestSuspectPairs(comp, cat)
	if len(pairs) != 1 {
		t.Fatalf("expected 1 fuzzy suspect pair, got %d (%+v)", len(pairs), pairs)
	}
	if pairs[0].CompA != "851100001" || pairs[0].CompB != "851200002" || pairs[0].Score < 85 {
		t.Fatalf("unexpected suspect pair: %+v", pairs[0])
	}
}

func TestExcelRoundTripSAPBomVCAndExport(t *testing.T) {
	dir := t.TempDir()

	// 1. Create a realistic SAP CS12 workbook
	bomPath := filepath.Join(dir, "SAP_BOM_A.xlsx")
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Data")
	rows := [][]any{
		{"Sales Order/Item", "0020557599/002001"},
		{"Plant/Usage/Alt.", "6100 / 1 / 01"},
		{"Description", "HQ-C CUT-OFF KNIFE"},
		{},
		{"Base Qty", "1 PC"},
		{"Explosion level", "Component number", "Object description", "Item Category", "Size/dimensions", "Comp. Qty (CUn)", "Component UoM", "", "Item Number"},
		{".1", "100000", "HQ-C MACHINE", "L", "", 1, "PC", "", "10"},
		{"..2", "E_0751X", "MAIN CABINET", "L", "", 1, "PC", "", "20"},
		{"...3", "851159383", "MODULE 8DO", "L", "EL2008", 4, "PC", "", "30"},
	}
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow("Data", cell, &r)
	}
	if err := f.SaveAs(bomPath); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	if kind := DetectExcelKind(bomPath); kind != "sap_bom" {
		t.Fatalf("DetectExcelKind(SAP) = %q, want sap_bom", kind)
	}
	raw, err := ParseSAPBomFile(bomPath)
	if err != nil {
		t.Fatalf("ParseSAPBomFile error: %v", err)
	}
	if raw.Meta.OrderNo != "20557599" || raw.Meta.ItemNo != "2001" || len(raw.Rows) != 3 {
		t.Fatalf("unexpected SAP parse: meta=%+v rows=%d", raw.Meta, len(raw.Rows))
	}

	// 2. Create a VC Checklist workbook with hidden (unselected) row and bottom 1:1 substitute section
	vcPath := filepath.Join(dir, "VC_List.xlsx")
	fv := excelize.NewFile()
	_ = fv.SetSheetName("Sheet1", "VC")
	vcRows := [][]any{
		{"Position", "Material", "Designation", "Quantity"},
		{"", "Material", "E_0751X MAIN CABINET", ""},
		{"0010", "851159383", "MODULE 8DO KIT", 1},
		{"0020", "851159999", "OPTIONAL KIT (HIDDEN)", 1},
		{},
		{"", "替换清单", "1:1 Replacement", ""},
		{"", "851100001", "替换为 851200002", ""},
	}
	for i, r := range vcRows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = fv.SetSheetRow("VC", cell, &r)
	}
	_ = fv.SetRowVisible("VC", 4, false) // Row 4 = 851159999 hidden by Excel filter
	if err := fv.SaveAs(vcPath); err != nil {
		t.Fatal(err)
	}
	_ = fv.Close()

	if kind := DetectExcelKind(vcPath); kind != "vc_checklist" {
		t.Fatalf("DetectExcelKind(VC) = %q, want vc_checklist", kind)
	}
	vc, err := ParseVCChecklistFile(vcPath)
	if err != nil {
		t.Fatalf("ParseVCChecklistFile error: %v", err)
	}
	if len(vc.Items) != 2 || !vc.Items[0].Selected || vc.Items[1].Selected {
		t.Fatalf("unexpected VC items selection state: %+v", vc.Items)
	}
	if len(vc.Substitutes) != 1 || vc.Substitutes[0].FromMaterial != "851100001" || vc.Substitutes[0].ToMaterial != "851200002" {
		t.Fatalf("unexpected VC substitutes: %+v", vc.Substitutes)
	}

	// 3. Export multi-sheet XLSX & CSV report
	bom := ParseBomDataset(raw, nil)
	comp := CompareBoms(bom, bom, DefaultComparisonOptions(), nil)
	realloc := ReallocateToTemplate(bom, bom, "A", DefaultReallocationOptions(), nil)
	outXlsx := filepath.Join(dir, "report.xlsx")
	if err := ExportReportXLSX(outXlsx, ExportReportOptions{
		Comparison:   comp,
		Reallocation: realloc,
		Reviews:      map[string]ReviewDecision{"851159383": {Status: ReviewConfirmed, Note: "OK"}},
	}); err != nil {
		t.Fatalf("ExportReportXLSX failed: %v", err)
	}
	outFile, err := excelize.OpenFile(outXlsx)
	if err != nil {
		t.Fatalf("open exported report failed: %v", err)
	}
	sheets := outFile.GetSheetList()
	_ = outFile.Close()
	if len(sheets) < 5 {
		t.Fatalf("expected >=5 sheets in exported report, got %v", sheets)
	}
	outCsv := filepath.Join(dir, "report.csv")
	if err := ExportDiffCSV(outCsv, comp); err != nil {
		t.Fatalf("ExportDiffCSV failed: %v", err)
	}
}

// TestRealRSBomSampleRegression validates exact parity AND improvement on the built-in RS-I C4 sample data.
func TestRealRSBomSampleRegression(t *testing.T) {
	bundle, err := LoadRSSampleBundle()
	if err != nil {
		t.Fatalf("LoadRSSampleBundle failed: %v", err)
	}

	bomA := ParseBomDataset(bundle.BomA, nil)
	bomB := ParseBomDataset(bundle.BomB, nil)
	if bomA.Meta.MachineType != "RS" || bomB.Meta.MachineType != "RS" {
		t.Fatalf("expected RS machine type for sample BOMs, got A=%q B=%q", bomA.Meta.MachineType, bomB.Meta.MachineType)
	}
	if bomA.SourceStyle != StyleVCHierarchy || bomB.SourceStyle != StyleEplanFlat {
		t.Fatalf("unexpected styles: A=%s B=%s", bomA.SourceStyle, bomB.SourceStyle)
	}

	// 1. Parity check in KitFullExplode (cable tol off) against original TS ground truth
	fullOpts := ComparisonOptions{
		Scope:       ScopeElectrical,
		Mode:        ModeGlobalLeaf,
		KitHandling: KitFullExplode,
	}
	fullComp := CompareBoms(bomA, bomB, fullOpts, nil)
	if fullComp.Summary.TotalUnique != 170 || fullComp.Summary.MatchCount != 81 || fullComp.Summary.MovedCount != 38 ||
		fullComp.Summary.QtyDiffCount != 33 || fullComp.Summary.OnlyACount != 8 || fullComp.Summary.OnlyBCount != 10 {
		t.Fatalf("full-explode parity mismatch: %+v", fullComp.Summary)
	}

	// 2. Compare Legacy PreserveEplanL3 vs New KitAdaptive reallocation:
	// KitAdaptive MUST dramatically reduce false shortages/surpluses caused by unmatched EPLAN kit 851277209!
	legacyRealloc := ReallocateToTemplate(bomA, bomB, "A", ReallocationOptions{
		Scope:           ScopeElectrical,
		KitHandling:     KitPreserveEplanL3,
		AllowSameFamily: true,
		AllowCrossGroup: true,
	}, nil)
	adaptiveRealloc := ReallocateToTemplate(bomA, bomB, "A", DefaultReallocationOptions(), nil)

	t.Logf("RS-I C4 Legacy PreserveEplanL3: fulfill=%.1f%% same=%d fam=%d cross=%d short=%d surplus=%d",
		legacyRealloc.Summary.FulfillmentRate, legacyRealloc.Summary.SameGroupFullCount,
		legacyRealloc.Summary.SameFamilyFullCount, legacyRealloc.Summary.CrossGroupFullCount,
		legacyRealloc.Summary.ShortageRowCount, legacyRealloc.Summary.SurplusItemCount)
	t.Logf("RS-I C4 Upgraded KitAdaptive:   fulfill=%.1f%% same=%d fam=%d cross=%d cableMinor=%d short=%d surplus=%d",
		adaptiveRealloc.Summary.FulfillmentRate, adaptiveRealloc.Summary.SameGroupFullCount,
		adaptiveRealloc.Summary.SameFamilyFullCount, adaptiveRealloc.Summary.CrossGroupFullCount,
		adaptiveRealloc.Summary.CableMinorCount, adaptiveRealloc.Summary.ShortageRowCount, adaptiveRealloc.Summary.SurplusItemCount)

	if adaptiveRealloc.Summary.ShortageRowCount >= legacyRealloc.Summary.ShortageRowCount {
		t.Fatalf("expected KitAdaptive to reduce false shortages vs Legacy (%d vs %d)",
			adaptiveRealloc.Summary.ShortageRowCount, legacyRealloc.Summary.ShortageRowCount)
	}
	if adaptiveRealloc.Summary.SameFamilyFullCount == 0 {
		t.Fatalf("expected Pass 1.5 same-family affinity to resolve co-located frame/opbox matches")
	}
}
