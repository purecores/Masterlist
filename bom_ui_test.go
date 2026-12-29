package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"masterlist-native/bomdiff"
)

func TestBomDiffWorkspaceUIIntegration(t *testing.T) {
	a := newApp("", "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.cfg.Theme = "light"
	a.setColorTheme("coloros")

	// Populate realistic Masterlist parts + SAP/EPLAN enrichments so BOM linkage is fully exercised
	p1 := &Part{
		ID: 1, BHSNo: "851159383", DescriptionCN: "8通道数字量输出模块", DescriptionEN: "MODULE 8DO 24VDC",
		Spec: "EL2008", Manufacturer: "Beckhoff", Category: "PLC", Unit: "PC", Status: "active",
		SourceFile: "PLC.xlsx", SourceSheet: "Beckhoff", SourceRow: 12,
		Enrich: &PartEnrichment{
			BHSNo: "851159383", EplanGroup: "Common", EplanMfr: "Beckhoff", EplanType: "EL2008",
			EplanDesc1: "Digital output module", EplanDesc2: "8DO, 24V DC, 0.5A",
			SAPStatus: "50", SAPSpare: "V", SAPPrice: 485.0,
		},
	}
	p2 := &Part{
		ID: 2, BHSNo: "170871", DescriptionCN: "黄绿接地导线 2.5mm²", DescriptionEN: "WIRE 2,5 MM2 GN/YE",
		Spec: "H07V-K 2.5 GNYE", Manufacturer: "Lapp", Category: "Cable & Wire", Unit: "M", Status: "active",
		Enrich: &PartEnrichment{
			BHSNo: "170871", EplanGroup: "Common", EplanMfr: "Lapp", EplanType: "H07V-K 2.5 GNYE",
			EplanDesc1: "Single core wire", SAPStatus: "98", SAPSpare: "C", SAPPrice: 3.5, SAPFollowUp: "851079249",
		},
	}
	p3 := &Part{
		ID: 3, BHSNo: "851079249", DescriptionCN: "黄绿接地导线 2.5mm² (AWG14)", DescriptionEN: "WIRE AWG14 / 2,5MM² GN/YE",
		Spec: "H07V-K 2.5 GNYE", Manufacturer: "Lapp", Category: "Cable & Wire", Unit: "M", Status: "active",
		Enrich: &PartEnrichment{
			BHSNo: "851079249", EplanGroup: "Common", EplanMfr: "Lapp", EplanType: "H07V-K 2.5 GNYE",
			EplanDesc1: "Single core wire", SAPStatus: "50", SAPSpare: "C", SAPPrice: 3.8,
		},
	}
	p4 := &Part{
		ID: 4, BHSNo: "851165876", DescriptionCN: "操作箱控制面板", DescriptionEN: "CONTROL PANEL B550/H760/T4",
		Spec: "CP6202-0001", Manufacturer: "Beckhoff", Category: "Touch Panel & PC", Unit: "PC", Status: "active",
		Enrich: &PartEnrichment{
			BHSNo: "851165876", EplanGroup: "Common", EplanMfr: "Beckhoff", EplanType: "CP6202-0001",
			EplanDesc1: "Control panel", SAPStatus: "98", SAPSpare: "A", SAPPrice: 8200.0,
		},
	}
	a.allParts = []*Part{p1, p2, p3, p4}
	a.parts = a.allParts
	a.enrichMap = map[string]*PartEnrichment{
		p1.BHSNo: p1.Enrich,
		p2.BHSNo: p2.Enrich,
		p3.BHSNo: p3.Enrich,
		p4.BHSNo: p4.Enrich,
	}
	a.refreshResults(0)

	tr := ui.NewTester(a.view, 1360, 860)
	tr.Frame()

	// 1. Switch to BOM Diff tab via top nav
	a.openBomWorkspace()
	tr.Frame()
	if _, ok := tr.Find("瓦线全机型电气 BOM 智能对比"); !ok {
		t.Fatalf("expected BOM Diff empty hero state before loading files")
	}

	// 2. Load built-in RS-I C4 reference sample data (with SAP auto-sub disabled first so fuzzy pairing lights up)
	a.bom.applySAPAuto = false
	a.bomLoadDemoData()
	tr.Frame()

	if !a.bom.hasDataSig.Peek() || a.bom.reallocation == nil || a.bom.comparison == nil {
		t.Fatalf("expected RS sample BOM data to compute comparison and reallocation")
	}
	if a.bom.bomA.Meta.MachineType != "RS" || a.bom.bomB.Meta.MachineType != "RS" {
		t.Fatalf("expected RS machine type on built-in sample, got A=%q B=%q", a.bom.bomA.Meta.MachineType, a.bom.bomB.Meta.MachineType)
	}
	if len(a.bom.treeRowsSig.Peek()) == 0 {
		t.Fatalf("expected non-empty reallocation tree rows")
	}
	if _, ok := tr.Find("E031RS0001"); !ok {
		t.Fatalf("expected RS frame L2 section E031RS0001 in reallocation tree")
	}

	// 3. Switch to Diff List sub-tab and verify fuzzy suspect pair suggestion & adoption
	a.bom.subTabSig.Set(1)
	tr.Frame()
	if len(a.bom.suspects) == 0 {
		t.Fatalf("expected fuzzy suspect pair between 170871 and 851079249")
	}
	if _, ok := tr.Find("采纳替换"); !ok {
		t.Fatalf("expected fuzzy suspect pair adoption banner in Diff List view")
	}

	// 4. Select a BOM component and verify Masterlist's unified right detailPanel shows BOTH BOM trace & SAP/EPLAN
	a.bomSelectComponent("diff:851159383", "851159383")
	tr.Frame()
	if _, ok := tr.Find("BOM 对比溯源与审阅"); !ok {
		t.Fatalf("expected BOM provenance card in right detailPanel")
	}
	if _, ok := tr.Find("EL2008"); !ok {
		t.Fatalf("expected Masterlist spec EL2008 in unified detailPanel")
	}

	// 5. Mark item as confirmed & verify hideConfirmed filter works
	a.bomSetReview("851159383", bomdiff.ReviewConfirmed)
	a.bom.hideConfirmed = true
	a.bomRefreshVisibleLists()
	tr.Frame()
	for _, r := range a.bom.diffRowsSig.Peek() {
		if r.Component == "851159383" {
			t.Fatalf("expected confirmed component 851159383 to be hidden when hideConfirmed=true")
		}
	}

	// 6. Adopt the fuzzy suspect pair and verify custom rule reduces Only-A/Only-B
	beforeOnly := a.bom.comparison.Summary.OnlyACount + a.bom.comparison.Summary.OnlyBCount
	a.bomAdoptSuspectPair(a.bom.suspects[0])
	tr.Frame()
	afterOnly := a.bom.comparison.Summary.OnlyACount + a.bom.comparison.Summary.OnlyBCount
	if afterOnly >= beforeOnly {
		t.Fatalf("expected adopting fuzzy pair to reduce only_a+only_b (%d -> %d)", beforeOnly, afterOnly)
	}

	// 7. Switch to Health & VC sub-tab and verify group matrix + VC cross-check + custom rules render cleanly
	a.bom.subTabSig.Set(2)
	tr.Frame()
	if _, ok := tr.Find("2 层级组统计（点击可按组筛选）"); !ok {
		t.Fatalf("expected L2 group matrix section in Health & VC tab")
	}
	if a.bom.vcCheck == nil || a.bom.vcCheck.TotalVcItems != 128 || a.bom.vcCheck.SelectedCount == 0 {
		t.Fatalf("expected RS VC checklist with 128 items, got %+v", a.bom.vcCheck)
	}
	vc := a.bom.vcCheck
	wantVCTitle := fmt.Sprintf("VC 选配核对（已选 %d / 命中 %d / 缺失 %d / 未选却出现 %d）",
		vc.SelectedCount, vc.MatchedInBomA, vc.MissingInBomA, vc.ExtraUnselectedInBomA)
	if _, ok := tr.Find(wantVCTitle); !ok {
		t.Fatalf("expected VC cross-check section %q in Health & VC tab", wantVCTitle)
	}
}

func TestBomTreeChevronCollapseClick(t *testing.T) {
	a := newApp("", "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.cfg.Theme = "light"
	a.setColorTheme("coloros")

	tr := ui.NewTester(a.view, 1360, 860)
	tr.Frame()
	a.openBomWorkspace()
	a.bomLoadDemoData()
	tr.Frame()

	rowsBefore := a.bom.treeRowsSig.Peek()
	if len(rowsBefore) < 20 {
		t.Fatalf("expected full RS tree rows, got %d", len(rowsBefore))
	}

	// 1. Collapse & re-expand first S-number material group (851164814) via real Press->Frame->Release
	nodeRect, ok := tr.Find("展开/折叠 851164814")
	if !ok {
		t.Fatalf("could not find chevron button 展开/折叠 851164814")
	}
	pt := ui.Point{X: nodeRect.X + nodeRect.W/2, Y: nodeRect.Y + nodeRect.H/2}
	tr.PressButton(pt, 0, 1)
	tr.Frame()
	tr.ReleaseButton(pt, 0)
	tr.Frame()

	rowsAfterNode := a.bom.treeRowsSig.Peek()
	if len(rowsAfterNode) >= len(rowsBefore) {
		t.Fatalf("clicking S-number 851164814 chevron did NOT collapse (%d -> %d)", len(rowsBefore), len(rowsAfterNode))
	}

	// 2. Rapid 2nd click (Clicks=2) on chevron must re-expand cleanly without double-toggling back
	nodeRectAgain, ok := tr.Find("展开/折叠 851164814")
	if !ok {
		t.Fatalf("could not find chevron button after collapse")
	}
	pt2 := ui.Point{X: nodeRectAgain.X + nodeRectAgain.W/2, Y: nodeRectAgain.Y + nodeRectAgain.H/2}
	tr.PressButton(pt2, 0, 2)
	tr.Frame()
	tr.ReleaseButton(pt2, 0)
	tr.Frame()
	if len(a.bom.treeRowsSig.Peek()) != len(rowsBefore) {
		t.Fatalf("rapid 2nd click on S-number chevron did NOT re-expand cleanly (%d vs %d)", len(a.bom.treeRowsSig.Peek()), len(rowsBefore))
	}

	// 3. Collapse L2 section header (E031RS0001)
	secRect, ok := tr.Find("E031RS0001 机架电气件")
	if !ok {
		t.Fatalf("could not find section button E031RS0001 机架电气件")
	}
	spt := ui.Point{X: secRect.X + 14, Y: secRect.Y + secRect.H/2}
	tr.PressButton(spt, 0, 1)
	tr.Frame()
	tr.ReleaseButton(spt, 0)
	tr.Frame()
	if len(a.bom.treeRowsSig.Peek()) >= len(rowsBefore) {
		t.Fatalf("clicking section E031RS0001 did NOT collapse it (%d -> %d)", len(rowsBefore), len(a.bom.treeRowsSig.Peek()))
	}

	// 4. Intact S-number kit (default collapsed) must expand on 1st toggle and collapse on 2nd toggle
	a.bom.collapsed = make(map[string]bool)
	a.bomRefreshVisibleLists()
	var intactRow *bomTreeRow
	for i := range a.bom.treeRowsSig.Peek() {
		r := a.bom.treeRowsSig.Peek()[i]
		if r.IsIntactKit && r.Expandable {
			rc := r
			intactRow = &rc
			break
		}
	}
	if intactRow == nil {
		t.Fatalf("expected at least one expandable intact S-number kit in RS sample")
	}
	if intactRow.Expanded {
		t.Fatalf("expected intact kit %s to start collapsed", intactRow.Component)
	}
	beforeKit := len(a.bom.treeRowsSig.Peek())
	a.bomToggleExpand(intactRow.Key, intactRow.Expanded)
	afterKitExpand := len(a.bom.treeRowsSig.Peek())
	if afterKitExpand <= beforeKit {
		t.Fatalf("1st toggle on intact kit %s did NOT expand (%d -> %d)", intactRow.Component, beforeKit, afterKitExpand)
	}
	a.bomToggleExpand(intactRow.Key, true)
	if len(a.bom.treeRowsSig.Peek()) != beforeKit {
		t.Fatalf("2nd toggle on intact kit %s did NOT collapse back (%d vs %d)", intactRow.Component, len(a.bom.treeRowsSig.Peek()), beforeKit)
	}

	// 5. Collapse while onlyUnresolved ("仅看短缺/盈余") AND search query are active
	a.bom.collapsed = make(map[string]bool)
	a.bom.onlyUnresolved = true
	a.bomRefreshVisibleLists()
	tr.Frame()
	rowsUnresBefore := len(a.bom.treeRowsSig.Peek())
	// Find first expandable node in unresolved view
	var unresNodeComp string
	for _, r := range a.bom.treeRowsSig.Peek() {
		if r.Kind == "node" && r.Expandable && r.Expanded {
			unresNodeComp = r.Component
			break
		}
	}
	if unresNodeComp == "" {
		t.Fatalf("expected expandable node in onlyUnresolved view")
	}
	nodeRect2, ok := tr.Find("展开/折叠 " + unresNodeComp)
	if !ok {
		t.Fatalf("could not find chevron for %s in onlyUnresolved view", unresNodeComp)
	}
	tr.ClickAt(ui.Point{X: nodeRect2.X + nodeRect2.W/2, Y: nodeRect2.Y + nodeRect2.H/2})
	tr.Frame()
	rowsUnresAfter := len(a.bom.treeRowsSig.Peek())
	if rowsUnresAfter >= rowsUnresBefore {
		t.Fatalf("onlyUnresolved=true: clicking S-number %s chevron did NOT collapse (%d -> %d)", unresNodeComp, rowsUnresBefore, rowsUnresAfter)
	}
}

func TestBomFileStripMiddleEllipsisAndLeftAlignedChecks(t *testing.T) {
	// 1. Unit assertions for stripExcelExt & splitMiddleEllipsis
	if got := stripExcelExt("20557599-2001-801.xlsx"); got != "20557599-2001-801" {
		t.Fatalf("stripExcelExt(.xlsx) = %q", got)
	}
	if got := stripExcelExt("BOM_TEST.XLS"); got != "BOM_TEST" {
		t.Fatalf("stripExcelExt(.XLS) = %q", got)
	}
	if got := stripExcelExt("readme.pdf"); got != "readme.pdf" {
		t.Fatalf("stripExcelExt(.pdf) = %q, should stay untouched", got)
	}
	h, tail := splitMiddleEllipsis("20557599/2001 · RS-I C4 CONTROL")
	if h+tail != "20557599/2001 · RS-I C4 CONTROL" || h == "" || tail == "" {
		t.Fatalf("splitMiddleEllipsis invalid split: head=%q tail=%q", h, tail)
	}

	// 2. Render BOM workspace and verify VC filename has no .xlsx and options checkboxes are flush-left aligned
	a := newApp("", "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.cfg.Theme = "light"
	a.setColorTheme("coloros")

	tr := ui.NewTester(a.view, 1280, 820)
	tr.Frame()
	a.openBomWorkspace()
	a.bomLoadDemoData()
	tr.Frame()

	// Ensure ".xlsx" does NOT appear in any rendered text in the file strip
	for _, txt := range tr.Texts() {
		if strings.Contains(strings.ToLower(txt), ".xlsx") {
			t.Fatalf("expected .xlsx suffix to be hidden in UI, found text %q", txt)
		}
	}

	// Open Strategy popover and assert all 5 checkbox labels start at the exact same left X coordinate!
	a.bom.optPopOpenSig.Set(true)
	tr.Frame()

	labels := []string{
		"允许跨电柜组核销（同区优先 → 跨柜）",
		"线缆长度容差（±5% 或 ±1m 标为微差）",
		"SAP 新旧料/后继替代链自动归并",
		"应用 VC 与智能配对 1:1 替换规则",
		"隐藏已标记「已确认无误」的条目",
	}
	var firstX float32 = -1
	for _, lbl := range labels {
		r, ok := tr.Find(lbl)
		if !ok {
			t.Fatalf("could not find strategy checkbox text %q", lbl)
		}
		if firstX < 0 {
			firstX = r.X
		} else if diff := r.X - firstX; diff > 0.5 || diff < -0.5 {
			t.Fatalf("checkbox %q X=%.2f does not align with first checkbox X=%.2f", lbl, r.X, firstX)
		}
	}

	if outDir := strings.TrimSpace(os.Getenv("BOM_SCREENSHOT_DIR")); outDir != "" {
		_ = os.MkdirAll(outDir, 0o755)
		a.bomSelectComponent("node:E031RS0001:598:851164814", "851164814")
		tr.SetScale(1.5)
		tr.Frame()
		tr.Advance(200 * time.Millisecond)
		if f, err := os.Create(filepath.Join(outDir, "bom_strip_and_popover.png")); err == nil {
			_ = png.Encode(f, tr.Image())
			_ = f.Close()
		}
	}
}

func TestBomDiffThemesAndShots(t *testing.T) {
	a := newApp("", "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.cfg.Theme = "light"
	a.setColorTheme("coloros")
	a.openBomWorkspace()
	a.bomLoadDemoData()
	tr := ui.NewTester(a.view, 1360, 860)
	tr.Frame()

	// 8. Exercise theme switches (ColorOS 17 Liquid Glass + Harmony Light Field) across extra frames
	for _, thID := range []string{"coloros", "harmony", "minimal"} {
		a.setColorTheme(thID)
		tr.Frame()
	}

	// Optional visual screenshot dump when BOM_SCREENSHOT_DIR is set
	if outDir := strings.TrimSpace(os.Getenv("BOM_SCREENSHOT_DIR")); outDir != "" {
		_ = os.MkdirAll(outDir, 0o755)
		tr.SetScale(1.5)
		saveShot := func(name string) {
			tr.Frame()
			tr.Advance(300 * time.Millisecond)
			img := tr.Image()
			f, err := os.Create(filepath.Join(outDir, name))
			if err != nil {
				t.Errorf("create shot %s: %v", name, err)
				return
			}
			_ = png.Encode(f, img)
			_ = f.Close()
		}

		// Reset custom subs so Diff List shows the fuzzy suspect pairing banner too!
		a.bom.customSubs = nil
		a.bom.hideConfirmed = false
		a.bomRecompute()

		a.setColorTheme("coloros")
		a.bom.subTabSig.Set(0)
		a.bomRefreshVisibleLists()
		a.bomSelectComponent("node:E_0451X:851159383", "851159383")
		saveShot("bom_realloc_coloros17.png")

		a.bom.subTabSig.Set(1)
		a.bomSelectComponent("diff:851165876", "851165876")
		saveShot("bom_diff_coloros17.png")

		a.setColorTheme("harmony")
		a.bom.subTabSig.Set(2)
		a.bomSelectComponent("risk:851165876", "851165876")
		saveShot("bom_health_harmony.png")
	}
}

func TestBomGroupFilterBannerChipAndReset(t *testing.T) {
	a := newApp("", "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.cfg.Theme = "light"
	a.setColorTheme("coloros")

	tr := ui.NewTester(a.view, 1360, 860)
	tr.Frame()
	a.openBomWorkspace()
	a.bomLoadDemoData()
	tr.Frame()

	totalSections := len(a.bom.reallocation.Sections)
	if totalSections < 4 {
		t.Fatalf("expected multiple L2 groups in RS sample, got %d", totalSections)
	}

	// Simulate clicking a single L2 group in Health & VC tab -> sets groupFilter
	a.bom.groupFilter = "E_0451X"
	a.bom.subTabSig.Set(0)
	a.bomRecompute()
	tr.Frame()

	// Both toolbar chip ("组: E_0451X") and inline tree notice ("显示全部分组") must be visible
	if !tr.HasText("组: E_0451X") {
		t.Fatalf("expected visible toolbar group filter chip '组: E_0451X'")
	}
	if !tr.HasText("显示全部分组") {
		t.Fatalf("expected visible tree notice banner with '显示全部分组' link")
	}

	// Clicking '显示全部分组' restores all L2 sections
	tr.Click("显示全部分组")
	tr.Frame()
	if a.bom.groupFilter != "" {
		t.Fatalf("expected groupFilter to be cleared after clicking 显示全部分组, got %q", a.bom.groupFilter)
	}
	secCount := 0
	for _, r := range a.bom.treeRowsSig.Peek() {
		if r.Kind == "section" {
			secCount++
		}
	}
	if secCount != totalSections {
		t.Fatalf("expected all %d sections restored, got %d", totalSections, secCount)
	}

	// Loading new demo/BOM data must also clear any stale groupFilter
	a.bom.groupFilter = "E_0451X"
	a.bomLoadDemoData()
	tr.Frame()
	if a.bom.groupFilter != "" {
		t.Fatalf("expected loading new BOM data to reset stale groupFilter, got %q", a.bom.groupFilter)
	}
}
