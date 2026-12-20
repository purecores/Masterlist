package main

import (
	"context"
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

	// 3. Render in MyGo UI Tester to verify search strip, legend, badges, and detail panel.
	a.query = "simens 接触器"
	a.refreshResults(0)
	tt := ui.NewTester(a.view, 1360, 860)
	if !tt.HasText("按相关度排序") || !tt.HasText("全字") || !tt.HasText("模糊") {
		t.Errorf("expected search status strip & legend in UI")
	}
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
	if tt.HasText("按相关度排序") {
		t.Errorf("search status strip should hide after clearing query")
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
	if errMsg := a.savePathsSettings("", "", quotedFullPath, ""); errMsg != "" {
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

	// 3. App loads Masterlist + Extended Library (1 extra part: 851216124).
	a := newApp("data/masterlist.db", "", false)
	a.exeDir = tmp
	a.store = store
	a.loading = false
	a.applyLoaded(parts, books, summary, 0, "", "")
	if len(a.extParts) != 1 || a.extParts[0].BHSNo != "851216124" {
		t.Fatalf("expected 1 extended part 851216124, got %+v", a.extParts)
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

	// 6. Render in MyGo UI Tester: verify SAP/EPLAN cards, risk pill, and extended library sidebar item.
	a.selectWorkbook(-1)
	a.query = ""
	a.refreshResults(0)
	tt := ui.NewTester(a.view, 1360, 860)
	for _, want := range []string{"EPLAN / SAP 扩展库", "SAP 98", "SAP 物料主数据", "EPLAN 部件库", "12 × 100 × 68 mm"} {
		if !tt.HasText(want) {
			t.Errorf("UI missing expected enrichment text %q", want)
		}
	}
}
