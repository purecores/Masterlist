package main

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRealDataEndToEnd(t *testing.T) {
	excelDir := os.Getenv("MASTERLIST_TEST_EXCEL")
	pdfDir := os.Getenv("MASTERLIST_TEST_PDF")
	if excelDir == "" || pdfDir == "" {
		t.Skip("set MASTERLIST_TEST_EXCEL and MASTERLIST_TEST_PDF to run real-data verification")
	}

	// 1. Sync all real Excel workbooks into a temporary DB copy.
	store := openTestStore(t)
	workDir := t.TempDir()
	ctx := context.Background()

	t0 := time.Now()
	res1, err := syncExcelMasterlist(ctx, store, workDir, []string{excelDir}, nil, false)
	d1 := time.Since(t0)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	t.Logf("FIRST SYNC: elapsed=%v files=%d skipped=%d sheets=%d added=%d updated=%d unchanged=%d errors=%d",
		d1, res1.FilesScanned, res1.FilesSkipped, res1.SheetsScanned, res1.NewPartsAdded, res1.UpdatedParts, res1.UnchangedParts, len(res1.Errors))
	for _, e := range res1.Errors {
		t.Logf("  sync note: %s", e)
	}
	if res1.FilesScanned == 0 || res1.NewPartsAdded == 0 {
		t.Fatalf("expected non-zero files & parts imported, got %+v", res1)
	}

	// 2. Second (incremental) sync must be idempotent and ultra-fast.
	t1 := time.Now()
	res2, err := syncExcelMasterlist(ctx, store, workDir, []string{excelDir}, nil, false)
	d2 := time.Since(t1)
	if err != nil {
		t.Fatalf("incremental sync failed: %v", err)
	}
	t.Logf("INCREMENTAL SYNC: elapsed=%v added=%d updated=%d unchanged=%d",
		d2, res2.NewPartsAdded, res2.UpdatedParts, res2.UnchangedParts)
	if res2.NewPartsAdded != 0 || res2.UpdatedParts != 0 || res2.UnchangedParts != res1.NewPartsAdded {
		t.Errorf("incremental sync mismatch: added=%d updated=%d unchanged=%d (want 0/0/%d)",
			res2.NewPartsAdded, res2.UpdatedParts, res2.UnchangedParts, res1.NewPartsAdded)
	}

	// 3. LoadAll & verify summary + books + discontinued parts.
	t2 := time.Now()
	parts, books, summary, err := store.LoadAll(ctx)
	d3 := time.Since(t2)
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}
	disc := 0
	for _, p := range parts {
		if p.Discontinued {
			disc++
		}
	}
	t.Logf("LOAD ALL: elapsed=%v parts=%d books=%d sheets=%d active=%d inactive=%d historical=%d discontinued=%d",
		d3, len(parts), len(books), summary.Sheets, summary.Active, summary.Inactive, summary.Historical, disc)
	if len(parts) != res1.NewPartsAdded {
		t.Errorf("LoadAll parts=%d, want %d", len(parts), res1.NewPartsAdded)
	}

	// 4. Scan real PDF library + verify caching + BHS matching.
	t3 := time.Now()
	scanner := NewPDFScanner(workDir, []string{pdfDir})
	scanner.Scan()
	d4 := time.Since(t3)
	t.Logf("PDF SCAN: elapsed=%v count=%d", d4, scanner.Count())
	if scanner.Count() == 0 {
		t.Fatalf("expected PDFs in %s", pdfDir)
	}

	// Reload from cache.
	t4 := time.Now()
	cached := NewPDFScanner(workDir, []string{pdfDir})
	d5 := time.Since(t4)
	t.Logf("PDF CACHE LOAD: elapsed=%v count=%d fromCache=%v", d5, cached.Count(), cached.FromCache())
	if !cached.FromCache() || cached.Count() != scanner.Count() {
		t.Errorf("PDF cache reload failed: count=%d fromCache=%v", cached.Count(), cached.FromCache())
	}

	// Match all parts against PDFs.
	t5 := time.Now()
	matchedParts := 0
	for _, p := range parts {
		if cached.HasMatch(p.BHSNo) {
			matchedParts++
		}
	}
	d6 := time.Since(t5)
	t.Logf("PDF MATCH ALL %d PARTS: elapsed=%v matched=%d", len(parts), d6, matchedParts)
	if matchedParts == 0 {
		t.Errorf("expected >0 parts to match PDFs in %s", pdfDir)
	}

	// 5. Render real data in MyGo 1.0 UI Tester and exercise search & filtering.
	a := newApp(filepath.Join(workDir, "test.db"), "", false)
	a.loading = false
	a.pdfScanner = cached
	a.applyLoaded(parts, books, summary, 0, "", "")

	t6 := time.Now()
	tt := ui.NewTester(a.view, 1360, 860)
	d7 := time.Since(t6)
	t.Logf("UI FIRST FRAME (%d parts, %d books): elapsed=%v", len(parts), len(books), d7)
	if !tt.HasText("Masterlist") || !tt.HasText("全部") {
		t.Errorf("UI missing expected header texts")
	}

	// Search by synonym + BHS.
	t7 := time.Now()
	a.query = "断路器"
	a.refreshResults(0)
	d8 := time.Since(t7)
	t.Logf("SEARCH '断路器': elapsed=%v hits=%d", d8, len(a.results))
	if len(a.results) == 0 {
		t.Errorf("expected hits for '断路器'")
	}

	// Filter datasheet-only.
	t8 := time.Now()
	a.query = ""
	a.filterTypes = 1
	a.refreshResults(0)
	d9 := time.Since(t8)
	t.Logf("FILTER DATASHEET ONLY: elapsed=%v hits=%d", d9, len(a.results))
	if len(a.results) != matchedParts {
		t.Errorf("datasheet filter hits=%d, want %d", len(a.results), matchedParts)
	}

	// Optional real EPLAN + SAP enrichment verification.
	if epFile, sapFile := os.Getenv("MASTERLIST_TEST_EPLAN"), os.Getenv("MASTERLIST_TEST_SAP"); epFile != "" || sapFile != "" {
		te0 := time.Now()
		est, err := syncEnrichmentWorkbooks(ctx, store, workDir, epFile, sapFile, false)
		de1 := time.Since(te0)
		if err != nil {
			t.Fatalf("syncEnrichmentWorkbooks failed: %v", err)
		}
		t.Logf("EPLAN/SAP SYNC: elapsed=%v eplan=%d sap=%d merged=%d errs=%d", de1, est.EplanRows, est.SAPRows, est.Merged, len(est.Errors))

		te1 := time.Now()
		est2, err := syncEnrichmentWorkbooks(ctx, store, workDir, epFile, sapFile, false)
		de2 := time.Since(te1)
		t.Logf("EPLAN/SAP INCREMENTAL SKIP: elapsed=%v skipped=%v", de2, est2.Skipped)
		if err != nil || !est2.Skipped {
			t.Errorf("expected incremental enrichment skip, got skipped=%v err=%v", est2.Skipped, err)
		}

		te2 := time.Now()
		eParts, eBooks, eSum, err := store.LoadAll(ctx)
		de3 := time.Since(te2)
		if err != nil {
			t.Fatalf("LoadAll with enrichment failed: %v", err)
		}
		riskCnt, enrichedCnt := 0, 0
		for _, p := range eParts {
			if p.Enrich != nil {
				enrichedCnt++
			}
			if sapRiskWarning(p) != "" {
				riskCnt++
			}
		}
		a.store = store
		a.applyLoaded(eParts, eBooks, eSum, 0, "", "")
		t.Logf("LOAD WITH ENRICHMENT: elapsed=%v enriched=%d/%d sapRisks=%d extLibrary=%d",
			de3, enrichedCnt, len(eParts), riskCnt, a.extCountSig.Peek())
		if enrichedCnt == 0 || a.extCountSig.Peek() == 0 {
			t.Errorf("expected enriched Masterlist parts and extended library, got enriched=%d ext=%d", enrichedCnt, a.extCountSig.Peek())
		}
		tt.Frame()
	}

	// Open settings and file list dialogs in UI Tester.
	a.openDatasheetSettings()
	tt.Frame()
	a.datasheetModalOpen = false
	a.settingsOpenSig.Set(false)
	a.openFileList()
	tt.Frame()
	if !tt.HasText("数据手册") {
		t.Errorf("file list dialog did not render")
	}

	if shotDir := os.Getenv("MASTERLIST_SHOT_DIR"); shotDir != "" {
		a.fileListOpenSig.Set(false)
		registerAppFonts(workDir)
		initHeadingDict(workDir)
		_ = os.MkdirAll(shotDir, 0o755)
		saveShot := func(name string) {
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			img := tt.Image()
			f, err := os.Create(filepath.Join(shotDir, name))
			if err != nil {
				t.Errorf("create shot %s: %v", name, err)
				return
			}
			_ = png.Encode(f, img)
			_ = f.Close()
		}
		tt.SetScale(1.5)
		a.query, a.filterTypes = "", 0
		a.querySig.Set("")
		a.cfg.SplitTechParams = true
		a.splitTechSig.Set(true)
		a.cfg.Theme = "light"
		a.setColorTheme("coloros")
		a.setSurfaceStyle("frost")
		a.setListDensity("compact")
		// Select a multi-sheet workbook & part with comma-separated tech params (e.g. 851279419: 5-5.2mm, White, Plain).
		multiIdx := -1
		for i, b := range a.books {
			if len(b.Sheets) >= 6 {
				multiIdx = i
				break
			}
		}
		if multiIdx >= 0 {
			a.selectWorkbook(multiIdx)
		} else {
			a.selectWorkbook(-1)
		}
		var commaID int64
		for _, p := range a.results {
			if p.Enrich != nil && len(splitCommaParams(p.Enrich.EplanAllTech())) >= 2 {
				commaID = p.ID
				break
			}
		}
		if commaID != 0 {
			a.selectedIDSig.Set(commaID)
		}
		saveShot("coloros-liquid-light.png")

		// HarmonyOS Light Field (Light) with comma-split tech params & bilingual heading.
		a.selectWorkbook(-1)
		a.setColorTheme("harmony")
		var longCommaID int64
		for _, p := range a.results {
			if p.Enrich != nil && len(splitCommaParams(p.Enrich.EplanAllTech())) >= 2 && strings.TrimSpace(p.Manufacturer) != "" {
				longCommaID = p.ID
				break
			}
		}
		if longCommaID != 0 {
			a.selectedIDSig.Set(longCommaID)
		}
		saveShot("harmony-light-field.png")

		// HarmonyOS Light Field (Dark) with SAP 99 red status & follow-up jump.
		a.cfg.Theme = "dark"
		a.setColorTheme("harmony")
		var blockedID int64
		for _, p := range a.results {
			if p.Enrich != nil && p.Enrich.IsSAPBlocked() && p.Enrich.SAPFollowUp != "" {
				blockedID = p.ID
				break
			}
		}
		if blockedID != 0 {
			a.selectedIDSig.Set(blockedID)
		}
		saveShot("harmony-dark-field.png")

		// Settings dialog showing all 6 themes (3x2 grid) & new comma-split toggle.
		a.cfg.Theme = "light"
		a.setColorTheme("coloros")
		a.openDatasheetSettings()
		saveShot("settings-v9.png")
		a.datasheetModalOpen = false
		a.settingsOpenSig.Set(false)
	}
}
