package main

import (
	"context"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xuri/excelize/v2"
)

func TestPDFScannerRecursiveAndCache(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "manuals")
	sub := filepath.Join(root, "2024", "breakers")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		filepath.Join(root, "100200300_A.pdf"),
		filepath.Join(sub, "100200301_B.pdf"),
		filepath.Join(sub, "notes.txt"),
	} {
		if err := os.WriteFile(f, []byte("pdf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scanner := NewPDFScanner(tmp, []string{"manuals"})
	scanner.Scan()
	if scanner.Count() != 2 {
		t.Fatalf("expected 2 recursive PDFs, got %d", scanner.Count())
	}
	if !scanner.HasIndex() || scanner.FromCache() {
		t.Fatalf("expected a fresh persisted index, cache=%v index=%v", scanner.FromCache(), scanner.HasIndex())
	}
	for _, st := range scanner.Status() {
		if !st.Exists || st.Count != 2 {
			t.Errorf("status %+v expected to exist with 2 files", st)
		}
	}

	// A new scanner over the same roots reads the index instead of walking.
	again := NewPDFScanner(tmp, []string{"manuals"})
	if !again.HasIndex() || !again.FromCache() {
		t.Fatalf("expected the second scanner to load the cached index")
	}
	if again.Count() != 2 {
		t.Errorf("cached index has %d files, want 2", again.Count())
	}
	if got := again.FindForBHS("100200301"); len(got) != 1 {
		t.Errorf("cached index lost the nested file: %d matches", len(got))
	}
}

func TestPDFScannerOfflineRootKeepsCache(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "manuals")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "100300400_A.pdf"), []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	share := filepath.Join(tmp, "gone-share") // never created: an offline root
	scanner := NewPDFScanner(tmp, []string{"manuals", share})
	scanner.Scan()
	if scanner.Count() != 1 {
		t.Fatalf("expected 1 file, got %d", scanner.Count())
	}

	// Remove the local root: everything is unreachable now, and the scan
	// must keep the cached entries instead of emptying the library.
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	scanner.Scan()
	if scanner.Count() != 1 {
		t.Fatalf("a scan that reached no root dropped the cache: %d files left", scanner.Count())
	}
	statuses := scanner.Status()
	if len(statuses) != 2 || statuses[0].Exists {
		t.Errorf("unexpected statuses after offline scan: %+v", statuses)
	}
}

func TestPDFScannerSyncFileListMerge(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "manuals")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(root, "100400500_A.pdf")
	if err := os.WriteFile(first, []byte("pdf-one"), 0o644); err != nil {
		t.Fatal(err)
	}
	scanner := NewPDFScanner(tmp, []string{"manuals"})
	scanner.Scan()

	second := filepath.Join(root, "100400501_B.pdf")
	if err := os.WriteFile(second, []byte("pdf-two"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, removed, kept, err := scanner.SyncFileList()
	if err != nil {
		t.Fatal(err)
	}
	if added != 1 || removed != 0 || kept != 0 {
		t.Errorf("sync added=%d removed=%d kept=%d, want 1/0/0", added, removed, kept)
	}
	if scanner.Count() != 2 {
		t.Errorf("sync left %d files, want 2", scanner.Count())
	}
	if got := scanner.FindForBHS("100400501"); len(got) != 1 || got[0].Name != "100400501_B.pdf" {
		t.Errorf("new file not matchable: %+v", got)
	}
}

func TestPDFScannerDedupesSameSize(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "manuals")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// Same number, same size: one document found twice.
	body := []byte("identical-bytes")
	for _, name := range []string{"100500600_EN.pdf", "100500600_CN.pdf"} {
		if err := os.WriteFile(filepath.Join(root, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "100500600_full.pdf"), []byte("longer manual body"), 0o644); err != nil {
		t.Fatal(err)
	}
	scanner := NewPDFScanner(tmp, []string{"manuals"})
	scanner.Scan()
	matches := scanner.FindForBHS("100500600")
	if len(matches) != 2 {
		t.Fatalf("expected 2 distinct manuals after size dedupe, got %d (%+v)", len(matches), matches)
	}
	if hidden := scanner.DedupedGroupCount("100500600"); hidden != 1 {
		t.Errorf("expected 1 hidden duplicate, got %d", hidden)
	}
}

func TestSortAndFilter(t *testing.T) {
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.summary = Summary{Total: 3}
	a.parts = []*Part{
		{ID: 1, BHSNo: "B002", DescriptionCN: "端子", Manufacturer: "WAGO", Category: "Accessories", Spec: "2.5mm", Status: "active", SourceFile: "A.xlsx", SourceSheet: "S1", SourceRow: 1},
		{ID: 2, BHSNo: "A001", DescriptionCN: "电源", Manufacturer: "Siemens", Category: "DC Power Supply Unit", Spec: "24V", Status: "inactive", SourceFile: "A.xlsx", SourceSheet: "S1", SourceRow: 2},
		{ID: 3, BHSNo: "C003", DescriptionCN: "风扇", Manufacturer: "WAGO", Category: "Fan", Spec: "12V", Status: "active", SourceFile: "B.xlsx", SourceSheet: "S2", SourceRow: 3},
	}
	a.refreshResults(0)
	if len(a.results) != 3 {
		t.Fatalf("want 3 results, got %d", len(a.results))
	}

	// Default sort is BHS descending.
	if a.results[0].BHSNo != "C003" {
		t.Errorf("default BHS descending sort starts with %s, want C003", a.results[0].BHSNo)
	}

	// Sorting by BHS number, both directions.
	a.setSort("零件号")
	a.setSortDesc(false)
	if a.results[0].BHSNo != "A001" {
		t.Errorf("ascending BHS sort starts with %s", a.results[0].BHSNo)
	}
	a.setSortDesc(true)
	if a.results[0].BHSNo != "C003" {
		t.Errorf("descending BHS sort starts with %s", a.results[0].BHSNo)
	}

	// Filtering by manufacturer keeps the WAGO parts.
	a.setSortDesc(false)
	a.filterMfr = "WAGO"
	a.refreshResults(0)
	if len(a.results) != 2 {
		t.Fatalf("manufacturer filter gave %d results, want 2", len(a.results))
	}
	a.filterMfr = ""

	// Filtering by category uses the stored category name.
	a.filterCategory = "Fan"
	a.refreshResults(0)
	if len(a.results) != 1 || a.results[0].ID != 3 {
		t.Fatalf("category filter gave %+v", a.results)
	}
	a.filterCategory = ""

	// Status filter: inactive only ("停用" is index 2 of filterStatusOptions).
	a.filterStatus = 2
	a.refreshResults(0)
	if len(a.results) != 1 || a.results[0].Status != "inactive" {
		t.Fatalf("status filter gave %+v", a.results)
	}
	a.clearFilters()
	if len(a.results) != 3 || a.filterActive() {
		t.Fatalf("clearFilters left %d results, active=%v", len(a.results), a.filterActive())
	}
}

func TestSearchTokenSynonyms(t *testing.T) {
	tokens := expandQueryToken("断路器")
	if len(tokens) < 2 {
		t.Fatalf("expected synonyms for 断路器, got %v", tokens)
	}
	if slices.Contains(expandQueryToken("100917800"), "breaker") {
		t.Errorf("a plain part number must not gain synonyms")
	}
}

func TestSettingsPersistToggles(t *testing.T) {
	tmp := t.TempDir()
	cfg := defaultConfig()
	cfg.TrayEnabled = true
	cfg.CloseToTray = true
	cfg.ReadOnlyPDF = true
	cfg.SortMode = SortName
	cfg.SortDesc = true
	cfg.ManufacturerFilter = "WAGO"
	if err := saveConfig(tmp, cfg); err != nil {
		t.Fatal(err)
	}
	loaded := loadConfig(tmp)
	if !loaded.TrayEnabled || !loaded.CloseToTray || !loaded.ReadOnlyPDF {
		t.Errorf("booleans lost on reload: %+v", loaded)
	}
	if loaded.SortMode != SortName || !loaded.SortDesc || loaded.ManufacturerFilter != "WAGO" {
		t.Errorf("list options lost on reload: %+v", loaded)
	}

	// A config written before these keys existed keeps the tray on.
	legacy := []byte(`{"theme":"light","datasheet_paths":["pdfs"]}`)
	if err := os.WriteFile(filepath.Join(tmp, "config.json"), legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	legacyCfg := loadConfig(tmp)
	if !legacyCfg.TrayEnabled || !legacyCfg.CloseToTray {
		t.Errorf("legacy config turned the tray off: %+v", legacyCfg)
	}
	if legacyCfg.Theme != "light" || len(legacyCfg.DatasheetPaths) != 1 {
		t.Errorf("legacy config not read: %+v", legacyCfg)
	}

	// An explicit false in the file is respected.
	explicit := []byte(`{"tray_enabled":false,"close_to_tray":false}`)
	if err := os.WriteFile(filepath.Join(tmp, "config.json"), explicit, 0o644); err != nil {
		t.Fatal(err)
	}
	offCfg := loadConfig(tmp)
	if offCfg.TrayEnabled || offCfg.CloseToTray {
		t.Errorf("explicit false ignored: %+v", offCfg)
	}
}

func TestReadOnlyCopy(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "100600700_manual.pdf")
	body := []byte("%PDF-1.4 test body")
	if err := os.WriteFile(src, body, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "prog")
	copyPath, err := copyReadOnlyPDF(dir, src)
	if err != nil {
		t.Fatal(err)
	}
	if copyPath == src {
		t.Fatalf("read-only mode must open a copy, not the library file")
	}
	copied, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(body) {
		t.Errorf("the copy differs from the source")
	}
	if !strings.Contains(filepath.Base(copyPath), "只读") {
		t.Errorf("copy name %q should say it is read-only", filepath.Base(copyPath))
	}

	// Opening again reuses the copy instead of copying once more.
	again, err := copyReadOnlyPDF(dir, src)
	if err != nil {
		t.Fatal(err)
	}
	if again != copyPath {
		t.Errorf("second copy path %s differs from %s", again, copyPath)
	}

	// A changed source produces a fresh copy.
	if err := os.WriteFile(src, append(body, []byte(" v2")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(src, time.Now().Add(time.Minute), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	updated, err := copyReadOnlyPDF(dir, src)
	if err != nil {
		t.Fatal(err)
	}
	if updated == copyPath {
		t.Errorf("a changed source reused the stale copy")
	}
}

func TestResolveScanRootNetworkAndVars(t *testing.T) {
	tmp := t.TempDir()
	s := NewPDFScanner(tmp, nil)
	if got := s.resolveScanRoot(`\\server\share\pdf`); got != `\\server\share\pdf` {
		t.Errorf("UNC path resolved to %q", got)
	}
	if got := s.resolveScanRoot(`Z:\manuals`); got != `Z:\manuals` {
		t.Errorf("mapped drive resolved to %q", got)
	}
	t.Setenv("BHS_PDF_ROOT", filepath.Join(tmp, "root"))
	if got := s.resolveScanRoot(`%BHS_PDF_ROOT%\sub`); got != filepath.Join(tmp, "root", "sub") {
		t.Errorf("env var path resolved to %q", got)
	}
}

func TestDefaultSortAndPureLetterBHSExclusion(t *testing.T) {
	cfg := defaultConfig()
	if cfg.SortMode != SortBHS || !cfg.SortDesc {
		t.Fatalf("default config sort = (%q, desc=%v), want (%q, desc=true)", cfg.SortMode, cfg.SortDesc, SortBHS)
	}

	// Pure-letter BHS values must be rejected by cleanBHS and isPureLetterBHS.
	for _, bad := range []string{"TBD", "N/A", "Spare", "ABC-DEF", "None"} {
		if !isPureLetterBHS(bad) {
			t.Errorf("isPureLetterBHS(%q) = false, want true", bad)
		}
		if got := cleanBHS(bad); got != "" {
			t.Errorf("cleanBHS(%q) = %q, want empty", bad, got)
		}
	}
	for _, good := range []string{"166325830", "A001", "BHS-1002", "171636"} {
		if isPureLetterBHS(good) {
			t.Errorf("isPureLetterBHS(%q) = true, want false", good)
		}
		if got := cleanBHS(good); got == "" {
			t.Errorf("cleanBHS(%q) unexpectedly rejected", good)
		}
	}

	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.parts = []*Part{
		{ID: 1, BHSNo: "171636", DescriptionCN: "老零件", Status: "active"},
		{ID: 2, BHSNo: "166325830", DescriptionCN: "新零件", Status: "active"},
		{ID: 3, BHSNo: "100917800", DescriptionCN: "中零件", Status: "active"},
		{ID: 4, BHSNo: "TBD", DescriptionCN: "纯字母应排除", Status: "active"},
		{ID: 5, BHSNo: "SPARE-PART", DescriptionCN: "纯字母带连字符应排除", Status: "active"},
		{ID: 6, BHSNo: "", DescriptionCN: "空编号放末尾", Status: "active"},
	}
	for _, p := range a.parts {
		p.prepare()
	}
	a.refreshResults(0)

	if len(a.results) != 4 {
		t.Fatalf("expected 4 results after excluding pure-letter BHS, got %d", len(a.results))
	}
	wantOrder := []string{"166325830", "100917800", "171636", ""}
	for i, want := range wantOrder {
		if a.results[i].BHSNo != want {
			t.Errorf("result[%d] BHSNo = %q, want %q", i, a.results[i].BHSNo, want)
		}
	}
}

func TestFuzzySearchAccuracy(t *testing.T) {
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.parts = []*Part{
		{ID: 1, BHSNo: "100917800", DescriptionCN: "断路器", DescriptionEN: "Miniature Circuit Breaker", Spec: "3RV2011-1AA10", Manufacturer: "Siemens", Remark: "ref 2002-6301", Status: "active"},
		{ID: 2, BHSNo: "166325830", DescriptionCN: "接线端子", DescriptionEN: "Terminal Block", Spec: "2002-6301", OrderNo: "2002-6301", Manufacturer: "WAGO", Status: "active"},
		{ID: 3, BHSNo: "100500600", DescriptionCN: "交流接触器", DescriptionEN: "AC Contactor 24VDC", Spec: "3RT2015-1BB41", Manufacturer: "Siemens", Status: "active"},
		{ID: 4, BHSNo: "100200300", DescriptionCN: "开关电源", DescriptionEN: "DC Power Supply 24V", Spec: "ABL2REM24045H", Manufacturer: "Schneider", Status: "active"},
	}
	for _, p := range a.parts {
		p.prepare()
	}
	a.store = &Store{} // nil index triggers full scan; also test with trigram index below

	// 1. Separator-normalized spec match ranks exact spec #1 above notes mention.
	a.query = "20026301"
	a.refreshResults(0)
	if len(a.results) == 0 || a.results[0].BHSNo != "166325830" {
		t.Fatalf("query 20026301 top result = %+v, want 166325830", a.results)
	}

	// 2. Typo tolerance (Damerau-Levenshtein) finds Siemens and Schneider.
	a.query = "simens 接触器"
	a.refreshResults(0)
	if len(a.results) == 0 || a.results[0].BHSNo != "100500600" {
		t.Fatalf("query 'simens 接触器' top result = %+v, want 100500600", a.results)
	}
	a.query = "schnider"
	a.refreshResults(0)
	if len(a.results) == 0 || a.results[0].BHSNo != "100200300" {
		t.Fatalf("query 'schnider' top result = %+v, want 100200300", a.results)
	}

	// 3. Synonym match: "mcb" matches "断路器" / "Miniature Circuit Breaker".
	a.query = "mcb"
	a.refreshResults(0)
	if len(a.results) == 0 || a.results[0].BHSNo != "100917800" {
		t.Fatalf("query 'mcb' top result = %+v, want 100917800", a.results)
	}

	// 4. Exact BHS number always ranks #1.
	a.query = "100917800"
	a.refreshResults(0)
	if len(a.results) == 0 || a.results[0].BHSNo != "100917800" {
		t.Fatalf("query '100917800' top result = %+v, want 100917800", a.results)
	}
}

func TestComputeColumnWidths(t *testing.T) {
	parts := []*Part{
		{BHSNo: "166325830", DescriptionCN: "微型断路器 3P 16A", Spec: "3RV2011-1AA10", Manufacturer: "Siemens", SourceSheet: "Circuit Breaker"},
		{BHSNo: "100917800", DescriptionCN: "交流接触器 24VDC", Spec: "3RT2015-1BB41", Manufacturer: "Schneider Electric", SourceSheet: "Contactor"},
	}
	narrow := computeColumnWidths(720, parts)
	std := computeColumnWidths(1100, parts)
	wide := computeColumnWidths(1600, parts)

	for i, w := range std {
		if w <= 0 {
			t.Fatalf("std col[%d] width = %v, want > 0", i, w)
		}
	}
	if !(narrow[1] <= std[1] && std[1] < wide[1]) {
		t.Errorf("name column should grow with viewport: narrow=%v std=%v wide=%v", narrow[1], std[1], wide[1])
	}
	if !(narrow[2] <= std[2] && std[2] < wide[2]) {
		t.Errorf("spec column should grow with viewport: narrow=%v std=%v wide=%v", narrow[2], std[2], wide[2])
	}
}

func TestFuzzySearchMatchHighlightsAndBadges(t *testing.T) {
	var noStyle s.Attr
	textsWithStyle := func(spans []ui.Span, want s.Attr) []string {
		var out []string
		for _, sp := range spans {
			if sp.Style == want {
				out = append(out, sp.Text)
			}
		}
		return out
	}

	// 1. Exact vs Fuzzy highlight separation.
	if sp := highlightSpans("Siemens 断路器", nil, nil, stMatchExact, stMatchFuzzy); len(sp) != 1 || sp[0].Style != noStyle {
		t.Fatalf("empty tokens must return single unstyled span, got %+v", sp)
	}
	// Direct / separator-normalized match uses stMatchExact.
	spNorm := highlightSpans("2002-6301 端子", parseQueryTokens("20026301"), nil, stMatchExact, stMatchFuzzy)
	if hi := textsWithStyle(spNorm, stMatchExact); !slices.Equal(hi, []string{"2002-6301"}) {
		t.Errorf("separator-normalized exact highlight = %v, want [2002-6301]", hi)
	}
	if hi := textsWithStyle(spNorm, stMatchFuzzy); len(hi) != 0 {
		t.Errorf("separator-normalized should not use fuzzy style, got %v", hi)
	}
	// Synonym match uses stMatchFuzzy.
	spSyn := highlightSpans("微型断路器 3P", parseQueryTokens("mcb"), []string{"断路器"}, stMatchExact, stMatchFuzzy)
	if hi := textsWithStyle(spSyn, stMatchFuzzy); !slices.Equal(hi, []string{"断路器"}) {
		t.Errorf("synonym fuzzy highlight = %v, want [断路器]", hi)
	}
	// Typo + exact mixed in the same string: "simens 接触器" highlights Siemens (fuzzy) and 接触器 (exact).
	spMix := highlightSpans("Siemens 交流接触器", parseQueryTokens("simens 接触器"), []string{"siemens"}, stMatchExact, stMatchFuzzy)
	if hi := textsWithStyle(spMix, stMatchExact); !slices.Equal(hi, []string{"接触器"}) {
		t.Errorf("mixed exact highlight = %v, want [接触器]", hi)
	}
	if hi := textsWithStyle(spMix, stMatchFuzzy); !slices.Equal(hi, []string{"Siemens"}) {
		t.Errorf("mixed fuzzy highlight = %v, want [Siemens]", hi)
	}
	// Subsequence match uses stMatchFuzzy.
	spSub := highlightSpans("3RV2011-1AA10", parseQueryTokens("3r211"), nil, stMatchExact, stMatchFuzzy)
	if hi := textsWithStyle(spSub, stMatchFuzzy); len(hi) == 0 {
		t.Errorf("subsequence highlight expected non-empty fuzzy spans for 3r211 in 3RV2011-1AA10")
	}

	// 2. Match badges and tooltips for direct, synonym, typo, and hidden-field hits.
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.parts = []*Part{
		{ID: 1, BHSNo: "100917800", DescriptionCN: "断路器", DescriptionEN: "Miniature Circuit Breaker", Spec: "3RV2011-1AA10", OrderNo: "ORD-998877", Manufacturer: "Siemens", Remark: "防爆专用批次", Status: "active"},
		{ID: 2, BHSNo: "100500600", DescriptionCN: "交流接触器", DescriptionEN: "AC Contactor 24VDC", Spec: "3RT2015-1BB41", Manufacturer: "Siemens", Status: "active"},
	}
	for _, p := range a.parts {
		p.prepare()
	}

	a.query = "3RV2011"
	a.refreshResults(0)
	if mi := a.matchInfo[1]; mi.badgeLabel != "" {
		t.Errorf("direct visible match should not show badge, got %q", mi.badgeLabel)
	}

	a.query = "simens 接触器"
	a.refreshResults(0)
	if mi := a.matchInfo[2]; mi.badgeLabel != "容错" || !strings.Contains(mi.badgeTip, "siemens") {
		t.Errorf("typo match badge = (%q, %q), want (容错, contains siemens)", mi.badgeLabel, mi.badgeTip)
	}

	a.query = "mcb"
	a.refreshResults(0)
	if mi := a.matchInfo[1]; mi.badgeLabel != "同义" || !strings.Contains(mi.badgeTip, "断路器") {
		t.Errorf("synonym match badge = (%q, %q), want (同义, contains 断路器)", mi.badgeLabel, mi.badgeTip)
	}

	a.query = "Miniature"
	a.refreshResults(0)
	if mi := a.matchInfo[1]; mi.badgeLabel != "英文名" || !strings.Contains(mi.badgeTip, "Miniature") {
		t.Errorf("hidden EN name badge = (%q, %q), want (英文名, contains Miniature)", mi.badgeLabel, mi.badgeTip)
	}

	a.query = "ORD-998877"
	a.refreshResults(0)
	if mi := a.matchInfo[1]; mi.badgeLabel != "订货号" {
		t.Errorf("hidden OrderNo badge = %q, want 订货号", mi.badgeLabel)
	}

	a.query = "防爆专用"
	a.refreshResults(0)
	if mi := a.matchInfo[1]; mi.badgeLabel != "备注" {
		t.Errorf("hidden Remark badge = %q, want 备注", mi.badgeLabel)
	}

	// 3. Render in MyGo UI Tester to verify badges, detail panel, and clean layout.
	a.query = "simens 接触器"
	a.refreshResults(0)
	tt := ui.NewTester(a.view, 1360, 860)
	if !tt.HasText("容错") {
		t.Errorf("expected fuzzy match pill '容错' in UI")
	}

	a.query = "Miniature"
	a.refreshResults(0)
	tt.Frame()
	if !tt.HasText("英文名") {
		t.Errorf("expected hidden-field pill '英文名' in UI")
	}

	a.query = ""
	a.refreshResults(0)
	tt.Frame()
	if tt.HasText("英文名") {
		t.Errorf("hidden-field pill should clear after clearing query")
	}
}

func TestLeadingNineBHSDemotion(t *testing.T) {
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.parts = []*Part{
		{ID: 1, BHSNo: "900123456", DescriptionCN: "9开头物料A", Status: "active"},
		{ID: 2, BHSNo: "166325830", DescriptionCN: "最新正常物料", Status: "active"},
		{ID: 3, BHSNo: "990001", DescriptionCN: "9开头物料B", Status: "active"},
		{ID: 4, BHSNo: "100917800", DescriptionCN: "正常物料", Status: "active"},
		{ID: 5, BHSNo: "171636", DescriptionCN: "旧正常物料", Status: "active"},
		{ID: 6, BHSNo: "", DescriptionCN: "空编号", Status: "active"},
	}
	for _, p := range a.parts {
		p.prepare()
	}

	// Default sort (BHS descending): regular numbers desc first, then leading-9 desc, then empty.
	a.refreshResults(0)
	wantDesc := []string{"166325830", "100917800", "171636", "900123456", "990001", ""}
	for i, want := range wantDesc {
		if a.results[i].BHSNo != want {
			t.Errorf("desc[%d] = %q, want %q", i, a.results[i].BHSNo, want)
		}
	}

	// Ascending sort also keeps leading-9 behind regular numbers.
	a.setSortDesc(false)
	wantAsc := []string{"171636", "100917800", "166325830", "990001", "900123456", ""}
	for i, want := range wantAsc {
		if a.results[i].BHSNo != want {
			t.Errorf("asc[%d] = %q, want %q", i, a.results[i].BHSNo, want)
		}
	}
}

func TestExcludedWorkbooksConcretePathHidesSidebarAndPrunes(t *testing.T) {
	exeDir := t.TempDir()
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = exeDir
	a.loading = false

	copyFile := "Master E-list_PLC 的副本.xlsx"
	keepFile := "Master E-list_PLC.xlsx"
	quotedFullPath := `"W:\TD\1_部门资料 Section\TE\2.1_E Parts Database\2.1.2_Master list-总表\Master E-list_PLC 的副本.xlsx"`

	if !isSourceFileExcluded(exeDir, copyFile, nil, []string{quotedFullPath}) {
		t.Fatalf("isSourceFileExcluded failed for quoted concrete path %s", quotedFullPath)
	}
	if isSourceFileExcluded(exeDir, keepFile, nil, []string{quotedFullPath}) {
		t.Fatalf("isSourceFileExcluded must not exclude non-matching %s", keepFile)
	}

	parts := []*Part{
		{ID: 1, BHSNo: "1001", DescriptionCN: "PLC模块", SourceFile: keepFile, SourceSheet: "S1", Status: "active"},
		{ID: 2, BHSNo: "1002", DescriptionCN: "PLC副本模块", SourceFile: copyFile, SourceSheet: "S1", Status: "active"},
	}
	books := []WorkbookInfo{
		{SourceFile: keepFile, Category: "PLC", Count: 1, Sheets: []SheetInfo{{Name: "S1", Count: 1}}},
		{SourceFile: copyFile, Category: "PLC 的副本", Count: 1, Sheets: []SheetInfo{{Name: "S1", Count: 1}}},
	}
	a.applyLoaded(parts, books, Summary{Total: 2, Active: 2, Files: 2, Sheets: 2}, 0, "", "")
	if len(a.books) != 2 || len(a.results) != 2 {
		t.Fatalf("before exclusion: books=%d results=%d, want 2/2", len(a.books), len(a.results))
	}

	// Saving concrete excluded path immediately removes it from left sidebar and results.
	if errMsg := a.savePathsSettings("", "", "", quotedFullPath, ""); errMsg != "" {
		t.Fatalf("savePathsSettings error: %s", errMsg)
	}
	if len(a.books) != 1 || a.books[0].SourceFile != keepFile {
		t.Fatalf("after exclusion: books=%+v, want only %s", a.books, keepFile)
	}
	if len(a.results) != 1 || a.results[0].SourceFile != keepFile {
		t.Fatalf("after exclusion: results=%+v, want only %s", a.results, keepFile)
	}
	if a.summary.Files != 1 || a.summary.Total != 1 {
		t.Errorf("after exclusion: summary=%+v, want Files=1 Total=1", a.summary)
	}
}

func TestOpenExcelPrefersSourceOverLocalCopy(t *testing.T) {
	exeDir := t.TempDir()
	srcDir := t.TempDir()
	fileName := "Master E-list_PLC.xlsx"
	srcPath := filepath.Join(srcDir, fileName)
	if err := os.WriteFile(srcPath, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	localPath := localWorkbookPath(exeDir, fileName)
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, []byte("local-copy"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp("data/masterlist.db", "", false)
	a.exeDir = exeDir
	a.cfg.MasterlistPaths = []string{srcDir}

	got, isSource, err := a.resolveWorkbookForOpen(fileName)
	if err != nil {
		t.Fatalf("resolveWorkbookForOpen error: %v", err)
	}
	if !isSource || !strings.EqualFold(filepath.Clean(got), filepath.Clean(srcPath)) {
		t.Fatalf("got (%q, isSource=%v), want source file %q", got, isSource, srcPath)
	}

	// When source is unavailable, gracefully falls back to local copy.
	a.cfg.MasterlistPaths = []string{filepath.Join(exeDir, "nonexistent")}
	got, isSource, err = a.resolveWorkbookForOpen(fileName)
	if err != nil || isSource || !strings.EqualFold(filepath.Clean(got), filepath.Clean(localPath)) {
		t.Fatalf("offline fallback got (%q, isSource=%v, err=%v), want local copy %q", got, isSource, err, localPath)
	}
}

func TestSmartColumnWidthsDensityAndContentAware(t *testing.T) {
	// Tight laptop viewport (1360 - 228 sidebar - 336 detail = 796px) must fit without horizontal clipping.
	sample := []*Part{
		{BHSNo: "166325830", DescriptionCN: "微型断路器 3P 16A C型带辅助触点", Spec: "3RV2011-1AA10", Manufacturer: "Siemens", SourceSheet: "Circuit Breaker"},
		{BHSNo: "100917800", DescriptionCN: "交流接触器 24VDC 3极", Spec: "3RT2015-1BB41", Manufacturer: "Schneider", SourceSheet: "Contactor"},
	}
	tight := computeColumnWidths(760, sample)
	totalTight := float32(72)
	for _, w := range tight {
		totalTight += w
	}
	if totalTight > 761 {
		t.Errorf("tight 760px viewport overflowed: total row width = %.1f (%v)", totalTight, tight)
	}

	// Content-aware allocation: long Name + short Spec gives Name significantly more space than Spec.
	longNameParts := []*Part{
		{BHSNo: "166325830", DescriptionCN: "工业级高性能可编程逻辑控制器主模块带以太网接口", Spec: "24V", Manufacturer: "WAGO", SourceSheet: "PLC"},
	}
	wLongName := computeColumnWidths(1050, longNameParts)
	if wLongName[1] <= wLongName[2]+80 {
		t.Errorf("expected Name col much wider than short Spec col: name=%.1f spec=%.1f", wLongName[1], wLongName[2])
	}
}

func TestSearchChangeAutoScrollsToTop(t *testing.T) {
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.parts = make([]*Part, 0, 80)
	for i := 1; i <= 80; i++ {
		p := &Part{
			ID:            int64(i),
			BHSNo:         strings.ReplaceAll("100000"+string(rune('0'+i%10)), " ", ""),
			DescriptionCN: "断路器模块",
			Manufacturer:  "Siemens",
			Status:        "active",
		}
		p.prepare()
		a.parts = append(a.parts, p)
	}
	a.refreshResults(0)
	tt := ui.NewTester(a.view, 1360, 860)
	if a.resultListEl != nil {
		a.resultListEl.ScrollTo(60, 0)
		tt.Frame()
	}

	a.query = "Siemens"
	a.refreshResults(0)
	tt.Frame()
	if a.resultSel != 0 {
		t.Errorf("after search change expected resultSel=0, got %d", a.resultSel)
	}
}

func TestEplanSAPEnrichmentAndExtendedLibrary(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	tmp := t.TempDir()

	// Seed 1 active Masterlist part with blank Price/SpareLevel/OrderNo/AlternateNo.
	p1 := &Part{
		BHSNo: "851160675", DescriptionCN: "模拟量输出模块", Spec: "EL4004",
		Category: "PLC", Status: "active", Origin: "import",
		SourceFile: "Master E-list_PLC.xlsx", SourceSheet: "IO",
	}
	if _, err := store.SavePart(ctx, p1, true); err != nil {
		t.Fatal(err)
	}

	// Build minimal EPLAN & SAP Excel files (1 matched part + 1 extended-only replacement part).
	epPath := filepath.Join(tmp, "eplan.xlsx")
	ef := excelize.NewFile()
	ef.SetSheetName("Sheet1", "EplSheet")
	for r, row := range [][]any{
		{"", "Variant", "Group number", "Product grouping", "Part number", "Manufacturer", "Type number", "Order number", "Part: Designation 1 en_US", "Technical characteristics", "Part: Designation 2 en_US", "Part: Designation 3 en_US", "Image file", "Schematic macro", "Graphical macro", "Width", "Height", "Depth"},
		{"1/1", "1", "Common", "1/26/1", "851160675", "Beckhoff", "EL4004", "ORD-EL4004", "Analog output terminal", "0-10V", "4 outputs", "4AO", `$(MD_IMG)\Beckhoff\EL4004.png`, `$(MD_MACROS)\Beckhoff\EL4004.ema`, `$(MD_MACROS)\Beckhoff\EL4004.ema`, 12, 100, 68},
		{"1/2", "1", "Common", "1/26/1", "851216124", "Beckhoff", "EL4004-NEW", "ORD-EL4004-NEW", "Analog output terminal V2", "0-10V", "4 outputs V2", "4AO", "", `$(MD_MACROS)\Beckhoff\EL4004V2.ema`, "", 12, 100, 68},
	} {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			_ = ef.SetCellValue("EplSheet", cell, v)
		}
	}
	if err := ef.SaveAs(epPath); err != nil {
		t.Fatal(err)
	}
	_ = ef.Close()

	sapPath := filepath.Join(tmp, "sap.xlsx")
	sf := excelize.NewFile()
	sf.SetSheetName("Sheet1", "Data")
	for r, row := range [][]any{
		{"Material", "Plnt", "Material Description", "Spare part flag (MM)", "Net Price", "Old material no.", "Follow-Up Material", "Plant-Specific Material Status", "ProcType", "manufacturer name", "Size/dimensions"},
		{"851160675", "6100", "OUTPUT MODULE 4 AO 0-10V", "A", 953.37, "171999", "851216124", "98", "F", "BECKHOFF", "4 AO 0-10V"},
		{"851216124", "6100", "OUTPUT MODULE 4 AO NEW", "A", 980.50, "851160675", "", "50", "F", "BECKHOFF", "4 AO 0-10V"},
	} {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			_ = sf.SetCellValue("Data", cell, v)
		}
	}
	if err := sf.SaveAs(sapPath); err != nil {
		t.Fatal(err)
	}
	_ = sf.Close()

	// 1. Sync enrichment into SQLite; second sync skips via SHA-256 fingerprint.
	st1, err := syncEnrichmentWorkbooks(ctx, store, tmp, epPath, sapPath, false)
	if err != nil {
		t.Fatalf("syncEnrichmentWorkbooks failed: %v", err)
	}
	if st1.EplanRows != 2 || st1.SAPRows != 2 || st1.Merged != 2 {
		t.Fatalf("unexpected sync stats: %+v", st1)
	}
	st2, err := syncEnrichmentWorkbooks(ctx, store, tmp, epPath, sapPath, false)
	if err != nil || !st2.Skipped {
		t.Fatalf("expected second enrichment sync to skip via fingerprint, got %+v err=%v", st2, err)
	}

	// 2. LoadAll enriches Masterlist part non-destructively.
	parts, books, summary, err := store.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].Price != "953.37" || parts[0].SpareLevel != "A" || parts[0].OrderNo != "ORD-EL4004" || parts[0].AlternateNo != "171999" {
		t.Fatalf("unexpected enriched part fields: %+v", parts[0])
	}
	if warn := sapRiskWarning(parts[0]); warn != "SAP 98" {
		t.Fatalf("expected SAP risk warning 'SAP 98', got %q", warn)
	}
	// Verify EPLAN column semantics (I=Heading, K+L+J=all tech params; image/macro/W/H/D ignored) & SAP clean desc.
	en := parts[0].Enrich
	if en.EplanHeading() != "Analog output terminal" {
		t.Errorf("EplanHeading = %q, want 'Analog output terminal'", en.EplanHeading())
	}
	if got := en.EplanAllTech(); got != "0-10 V, 4 outputs, 4AO" {
		t.Errorf("EplanAllTech = %q, want '0-10 V, 4 outputs, 4AO'", got)
	}
	if en.EplanImage != "" || en.EplanSMacro != "" || en.EplanGMacro != "" || en.EplanWidth != 0 || en.EplanHeight != 0 || en.EplanDepth != 0 {
		t.Errorf("EPLAN image/macros/dims should be ignored, got img=%q sm=%q gm=%q dims=(%v,%v,%v)",
			en.EplanImage, en.EplanSMacro, en.EplanGMacro, en.EplanWidth, en.EplanHeight, en.EplanDepth)
	}
	if got := en.SAPCleanDesc(); got != "OUTPUT MODULE" {
		t.Errorf("SAPCleanDesc = %q, want 'OUTPUT MODULE'", got)
	}
	if got := sapCleanDesc("SOFTWARE WINCC PACKAGE V7.5 128 VAR. ASI", "WINCC PACKAGE V7.5 128 VAR. ASIA"); got != "SOFTWARE" {
		t.Errorf("sapCleanDesc 40-char truncation = %q, want 'SOFTWARE'", got)
	}

	// 3. App loads Masterlist + Extended Library (1 extra part: 851216124).
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = tmp
	a.store = store
	a.loading = false
	a.applyLoaded(parts, books, summary, 0, "", "")
	if a.extCountSig.Peek() != 1 {
		t.Fatalf("expected extCountSig=1 before lazy load, got %d", a.extCountSig.Peek())
	}
	if ext := a.ensureExtParts(); len(ext) != 1 || ext[0].BHSNo != "851216124" {
		t.Fatalf("expected 1 extended part 851216124, got %+v", ext)
	}

	// 4. Filter SAP risk parts surfaces 851160675.
	a.filterEnrich = 1
	a.refreshResults(0)
	if len(a.results) != 1 || a.results[0].BHSNo != "851160675" {
		t.Fatalf("SAP risk filter gave %+v, want [851160675]", a.results)
	}
	a.filterEnrich = 0
	a.refreshResults(0)

	// 5. Searching an extended-only part in Masterlist surfaces extHitCntSig=1; jumpToPart jumps straight into extended library.
	a.query = "EL4004-NEW"
	a.refreshResults(0)
	if len(a.results) != 0 || a.extHitCntSig.Peek() != 1 {
		t.Fatalf("expected 0 Masterlist hits and 1 ext hit, got %d / %d", len(a.results), a.extHitCntSig.Peek())
	}
	if !a.jumpToPart("851216124") {
		t.Fatalf("jumpToPart('851216124') failed to jump into extended library")
	}
	if a.workbookSel != extWorkbookSel || a.selectedPart() == nil || a.selectedPart().BHSNo != "851216124" {
		t.Fatalf("after jumpToPart expected extWorkbookSel with 851216124, got sel=%d part=%+v", a.workbookSel, a.selectedPart())
	}

	// 6. Render in MyGo UI Tester: verify SAP/EPLAN sections, risk pill, and extended library tab.
	a.selectWorkbook(-1)
	a.query = ""
	a.refreshResults(0)
	tt := ui.NewTester(a.view, 1360, 860)
	for _, want := range []string{"扩展库", "SAP 98", "98", "SAP", "EPLAN", "OUTPUT MODULE", "Analog output terminal", "0-10 V, 4 outputs, 4AO", "ORD-EL4004", "原表信息"} {
		if !tt.HasText(want) {
			t.Errorf("UI missing expected enrichment text %q", want)
		}
	}
	for _, unwanted := range []string{"12 × 100 × 68", "EL4004.ema", "外形尺寸", "原理图宏", "图形宏", "供货", "采购", "F · 外购", "E · 自制", "备件 A"} {
		if tt.HasText(unwanted) {
			t.Errorf("UI should not display ignored/duplicated field %q", unwanted)
		}
	}
}

func TestSurfaceAndDensitySwitchesAndCompactAlignment(t *testing.T) {
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.parts = []*Part{
		{ID: 1, BHSNo: "851160675", DescriptionCN: "微型断路器 3P 16A", Spec: "5SY4316-7", Manufacturer: "Siemens", Status: "active"},
		{ID: 2, BHSNo: "143655355", DescriptionCN: "直流微型断路器 2P 10A", Spec: "S202M-C10UC", Manufacturer: "ABB", Status: "active"},
	}
	for _, p := range a.parts {
		p.prepare()
	}
	a.refreshResults(0)

	w := computeCompactWidths(960, a.parts)
	for i, cw := range w {
		if cw <= 0 {
			t.Fatalf("compact width[%d] = %v, want > 0", i, cw)
		}
	}

	tt := ui.NewTester(a.view, 1360, 860)
	if !tt.HasText("·") {
		t.Errorf("compact single-row mode should render center alignment dot")
	}
	a.setSurfaceStyle("clean")
	a.setListDensity("comfort")
	tt.Frame()
	if a.cfg.SurfaceStyle != "clean" || a.cfg.ListDensity != "comfort" {
		t.Errorf("expected persisted clean/comfort, got %q/%q", a.cfg.SurfaceStyle, a.cfg.ListDensity)
	}
	loaded := loadConfig(a.exeDir)
	if loaded.SurfaceStyle != "clean" || loaded.ListDensity != "comfort" {
		t.Errorf("loadConfig gave %q/%q, want clean/comfort", loaded.SurfaceStyle, loaded.ListDensity)
	}
}

func TestThemeProviderInterfaceAndExternalJSON(t *testing.T) {
	// Built-in themes must include ColorOS 17 and fresh alternatives.
	themes := ListThemes()
	if len(themes) < 5 {
		t.Fatalf("expected >= 5 built-in themes, got %d", len(themes))
	}
	for _, id := range []string{"coloros", "mint", "sky", "magpie", "daylight"} {
		p := GetTheme(id)
		if p.ID() != id {
			t.Errorf("GetTheme(%q).ID() = %q", id, p.ID())
		}
		lt, dt := p.Resolve(false), p.Resolve(true)
		if lt.Dark || !dt.Dark {
			t.Errorf("theme %q Resolve(false/true) dark flags = %v/%v", id, lt.Dark, dt.Dark)
		}
		if lt.BuildUITheme().Accent != lt.Accent {
			t.Errorf("theme %q BuildUITheme Accent mismatch", id)
		}
	}

	// External JSON theme export & dynamic registration via open ThemeProvider interface.
	dir := t.TempDir()
	path, err := ExportThemeTemplate(dir)
	if err != nil || !fileExists(path) {
		t.Fatalf("ExportThemeTemplate failed: %v %q", err, path)
	}
	if n := LoadExternalThemes(dir); n < 1 {
		t.Fatalf("LoadExternalThemes loaded %d, want >= 1", n)
	}
	ext := GetTheme("custom-fresh")
	if ext.ID() != "custom-fresh" {
		t.Fatalf("expected external theme 'custom-fresh', got %q", ext.ID())
	}

	a := newApp("data/masterlist.db", "", false)
	a.exeDir = dir
	a.setColorTheme("mint")
	if a.cfg.ColorTheme != "mint" || a.tokensSig.Peek().ID != "mint" {
		t.Errorf("setColorTheme('mint') failed: cfg=%q tok=%q", a.cfg.ColorTheme, a.tokensSig.Peek().ID)
	}
	if got := loadConfig(dir).ColorTheme; got != "mint" {
		t.Errorf("persisted color_theme = %q, want 'mint'", got)
	}
}

func TestDetailStreamlinedDoubleClickAndMiddleEllipsis(t *testing.T) {
	// 1. Middle-ellipsis preserves head and tail when overflowing and leaves short text intact.
	longSpec := "1LE0003-2DB29-0AZ4-Z R011+B02+L80+N10+V4E+V4F+V6A+W12+X84+X1A+X4K"
	disp, trunc := truncateMiddleToPx(longSpec, 190, 11.5, true)
	if !trunc {
		t.Fatalf("expected longSpec to truncate at 190px, got %q", disp)
	}
	if !strings.Contains(disp, "...") || !strings.HasPrefix(disp, "1LE0003") || !strings.HasSuffix(disp, "X4K") {
		t.Errorf("truncateMiddleToPx(%q) = %q, want head + ... + tail", longSpec, disp)
	}
	shortDisp, shortTrunc := truncateMiddleToPx("793-5501", 190, 11.5, true)
	if shortTrunc || shortDisp != "793-5501" {
		t.Errorf("short spec should stay unchanged, got (%q, %v)", shortDisp, shortTrunc)
	}

	// 2. Detail panel removes redundant 复制料号/无手册 buttons, keeps 打开原表, and double-click copies part number.
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = t.TempDir()
	a.loading = false
	a.loadingSig.Set(false)
	a.parts = []*Part{
		{
			ID: 1, BHSNo: "851089124", DescriptionCN: "三相电机", DescriptionEN: "Three-phase motor",
			Spec: longSpec, Manufacturer: "Innomotics", Category: "motor",
			OrderNo: "ORD-851089124", Unit: "PC", Dispo: "M4", Cert: "CE",
			SourceFile: "Master E-list_Motor.xlsx", Status: "active",
		},
	}
	a.allParts = a.parts
	a.refreshResults(0)

	tt := ui.NewTester(a.view, 1360, 860)
	if tt.HasText("复制料号") || tt.HasText("无手册") {
		t.Errorf("detail header should no longer show redundant 复制料号 or 无手册 buttons")
	}
	if !tt.HasText("打开原表") {
		t.Errorf("detail header should retain 打开原表 action for Excel-backed parts")
	}
	if !tt.HasText("ORD-851089124") {
		t.Errorf("detail 规格 section should display 订货号")
	}
	if tt.HasText("M4") || tt.HasText("单位") || tt.HasText("属性") {
		t.Errorf("detail 规格 section should omit 单位/属性/认证")
	}
	if !tt.HasText("...") {
		t.Errorf("long spec in detail header should use middle ellipsis '...'")
	}

	// Double-click the detail hero part number and assert clipboard receives BHSNo.
	r, ok := tt.Find("零件号 851089124")
	if !ok {
		t.Fatalf("detail hero part number element not found")
	}
	tt.ClickCount(r.Center(), 2)
	if got := tt.Clipboard(); got != "851089124" {
		t.Errorf("double-click detail part number clipboard = %q, want %q", got, "851089124")
	}

	// Verify search box container and adjacent toolbar controls share identical Y and Height.
	sr, sok := tt.Find("搜索框")
	fr, fok := tt.Find("筛选")
	ar, aok := tt.Find("+ 新增")
	if !sok || !fok || !aok {
		t.Fatalf("toolbar controls missing: search=%v filter=%v add=%v", sok, fok, aok)
	}
	if absF := func(x float32) float32 {
		if x < 0 {
			return -x
		}
		return x
	}; absF(sr.H-fr.H) > 1 || absF(sr.H-ar.H) > 1 || absF(sr.Y-fr.Y) > 1 || absF(sr.Y-ar.Y) > 1 {
		t.Errorf("toolbar height/y mismatch: search=%+v filter=%+v add=%+v", sr, fr, ar)
	}
}

func TestEplanHeadingDictSplitTechAndHarmonyTheme(t *testing.T) {
	// 1. Default embedded heading dictionary works without any user file.
	tmp := t.TempDir()
	initHeadingDict(tmp)
	defN, custN := globalHeadingDict.Counts()
	if defN < 1000 || custN != 0 {
		t.Fatalf("expected >= 1000 default headings and 0 custom, got def=%d cust=%d", defN, custN)
	}
	if got := globalHeadingDict.FormatBilingual("Circuit breaker"); !strings.Contains(got, "断路器") {
		t.Errorf("default heading lookup for 'Circuit breaker' = %q, want 断路器", got)
	}
	if got := globalHeadingDict.FormatBilingual("电缆"); !strings.Contains(strings.ToLower(got), "cable") {
		t.Errorf("reverse heading lookup for '电缆' = %q, want Cable", got)
	}

	// 2. User custom override takes precedence over default index.
	if added, err := globalHeadingDict.MergeUserPairs(tmp, map[string]string{"Circuit breaker": "微型断路器"}); err != nil || added != 1 {
		t.Fatalf("MergeUserPairs failed: added=%d err=%v", added, err)
	}
	if got := globalHeadingDict.FormatBilingual("Circuit breaker"); got != "Circuit breaker · 微型断路器" {
		t.Errorf("custom override failed: got %q", got)
	}
	// Reset back to clean defaults for subsequent tests.
	globalHeadingDict.LoadUserFile(t.TempDir())

	// 3. Comma-split technical parameter helper & persistence.
	split := splitCommaParams("5-5.2mm, White, Plain")
	if len(split) != 3 || split[0] != "5-5.2 mm" || split[1] != "White" || split[2] != "Plain" {
		t.Errorf("splitCommaParams = %#v", split)
	}
	cfg := defaultConfig()
	cfg.SplitTechParams = true
	if err := saveConfig(tmp, cfg); err != nil {
		t.Fatal(err)
	}
	if !loadConfig(tmp).SplitTechParams {
		t.Errorf("SplitTechParams did not persist")
	}

	// 4. Liquid Glass (ColorOS 17) & HarmonyOS Light Field themes via open ThemeProvider interface.
	if len(ListThemes()) < 6 {
		t.Fatalf("expected >= 6 built-in themes, got %d", len(ListThemes()))
	}
	co := GetTheme("coloros").Resolve(false)
	if co.GlassMode != GlassLiquid || !co.GlassOnPanes || co.LightOrbCount == 0 {
		t.Errorf("coloros should enable GlassLiquid + GlassOnPanes + LightOrbs: %+v", co)
	}
	hm := GetTheme("harmony").Resolve(false)
	if hm.GlassMode != GlassLightField || !hm.GlassOnPanes || hm.LightOrbCount == 0 {
		t.Errorf("harmony should enable GlassLightField + GlassOnPanes + LightOrbs: %+v", hm)
	}
}

func TestDetailFormattingBrandsPDFSortAndAlignment(t *testing.T) {
	// 1. Material number validation: pure digits & legacy digits.digits only; pure English rejected.
	for _, valid := range []string{"851216124", "179138", "179138.01", "170162.01", "171641.04"} {
		if !isValidMaterialNo(valid) || !looksLikePartNumber(valid) {
			t.Errorf("expected valid material number %q", valid)
		}
	}
	for _, invalid := range []string{"REPLACEMENT_PC", "UPGRADE_PC", "REPLACEMENT_M", "NONEED_PC", "GREMIUM_PC", "REPLACEMENT_PU", "EL4004", "ABC12345", "123", "1.0"} {
		if isValidMaterialNo(invalid) || looksLikePartNumber(invalid) {
			t.Errorf("expected invalid material number %q", invalid)
		}
	}
	enrFake := &PartEnrichment{SAPFollowUp: "REPLACEMENT_PC"}
	if got := enrFake.ValidFollowUp(); got != "" {
		t.Errorf("ValidFollowUp(REPLACEMENT_PC) = %q, want empty", got)
	}
	enrLeg := &PartEnrichment{SAPFollowUp: "179138.01"}
	if got := enrLeg.ValidFollowUp(); got != "179138.01" {
		t.Errorf("ValidFollowUp(179138.01) = %q, want '179138.01'", got)
	}

	// 2. Brand normalization: mixed CN+EN -> English; pure Chinese preserved; verified aliases unified.
	brandCases := [][2]string{
		{"Pfannenberg 百能堡", "Pfannenberg"},
		{"湾测/Wonsor", "Wonsor"},
		{"Eagtop鹰峰", "Eagtop"},
		{"Rittal 威图", "Rittal"},
		{"SZGRT格瑞特", "SZGRT"},
		{"祺 晨 QICHEN", "QICHEN"},
		{"旗亚 Flagat", "Flagat"},
		{"GRL 金莱勒", "GRL"},
		{"Dong An", "DongAn"},
		{"DONGAN", "DongAn"},
		{"Schnieider", "Schneider"},
		{"Schenider", "Schneider"},
		{"Littlelfuse", "Littelfuse"},
		{"BUSSMANA", "Bussmann"},
		{"Kock", "Koch"},
		{"SIEMENS AG, ZN REGENSBURG", "Siemens"},
		{"WAGO KONTAKTTECHNIK GMBH", "WAGO"},
		{"Kss/Zhetian", "KSS/ZheTian"},
		// Pure Chinese & single-letter Chinese markers must remain untouched.
		{"鹰峰", "鹰峰"},
		{"东安", "东安"},
		{"鸿祥", "鸿祥"},
		{"S号", "S号"},
	}
	for _, tc := range brandCases {
		if got := normalizeBrand(tc[0]); got != tc[1] {
			t.Errorf("normalizeBrand(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}

	// 3. Smart technical parameter formatting & safety preservation.
	techCases := [][2]string{
		{"4G2,5mm²(), 4G14AWG", "4G2.5 mm², 4G14 AWG"},
		{"0,28-0,40A", "0.28-0.40 A"},
		{"5 kΩ, 5KOHM", "5 kΩ"},
		{"500V, 15000 μF, 15000uF", "500 V, 15000 μF"},
		{"8.1NM/15A/3550UPM", "8.1 Nm/15 A/3550 rpm"},
		{"250x150x80mm", "250×150×80 mm"},
		{"16-35 QMM", "16-35 mm²"},
		{"120 OHM 0,25 WATT", "120 Ω 0.25 W"},
		{"380-415V/50HZ", "380-415 V/50 Hz"},
		// Safety checks: must NOT corrupt wavelength nm, comma lists, model codes, German contacts.
		{"650nm", "650nm"},
		{"1,2,3", "1, 2, 3"},
		{"BAF 1,5xxxD", "BAF 1, 5xxxD"},
		{"1Ö/1S/2.5A/230VAC", "1Ö/1S/2.5 A/230 VAC"},
		{"43 - D1=10H7 D2=20H7", "43 - D1=10H7 D2=20H7"},
	}
	for _, tc := range techCases {
		if got := formatTechParams(tc[0]); got != tc[1] {
			t.Errorf("formatTechParams(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}

	// 4. PDF sorting: newest first (ModTime descending) in both FindForBHS and fileListDialog.
	tmp := t.TempDir()
	pdfDir := filepath.Join(tmp, "pdfs")
	if err := os.MkdirAll(pdfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tOld := time.Date(2023, 5, 1, 10, 0, 0, 0, time.UTC)
	tMid := time.Date(2024, 8, 15, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 2, 20, 10, 0, 0, 0, time.UTC)
	for _, spec := range []struct {
		name string
		body string
		mt   time.Time
	}{
		{"851160675_old.pdf", "old-content-1", tOld},
		{"851160675_new.pdf", "new-content-123", tNew},
		{"851160675_mid.pdf", "mid-content-12", tMid},
	} {
		p := filepath.Join(pdfDir, spec.name)
		if err := os.WriteFile(p, []byte(spec.body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, spec.mt, spec.mt); err != nil {
			t.Fatal(err)
		}
	}
	sc := NewPDFScanner(tmp, []string{"pdfs"})
	sc.Scan()
	gotPDFs := sc.FindForBHS("851160675")
	if len(gotPDFs) != 3 || gotPDFs[0].Name != "851160675_new.pdf" || gotPDFs[1].Name != "851160675_mid.pdf" || gotPDFs[2].Name != "851160675_old.pdf" {
		t.Fatalf("PDFs not sorted newest-first: %+v", gotPDFs)
	}

	// 5. Detail UI checks: spare grade 'B' without '备件', grade '0' omitted, no '采购'/'F · 外购',
	//    no 'REPLACEMENT_PC' follow-up, left-aligned 备注, and centered theme cards in Settings.
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = tmp
	a.loading = false
	a.loadingSig.Set(false)
	a.parts = []*Part{
		{
			ID: 1, BHSNo: "851160675", DescriptionCN: "模拟量输出模块", Spec: "EL4004",
			Manufacturer: normalizeBrand("Pfannenberg 百能堡"), Category: "PLC",
			Remark: "需配端子排使用", Status: "active", SourceFile: "Master E-list_PLC.xlsx",
			Enrich: &PartEnrichment{
				BHSNo: "851160675", SAPPlant: "6100", SAPStatus: "99", SAPSpare: "B",
				SAPPrice: 120.5, SAPProcType: "F", SAPFollowUp: "REPLACEMENT_PC",
				SAPMfr: "PFANNENBERG EUROPE GMBH", SAPDims: "4G2,5mm²()",
			},
		},
		{
			ID: 2, BHSNo: "851160676", DescriptionCN: "无等级测试", Spec: "EL1008",
			Manufacturer: "Beckhoff", Category: "PLC", Status: "active",
			Enrich: &PartEnrichment{
				BHSNo: "851160676", SAPPlant: "6100", SAPStatus: "50", SAPSpare: "0",
				SAPProcType: "E",
			},
		},
	}
	a.allParts = a.parts
	a.refreshResults(1)

	tt := ui.NewTester(a.view, 1360, 860)
	if !tt.HasText("B") || !tt.HasText("Pfannenberg") || !tt.HasText("4G2.5 mm²") || !tt.HasText("需配端子排使用") {
		t.Errorf("detail view missing expected formatted fields, texts=%v", tt.Texts())
	}
	for _, bad := range []string{"备件 B", "备件", "采购", "F · 外购", "E · 自制", "REPLACEMENT_PC", "替代料"} {
		if tt.HasText(bad) {
			t.Errorf("detail view should NOT display %q", bad)
		}
	}
	// Verify 备注 label aligns flush-left with fields above it (类别) inside 原表信息.
	catR, okCat := tt.Find("类别")
	remR, okRem := tt.Find("备注")
	if !okCat || !okRem {
		t.Fatalf("expected 类别(%v) and 备注(%v) labels in detail panel", okCat, okRem)
	}
	if dx := remR.X - catR.X; dx < -1 || dx > 1 {
		t.Errorf("备注 should align flush-left with 类别: 类别.X=%.1f 备注.X=%.1f", catR.X, remR.X)
	}

	// Verify second part with SAPSpare="0" does NOT display "0" spare pill or "非备件".
	a.selectedIDSig.Set(2)
	tt.Frame()
	if tt.HasText("0 · 非备件") || tt.HasText("E · 自制") || tt.HasText("采购") {
		t.Errorf("part with SAPSpare=0 should not show spare or procurement labels")
	}

	// Open settings dialog and verify theme cards render cleanly with centered title/subtitle.
	a.openDatasheetSettings()
	tt.Frame()
	if !tt.HasText("ColorOS 17 液态") || !tt.HasText("鸿蒙光场") {
		t.Errorf("settings theme gallery missing expected theme titles")
	}
	cardR, okCard := tt.Find("ColorOS 17 液态")
	subR, okSub := tt.Find(GetTheme("coloros").Subtitle())
	if !okCard || !okSub {
		t.Fatalf("expected theme card(%v) and subtitle(%v)", okCard, okSub)
	}
	cardCX := cardR.X + cardR.W/2
	subCX := subR.X + subR.W/2
	if dx := subCX - cardCX; dx < -2 || dx > 2 {
		t.Errorf("theme card subtitle not centered inside card: cardCX=%.1f subCX=%.1f", cardCX, subCX)
	}
}

func TestTopNavSettingsAndPDFSyncEnhancements(t *testing.T) {
	// 1. Default config includes 24h PDF auto-sync and default NEW PARTS folder.
	def := defaultConfig()
	if def.PDFAutoSyncHours != 24 {
		t.Fatalf("default PDFAutoSyncHours = %d, want 24", def.PDFAutoSyncHours)
	}
	if def.PDFNewPartsPath != defaultPDFNewPartsPath {
		t.Fatalf("default PDFNewPartsPath = %q, want %q", def.PDFNewPartsPath, defaultPDFNewPartsPath)
	}

	// 2. PDFScanner.SyncWithReport + SyncNewPartsDir incremental merge & diff reporting.
	dir := t.TempDir()
	mainRoot := filepath.Join(dir, "2.1.1_Data sheet")
	newPartsDir := filepath.Join(mainRoot, "NEW PARTS")
	if err := os.MkdirAll(newPartsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pOld := filepath.Join(mainRoot, "851100001_Base.pdf")
	if err := os.WriteFile(pOld, []byte("%PDF-1.4 base"), 0o644); err != nil {
		t.Fatal(err)
	}

	scanner := NewPDFScanner(dir, []string{mainRoot})
	rep1, err := scanner.SyncWithReport(true)
	if err != nil {
		t.Fatalf("initial SyncWithReport failed: %v", err)
	}
	if rep1.TotalCount != 1 || len(rep1.Added) != 1 || rep1.Added[0].Name != "851100001_Base.pdf" {
		t.Fatalf("unexpected initial PDF sync report: %+v", rep1)
	}
	fullScanTime := scanner.ScannedAt()

	// Add a new PDF inside NEW PARTS matching a newly synced Excel BHS material number, and update existing.
	pNew := filepath.Join(newPartsDir, "851299888_Siemens_NewContactor.pdf")
	if err := os.WriteFile(pNew, []byte("%PDF-1.4 new part"), 0o644); err != nil {
		t.Fatal(err)
	}
	repInc, err := scanner.SyncNewPartsDir(newPartsDir, []string{"851299888"})
	if err != nil {
		t.Fatalf("SyncNewPartsDir failed: %v", err)
	}
	if len(repInc.Added) != 1 || repInc.Added[0].Name != "851299888_Siemens_NewContactor.pdf" {
		t.Fatalf("expected 1 added PDF from NEW PARTS, got %+v", repInc.Added)
	}
	if repInc.MatchedNewBHS[strings.ToLower(pNew)] != "851299888" {
		t.Fatalf("expected NEW PARTS PDF matched to BHS 851299888, got %+v", repInc.MatchedNewBHS)
	}
	if scanner.Count() != 2 || !scanner.HasMatch("851299888") {
		t.Fatalf("expected merged PDF index count=2 and match for 851299888, count=%d", scanner.Count())
	}
	// Incremental NEW PARTS sync must NOT reset the 24h full-sync ScannedAt timestamp.
	if !scanner.ScannedAt().Equal(fullScanTime) {
		t.Fatalf("SyncNewPartsDir unexpectedly altered full-sync ScannedAt: %v vs %v", scanner.ScannedAt(), fullScanTime)
	}

	// Update the NEW PARTS PDF content -> detected as Updated, not Added.
	if err := os.WriteFile(pNew, []byte("%PDF-1.4 new part rev2 longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	repUpd, err := scanner.SyncNewPartsDir(newPartsDir, []string{"851299888"})
	if err != nil {
		t.Fatalf("2nd SyncNewPartsDir failed: %v", err)
	}
	if len(repUpd.Added) != 0 || len(repUpd.Updated) != 1 {
		t.Fatalf("expected 0 added, 1 updated; got added=%d updated=%d", len(repUpd.Added), len(repUpd.Updated))
	}

	// 3. UI verification: top navbar omits 手册, settings omits duplicate bottom 关闭 button, pdfSyncDialog displays changes.
	a := newApp(dir, "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.pdfScanner = scanner
	a.allParts = []*Part{{ID: 1, BHSNo: "851299888", DescriptionCN: "新款接触器", Category: "Relay", Status: "active"}}
	a.parts = a.allParts
	a.allSummary = Summary{Total: 1}
	a.summary = a.allSummary
	a.summarySig.Set(a.summary)
	a.refreshResults(0)

	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if _, ok := tt.Find("全部"); !ok {
		t.Fatalf("expected 全部 tab in top navbar")
	}
	if _, ok := tt.Find("BOM 对比"); !ok {
		t.Fatalf("expected BOM 对比 tab in top navbar")
	}
	// 手册 should no longer appear as a top navbar tab (only column header inside the table uses 手册).
	if navAll, ok := tt.Find("全部"); ok {
		if rPdf, okPdf := tt.Find("手册"); okPdf && rPdf.Y < navAll.Y+navAll.H+4 {
			t.Errorf("top navbar should not contain 手册 tab, found at Y=%.1f (nav Y=%.1f)", rPdf.Y, navAll.Y)
		}
	}

	// Settings dialog: only the top-right × close icon (single "关闭" label near top), no bottom "关闭" button.
	a.openDatasheetSettings()
	tt.Frame()
	closeCnt := 0
	for _, txt := range tt.Texts() {
		if txt == "关闭" {
			closeCnt++
		}
	}
	if closeCnt != 1 {
		t.Errorf("settings dialog should have exactly 1 close control (top-right ×), got %d", closeCnt)
	}
	if rClose, ok := tt.Find("关闭"); ok && rClose.Y > 180 {
		t.Errorf("expected single close button in top header, got Y=%.1f", rClose.Y)
	}
	a.settingsOpenSig.Set(false)
	tt.Frame()

	// PDF Sync dialog shows newly added/updated PDFs intuitively.
	a.pdfSyncReportSig.Set(repInc)
	a.pdfSyncOpenSig.Set(true)
	tt.Frame()
	if !tt.HasText("851299888_Siemens_NewContactor.pdf") || !tt.HasText("本次新增") || !tt.HasText("新增") {
		t.Errorf("pdfSyncDialog missing expected newly synced PDF details")
	}
}

func TestMemoryOptimizationInvariants(t *testing.T) {
	// 1. Zero-allocation search helpers parity
	if !foldEqual("SIEMENS", "siemens") || !foldHasPrefix("3RT2016-1BB41", "3rt20") || !foldContains("ABB Breaker 16A", "breaker") {
		t.Fatalf("fold* helpers failed basic ASCII checks")
	}
	if !foldContains("微型断路器 3P", "断路器") || foldContains("接触器 24V", "断路器") {
		t.Fatalf("foldContains failed CJK checks")
	}
	if !alnumEqual("3RT2016-1BB41", "3rt20161bb41") || !alnumContains("EL-2008/0010", "el2008") || !alnumSubseq("3r211", "3RV2011-1AA10") {
		t.Fatalf("alnum* helpers failed normalized/subseq checks")
	}
	if sc, w := scanASCIIWordsFuzzy("Siemens 3RT2015 Contactor", "simens", 1, 0, ""); sc == 0 || w != "siemens" {
		t.Fatalf("scanASCIIWordsFuzzy('simens') = (%d, %q), want (>0, siemens)", sc, w)
	}

	// 2. Lazy extended library stays unloaded at startup and releases when leaving 扩展库
	tmp := t.TempDir()
	seed, err := os.ReadFile(filepath.Join("data", "masterlist.db"))
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(tmp, "mem.db")
	if err := os.WriteFile(dbPath, seed, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	store, err := OpenStore(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.SavePart(ctx, &Part{BHSNo: "851100001", Category: "PLC", DescriptionCN: "模块", Status: "active", Origin: "manual"}, true); err != nil {
		t.Fatal(err)
	}
	// Seed 2 enrichments: 1 matching Masterlist, 1 extended-only
	if _, err := store.db.Execute(ctx, `INSERT INTO enrichment (bhs_no,eplan_group,eplan_mfr,eplan_type,sap_status) VALUES ('851100001','Common','Beckhoff','EL2008','50'),('851999999','Uncommon','Siemens','3RT2016','50')`); err != nil {
		t.Fatal(err)
	}

	parts, books, sum, err := store.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(dbPath, "", false)
	a.exeDir = tmp
	a.store = store
	a.loading = false
	a.applyLoaded(parts, books, sum, 0, "", "")
	if len(a.enrichMap) != 1 {
		t.Fatalf("expected startup enrichMap to hold only matched Masterlist parts (1), got %d", len(a.enrichMap))
	}
	if len(a.extParts) != 0 || a.extCountSig.Peek() != 1 {
		t.Fatalf("expected lazy extParts=0 and extCountSig=1 at startup, got extParts=%d count=%d", len(a.extParts), a.extCountSig.Peek())
	}
	// Selecting 扩展库 materializes extParts on demand
	a.selectWorkbook(extWorkbookSel)
	if len(a.extParts) != 1 || len(a.results) != 1 || a.results[0].BHSNo != "851999999" {
		t.Fatalf("expected 扩展库 to load 851999999 on demand, got extParts=%d results=%d", len(a.extParts), len(a.results))
	}
	// Leaving 扩展库 releases extParts back to nil
	a.selectWorkbook(-1)
	if len(a.extParts) != 0 {
		t.Fatalf("expected extParts to be released after leaving 扩展库, got %d", len(a.extParts))
	}
}

func TestTopNavDigitVisualAlignment(t *testing.T) {
	registerAppFonts(".")
	dir := t.TempDir()
	a := newApp(dir, "", false)
	a.loading = false
	a.loadingSig.Set(false)
	a.allParts = []*Part{{ID: 1, BHSNo: "851100001", DescriptionCN: "测试"}}
	a.parts = a.allParts
	a.allSummary = Summary{Total: 5896}
	a.summary = a.allSummary
	a.summarySig.Set(a.summary)
	books := make([]WorkbookInfo, 42)
	for i := range books {
		books[i] = WorkbookInfo{SourceFile: "Test.xlsx", Count: 100}
	}
	a.books = books
	a.booksSig.Set(books)
	a.extCountSig.Set(9151)
	a.refreshResults(0)

	const scale = 2.0
	tt := ui.NewTester(a.view, 1280, 120)
	tt.SetScale(scale)
	tt.Frame()
	tt.Frame()
	img := tt.Image()

	measureMid := func(im image.Image, x0d, y0d, x1d, y1d float32) float64 {
		b := im.Bounds()
		x0 := max(b.Min.X, int(math.Floor(float64(x0d*scale))))
		x1 := min(b.Max.X, int(math.Ceil(float64(x1d*scale))))
		y0 := max(b.Min.Y, int(math.Floor(float64(y0d*scale))))
		y1 := min(b.Max.Y, int(math.Ceil(float64(y1d*scale))))
		bgR, bgG, bgB, _ := im.At(x0, y0).RGBA()
		bgRf, bgGf, bgBf := float64(bgR>>8), float64(bgG>>8), float64(bgB>>8)
		minY, maxY := math.Inf(1), math.Inf(-1)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				cr, cg, cb, _ := im.At(x, y).RGBA()
				diff := (math.Abs(float64(cr>>8)-bgRf) + math.Abs(float64(cg>>8)-bgGf) + math.Abs(float64(cb>>8)-bgBf)) / 3.0
				if diff > 14 {
					if float64(y) < minY {
						minY = float64(y)
					}
					if float64(y) > maxY {
						maxY = float64(y)
					}
				}
			}
		}
		if math.IsInf(minY, 1) {
			t.Fatalf("no ink found in region (%.1f,%.1f)-(%.1f,%.1f)", x0d, y0d, x1d, y1d)
		}
		return (minY + maxY + 1) / (2.0 * scale)
	}

	// Verify both comma-formatted counts (measuring digits only, excluding comma descender)
	// and plain counts align optically to the CJK label midline within <= 0.5 DIP.
	checks := []struct {
		label      string
		count      string
		digitStart float32
	}{
		{"全部", "5,896", 0.45},
		{"原表", "42", 0},
		{"扩展库", "9,151", 0.45},
	}
	for _, tc := range checks {
		rBtn, okL := tt.Find(tc.label)
		rNum, okN := tt.Find(tc.count)
		if !okL || !okN {
			t.Fatalf("missing %s / %s", tc.label, tc.count)
		}
		lblMid := measureMid(img, rBtn.X+6, rBtn.Y+4, rNum.X-2, rBtn.Y+rBtn.H-4)
		digMid := measureMid(img, rNum.X+rNum.W*tc.digitStart, rBtn.Y+4, rNum.X+rNum.W, rBtn.Y+rBtn.H-4)
		if delta := math.Abs(digMid - lblMid); delta > 0.5 {
			t.Errorf("%s (%s): digit visual midline %.2f differs from label midline %.2f by %.2f DIP (> 0.5)",
				tc.label, tc.count, digMid, lblMid, delta)
		}
	}
}
