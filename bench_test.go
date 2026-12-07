package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xuri/excelize/v2"
)

func makeBenchParts(n int) []*Part {
	mfrs := []string{"WAGO", "Siemens", "Schneider", "Finder", "Phoenix", "Weidmuller", "ABB", "Omron"}
	cats := []string{"Accessories", "Circuit Breaker", "Relay & Contactor", "DC Power Supply Unit", "Terminal Block", "Sensor"}
	statuses := []string{"active", "active", "active", "inactive", "obsolete"}
	parts := make([]*Part, n)
	for i := range n {
		bhs := fmt.Sprintf("%09d", 100000000+i)
		p := &Part{
			ID:            int64(i + 1),
			BHSNo:         bhs,
			DescriptionCN: fmt.Sprintf("断路器端子继电器元件 %d", i),
			DescriptionEN: fmt.Sprintf("Circuit Breaker Terminal Relay Part %d", i),
			Spec:          fmt.Sprintf("24VDC / %dA", i%64+1),
			Manufacturer:  mfrs[i%len(mfrs)],
			OrderNo:       fmt.Sprintf("ORD-%06d", i),
			Category:      cats[i%len(cats)],
			Subcategory:   fmt.Sprintf("Sheet%d", i%8),
			Unit:          "个",
			Status:        statuses[i%len(statuses)],
			Origin:        "import",
			SourceFile:    fmt.Sprintf("Master E-list_%s.xlsx", cats[i%len(cats)]),
			SourceSheet:   fmt.Sprintf("Sheet%d", i%8),
			SourceRow:     int64(i + 2),
		}
		p.SearchText = partSearchText(p)
		parts[i] = p
	}
	return parts
}

func makeBenchPDFScanner(b *testing.B, n int) *PDFScanner {
	b.Helper()
	files := make([]PDFFile, n)
	for i := range n {
		bhs := fmt.Sprintf("%09d", 100000000+(i/2))
		files[i] = PDFFile{
			Name:     fmt.Sprintf("%s_V%d_EN.pdf", bhs, i%3),
			FullPath: fmt.Sprintf(`D:\Datasheets\Dir%02d\%s_V%d_EN.pdf`, i%20, bhs, i%3),
			Size:     int64(4096 + (i%5)*1024),
			ModTime:  1700000000000000000,
			Dir:      fmt.Sprintf(`D:\Datasheets\Dir%02d`, i%20),
			Root:     `D:\Datasheets`,
		}
	}
	s := NewPDFScanner(b.TempDir(), nil)
	s.files = files
	s.nameLower = lowerNames(files)
	s.grams = buildTrigramIndex(s.nameLower)
	s.haveIndex = true
	return s
}

func BenchmarkSyncExcelMasterlist(b *testing.B) {
	dir := b.TempDir()
	excelPath := filepath.Join(dir, "Master E-list_Benchmark.xlsx")
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Terminal")
	header := []any{"BHS Part No.", "Description CN", "Description EN", "Specification", "Manufacture", "ID No.", "Unit"}
	_ = f.SetSheetRow("Terminal", "A1", &header)
	const rowCount = 400
	for i := range rowCount {
		row := []any{
			fmt.Sprintf("%09d", 100000000+i),
			fmt.Sprintf("端子元件 %d", i),
			fmt.Sprintf("Terminal Part %d", i),
			fmt.Sprintf("2.5mm2 / %dA", i%32+1),
			"WAGO",
			fmt.Sprintf("2002-%04d", i),
			"PC",
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		_ = f.SetSheetRow("Terminal", cell, &row)
	}
	if err := f.SaveAs(excelPath); err != nil {
		b.Fatal(err)
	}
	_ = f.Close()

	seedData, err := os.ReadFile(filepath.Join("data", "masterlist.db"))
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		workDir := b.TempDir()
		dbPath := filepath.Join(workDir, "bench.db")
		if err := os.WriteFile(dbPath, seedData, 0o644); err != nil {
			b.Fatal(err)
		}
		store, err := OpenStore(context.Background(), dbPath)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()

		res, err := syncExcelMasterlist(context.Background(), store, workDir, []string{dir}, nil, false)
		if err != nil {
			b.Fatal(err)
		}
		if res.NewPartsAdded != rowCount {
			b.Fatalf("added=%d, want %d", res.NewPartsAdded, rowCount)
		}

		b.StopTimer()
		_ = store.Close()
	}
}

func BenchmarkSyncExcelIncremental(b *testing.B) {
	dir := b.TempDir()
	excelPath := filepath.Join(dir, "Master E-list_Benchmark.xlsx")
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Terminal")
	header := []any{"BHS Part No.", "Description CN", "Description EN", "Specification", "Manufacture", "ID No.", "Unit"}
	_ = f.SetSheetRow("Terminal", "A1", &header)
	const rowCount = 400
	for i := range rowCount {
		row := []any{
			fmt.Sprintf("%09d", 100000000+i),
			fmt.Sprintf("端子元件 %d", i),
			fmt.Sprintf("Terminal Part %d", i),
			fmt.Sprintf("2.5mm2 / %dA", i%32+1),
			"WAGO",
			fmt.Sprintf("2002-%04d", i),
			"PC",
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		_ = f.SetSheetRow("Terminal", cell, &row)
	}
	if err := f.SaveAs(excelPath); err != nil {
		b.Fatal(err)
	}
	_ = f.Close()

	seedData, err := os.ReadFile(filepath.Join("data", "masterlist.db"))
	if err != nil {
		b.Fatal(err)
	}
	workDir := b.TempDir()
	dbPath := filepath.Join(workDir, "bench.db")
	if err := os.WriteFile(dbPath, seedData, 0o644); err != nil {
		b.Fatal(err)
	}
	store, err := OpenStore(context.Background(), dbPath)
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	if _, err := syncExcelMasterlist(context.Background(), store, workDir, []string{dir}, nil, false); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := syncExcelMasterlist(context.Background(), store, workDir, []string{dir}, nil, false)
		if err != nil {
			b.Fatal(err)
		}
		if res.UnchangedParts != rowCount {
			b.Fatalf("unchanged=%d, want %d", res.UnchangedParts, rowCount)
		}
	}
}

func BenchmarkRefreshResults5000(b *testing.B) {
	a := newApp("data/masterlist.db", "断路器 wago", false)
	a.loading = false
	a.parts = makeBenchParts(5000)
	a.sortLabel = "零件号"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.refreshResults(0)
		if len(a.results) == 0 {
			b.Fatal("expected matches for 断路器 wago")
		}
	}
}

func BenchmarkPDFSearchAndMatch10000(b *testing.B) {
	s := makeBenchPDFScanner(b, 10000)
	b.Run("FindForBHS_Uncached", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			s.mu.Lock()
			clear(s.matchCache)
			s.mu.Unlock()
			_ = s.FindForBHS("100002500")
		}
	})
	b.Run("DedupedGroupCount", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = s.DedupedGroupCount("100002500")
		}
	})
	b.Run("SearchPDFs", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = s.SearchPDFs("100002500")
		}
	})
}

func BenchmarkUIFrame5000(b *testing.B) {
	a := newApp("data/masterlist.db", "", false)
	a.loading = false
	a.parts = makeBenchParts(5000)
	a.summary = Summary{Total: 5000, Files: 6, Sheets: 48}
	a.refreshResults(0)
	tt := ui.NewTester(a.view, 1280, 760)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}
