package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fileRow struct {
	dir    string
	file   PDFFile
	header bool
	count  int
}

type app struct {
	win                                                         *mygo.Window
	dbPath, exeDir, query, sortLabel, filterCategory, filterMfr string
	trayError, fileListQuery                                    string
	store                                                       *Store
	cfg                                                         Config
	tray                                                        *mygo.Tray
	summary                                                     Summary
	parts, results, resultsBuf, partRef                         []*Part
	books                                                       []WorkbookInfo
	partGrams                                                   map[string][]int32
	workbookSel, sheetSel, resultSel, filterStatus, filterTypes int
	loading, trayReady, quitting, sortDesc, inspectorOpen       bool
	formOpen, editing, datasheetModalOpen, syncModalOpen        bool
	lightTheme, systemDark, appReady, fileListOnlyPart          bool
	draft                                                       Part
	pdfScanner                                                  *PDFScanner
	autoSync                                                    autoSyncState

	loadingSig, sortDescSig, inspectorSig, detailPinnedSig   *ui.Signal[bool]
	lightThemeSig, formOpenSig, settingsOpenSig, syncOpenSig *ui.Signal[bool]
	syncRunningSig, syncDryRunSig, fileListOpenSig           *ui.Signal[bool]
	fileListSyncingSig                                       *ui.Signal[bool]
	loadErrSig, sheetChoiceSig, querySig, sortLabelSig       *ui.Signal[string]
	trayStatusSig, syncErrSig, fileListStatusSig             *ui.Signal[string]
	workbookSelSig, sheetSelSig, filterVerSig, themeModeSig  *ui.Signal[int]
	pdfVerSig, fileListCountSig, fileListDirCntSig           *ui.Signal[int]
	selectedIDSig                                            *ui.Signal[int64]
	fontScaleSig                                             *ui.Signal[float64]
	summarySig                                               *ui.Signal[Summary]
	booksSig                                                 *ui.Signal[[]WorkbookInfo]
	resultsSig                                               *ui.Signal[[]*Part]
	sheetChoicesSig                                          *ui.Signal[[]string]
	syncResultSig                                            *ui.Signal[*SyncResult]
	fileListRowsSig                                          *ui.Signal[[]fileRow]

	searchEl     ui.Element
	detailScroll *ui.ScrollState
	resultListEl *ui.ListElement[*Part, int64]
	uiCtx        *ui.Context
}

var (
	filterStatusOptions = []string{"全部状态", "有效", "停用", "历史"}
	filterTypeOptions   = []string{"全部器件", "有数据手册", "无数据手册"}
	statusLabels        = map[string]string{"active": "有效", "inactive": "停用", "obsolete": "历史"}
	categoryNames       = map[string]string{
		"Accessories": "附件", "Air Conditioner": "空调", "Aluminum Plate": "铝板", "Battery": "电池",
		"Bus bar": "母线", "Cable & Wire": "电缆与导线", "Circuit Breaker": "断路器", "Controller": "控制器",
		"Copacitor": "电容", "DC Power Supply Unit": "直流电源", "Diode": "二极管", "Display & Light": "显示与照明",
		"Electronic": "电子元件", "Emergency Stop Module": "急停模块", "Encoder": "编码器", "Fan": "风扇",
		"Fuse System": "熔断系统", "Heavy Duty Connectors": "重载连接器", "Horn": "蜂鸣器", "Inactive Parts": "停用件",
		"Isolation": "隔离器件", "Limit Switch": "限位开关", "Moeller": "穆勒", "Motor Protect Switch": "电机保护开关",
		"Motors": "电机", "Network": "网络", "ODM": "ODM", "PLC": "PLC", "Push Button": "按钮",
		"Relay & Contactor": "继电器与接触器", "Schneider": "施耐德", "Sensor": "传感器", "Siemens": "西门子",
		"Socket": "插座", "Softwore": "软件", "Switch": "开关", "Switch Cabinet": "开关柜",
		"System Components": "系统组件", "Terminal Block": "端子排", "Throttle & Resistor": "电抗与电阻",
		"Touch Panel & PC": "触摸屏与工控机", "Transformer": "变压器", "UPS": "UPS", "Vacuum": "真空发生器",
		"Vacuum Generator": "真空发生器", "Valve": "阀门", "Wiring Book": "接线手册", "Wire Channel & DIN Rail": "线槽与导轨",
	}
	querySynonyms = map[string][]string{
		"断路器": {"breaker", "空开", "circuit breaker"}, "空开": {"断路器", "breaker", "circuit breaker"},
		"breaker": {"断路器", "空开"}, "端子": {"terminal", "wago", "万可"}, "terminal": {"端子", "wago"},
		"继电器": {"relay", "contactor", "接触器"}, "relay": {"继电器", "接触器"}, "接触器": {"contactor", "relay", "继电器"},
		"电源": {"power supply", "dc power", "24v"}, "变压器": {"transformer"}, "电机": {"motor", "马达"},
		"马达": {"motor", "电机"}, "开关": {"switch"}, "传感器": {"sensor"}, "按钮": {"push button", "button"},
		"铝板": {"aluminum", "plate", "anodized"}, "触摸屏": {"hmi", "touch panel", "display"},
		"万可": {"wago"}, "西门子": {"siemens"}, "施耐德": {"schneider"}, "魏德米勒": {"weidmuller"}, "菲尼克斯": {"phoenix"},
	}
)

func categoryName(cat string) string { return valueOr(categoryNames[cat], cat) }

func themeModeIndex(theme string) int {
	if theme == "light" {
		return 1
	}
	if theme == "dark" {
		return 2
	}
	return 0
}

func newApp(dbPath, initialQuery string, openSettings bool) *app {
	exeDir := executableDir()
	cfg := loadConfig(exeDir)
	sortLbl := sortModeLabel(cfg.SortMode)
	ft := 0
	if cfg.DatasheetOnly {
		ft = 1
	}
	a := &app{
		exeDir: exeDir, cfg: cfg, pdfScanner: NewPDFScanner(exeDir, cfg.DatasheetPaths),
		dbPath: dbPath, loading: true, workbookSel: -1, sheetSel: -1, resultSel: -1,
		sortLabel: sortLbl, sortDesc: cfg.SortDesc, query: initialQuery,
		inspectorOpen: cfg.DetailPinned, datasheetModalOpen: openSettings,
		filterCategory: cfg.CategoryFilter, filterMfr: cfg.ManufacturerFilter, filterTypes: ft,
		loadingSig: ui.NewSignal(true), loadErrSig: ui.NewSignal(""),
		summarySig: ui.NewSignal(Summary{}), booksSig: ui.NewSignalFunc[[]WorkbookInfo](nil, nil),
		resultsSig: ui.NewSignalFunc[[]*Part](nil, nil), selectedIDSig: ui.NewSignal[int64](0),
		workbookSelSig: ui.NewSignal(-1), sheetSelSig: ui.NewSignal(-1),
		sheetChoiceSig: ui.NewSignal(""), sheetChoicesSig: ui.NewSignalFunc[[]string](nil, nil),
		querySig: ui.NewSignal(initialQuery), sortLabelSig: ui.NewSignal(sortLbl),
		sortDescSig: ui.NewSignal(cfg.SortDesc), filterVerSig: ui.NewSignal(0),
		inspectorSig: ui.NewSignal(cfg.DetailPinned), detailPinnedSig: ui.NewSignal(cfg.DetailPinned),
		lightThemeSig: ui.NewSignal(false), themeModeSig: ui.NewSignal(themeModeIndex(cfg.Theme)),
		fontScaleSig: ui.NewSignal(float64(clampFontScale(cfg.FontScale))), pdfVerSig: ui.NewSignal(0),
		trayStatusSig: ui.NewSignal(""), formOpenSig: ui.NewSignal(false), settingsOpenSig: ui.NewSignal(openSettings),
		syncOpenSig: ui.NewSignal(false), syncRunningSig: ui.NewSignal(false), syncDryRunSig: ui.NewSignal(false),
		syncErrSig: ui.NewSignal(""), syncResultSig: ui.NewSignal[*SyncResult](nil),
		fileListOpenSig: ui.NewSignal(false), fileListStatusSig: ui.NewSignal(""), fileListSyncingSig: ui.NewSignal(false),
		fileListRowsSig: ui.NewSignalFunc[[]fileRow](nil, nil), fileListCountSig: ui.NewSignal(0),
		fileListDirCntSig: ui.NewSignal(0), detailScroll: ui.NewScrollState(),
	}
	a.trayStatusSig.Set(a.trayStatusLine())
	return a
}

func (a *app) toast(msg string) {
	if a.uiCtx != nil {
		a.uiCtx.Toast(msg)
	}
}

func (a *app) publish(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *app) loadData(win *mygo.Window) {
	ctx := context.Background()
	store, err := OpenStore(ctx, a.dbPath)
	if err != nil {
		win.Update(func() {
			a.loading = false
			a.loadingSig.Set(false)
			a.loadErrSig.Set("打开数据库失败：" + err.Error())
		})
		return
	}
	parts, books, summary, err := store.LoadAll(ctx)
	if err != nil {
		_ = store.Close()
		win.Update(func() {
			a.loading = false
			a.loadingSig.Set(false)
			a.loadErrSig.Set("读取器件记录失败：" + err.Error())
		})
		return
	}
	win.Update(func() {
		a.store, a.loading = store, false
		a.loadingSig.Set(false)
		a.applyLoaded(parts, books, summary, 0, "", "")
		if a.cfg.AutoSyncMinutes > 0 && (len(parts) == 0 || !hasLocalWorkbooks(a.exeDir)) {
			a.runAutoSync()
		}
	})
	at := a.pdfScanner.ScannedAt()
	if !a.pdfScanner.HasIndex() || at.IsZero() || a.cfg.PDFIndexMaxAgeMinutes <= 0 || time.Since(at) > time.Duration(a.cfg.PDFIndexMaxAgeMinutes)*time.Minute {
		a.scanDatasheetsAsync(false)
	}
}

func (a *app) applyLoaded(parts []*Part, books []WorkbookInfo, summary Summary, keepID int64, selFile, selSheet string) {
	a.parts, a.books, a.summary = parts, books, summary
	a.summarySig.Set(summary)
	a.booksSig.Set(books)
	if selFile != "" {
		a.workbookSel, a.sheetSel = -1, -1
		for i := range books {
			if books[i].SourceFile == selFile {
				a.workbookSel = i
				for j, sh := range books[i].Sheets {
					if sh.Name == selSheet {
						a.sheetSel = j
						break
					}
				}
				break
			}
		}
		a.workbookSelSig.Set(a.workbookSel)
		a.sheetSelSig.Set(a.sheetSel)
		a.syncSheetChoices()
	}
	a.rebuildPartIndex()
	a.refreshResults(keepID)
	a.refreshTray()
}

func (a *app) reload(keepID int64) error {
	selFile, selSheet := "", a.selectedSheet()
	if book := a.selectedBook(); book != nil {
		selFile = book.SourceFile
	}
	parts, books, summary, err := a.store.LoadAll(context.Background())
	if err != nil {
		return err
	}
	a.applyLoaded(parts, books, summary, keepID, selFile, selSheet)
	return nil
}

func (a *app) rebuildPartIndex() {
	blobs := make([]string, len(a.parts))
	for i, p := range a.parts {
		p.prepare()
		blobs[i] = p.searchBlob
	}
	a.partGrams, a.partRef = buildTrigramIndexLimit(blobs, 256), a.parts
}

func (a *app) selectedBook() *WorkbookInfo {
	if a.workbookSel >= 0 && a.workbookSel < len(a.books) {
		return &a.books[a.workbookSel]
	}
	return nil
}

func (a *app) selectedSheet() string {
	if b := a.selectedBook(); b != nil && a.sheetSel >= 0 && a.sheetSel < len(b.Sheets) {
		return b.Sheets[a.sheetSel].Name
	}
	return ""
}

func (a *app) selectedPart() *Part {
	if id := a.selectedIDSig.Peek(); id > 0 {
		for i, p := range a.results {
			if p.ID == id {
				a.resultSel = i
				return p
			}
		}
	}
	if a.resultSel >= 0 && a.resultSel < len(a.results) {
		return a.results[a.resultSel]
	}
	return nil
}

func (a *app) filterActive() bool {
	return a.filterStatus > 0 || a.filterCategory != "" || a.filterMfr != "" || a.filterTypes > 0
}

func expandQueryToken(token string) []string {
	variants := []string{token}
	for key, syns := range querySynonyms {
		if strings.Contains(token, key) {
			variants = append(variants, syns...)
		}
	}
	return variants
}

func (a *app) refreshResults(keepID int64) {
	if a.loadingSig.Peek() != a.loading {
		a.loadingSig.Set(a.loading)
	}
	if a.summarySig.Peek() != a.summary {
		a.summarySig.Set(a.summary)
	}
	if len(a.books) != len(a.booksSig.Peek()) {
		a.booksSig.Set(a.books)
	}
	if len(a.parts) > 0 && (len(a.partRef) != len(a.parts) || a.partRef[0] != a.parts[0]) {
		a.rebuildPartIndex()
	}

	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(a.query)))
	var terms [][]string
	if len(tokens) > 0 {
		terms = make([][]string, len(tokens))
		for i, t := range tokens {
			terms[i] = expandQueryToken(t)
		}
	}

	selCat, selFile, sheet := "", "", a.selectedSheet()
	if b := a.selectedBook(); b != nil {
		selCat, selFile = b.Category, b.SourceFile
	}
	catF, mfrF, stF := strings.ToLower(a.filterCategory), strings.ToLower(strings.TrimSpace(a.filterMfr)), a.filterStatus

	var candIDs []int32
	useIndex := false
	if a.partGrams != nil {
		for _, ts := range terms {
			if len(ts) == 1 {
				if ids, ok := trigramCandidates(a.partGrams, ts[0]); ok && (!useIndex || len(ids) < len(candIDs)) {
					candIDs, useIndex = ids, true
				}
			}
		}
	}

	match := func(p *Part) bool {
		if !p.prepared {
			p.prepare()
		}
		if (selCat != "" && p.Category != selCat && p.SourceFile != selFile) ||
			(sheet != "" && p.SourceSheet != sheet && p.Subcategory != sheet) ||
			(stF == 1 && p.Status != "active") || (stF == 2 && p.Status != "inactive") || (stF == 3 && p.Status != "obsolete") ||
			(catF != "" && p.catLower != catF && p.catNameLower != catF) ||
			(mfrF != "" && !strings.Contains(p.mfrLower, mfrF)) {
			return false
		}
		for _, ts := range terms {
			if !slices.ContainsFunc(ts, func(t string) bool { return strings.Contains(p.searchBlob, t) }) {
				return false
			}
		}
		if a.filterTypes > 0 {
			hasPDF := a.pdfScanner.HasMatch(p.BHSNo)
			if (a.filterTypes == 1 && !hasPDF) || (a.filterTypes == 2 && hasPDF) {
				return false
			}
		}
		return true
	}

	filtered := a.resultsBuf[:0]
	if useIndex {
		for _, id := range candIDs {
			if p := a.parts[id]; match(p) {
				filtered = append(filtered, p)
			}
		}
	} else {
		for _, p := range a.parts {
			if match(p) {
				filtered = append(filtered, p)
			}
		}
	}
	a.resultsBuf = filtered

	if len(filtered) > 1 {
		mode, desc := sortModeFromLabel(a.sortLabel), a.sortDesc
		slices.SortFunc(filtered, func(x, y *Part) int {
			c := compareParts(mode, x, y)
			if desc {
				return -c
			}
			return c
		})
	}

	a.results, a.resultSel = filtered, -1
	if keepID > 0 {
		a.resultSel = slices.IndexFunc(filtered, func(p *Part) bool { return p.ID == keepID })
	}
	if a.resultSel == -1 && len(filtered) > 0 {
		a.resultSel = 0
	}
	var selID int64
	if a.resultSel >= 0 {
		selID = filtered[a.resultSel].ID
	}
	a.resultsSig.Set(filtered)
	a.selectedIDSig.Set(selID)
	a.filterVerSig.Set(a.filterVerSig.Peek() + 1)
}

func compareParts(mode SortMode, x, y *Part) int {
	var c int
	switch mode {
	case SortBHS:
		c = strings.Compare(x.bhsLower, y.bhsLower)
	case SortName:
		c = strings.Compare(x.nameLower, y.nameLower)
	case SortManufacturer:
		c = strings.Compare(x.mfrLower, y.mfrLower)
	case SortSpec:
		c = strings.Compare(x.specLower, y.specLower)
	case SortUpdated:
		c = strings.Compare(y.UpdatedAt, x.UpdatedAt)
	}
	if c != 0 {
		return c
	}
	if x.SourceFile != y.SourceFile {
		return strings.Compare(x.SourceFile, y.SourceFile)
	}
	if x.SourceSheet != y.SourceSheet {
		return strings.Compare(x.SourceSheet, y.SourceSheet)
	}
	if x.SourceRow != y.SourceRow {
		return int(x.SourceRow - y.SourceRow)
	}
	return strings.Compare(x.BHSNo, y.BHSNo)
}

func (a *app) setSort(label string) {
	a.sortLabel, a.cfg.SortMode, a.cfg.SortDesc = label, sortModeFromLabel(label), a.sortDesc
	a.sortLabelSig.Set(label)
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
}

func (a *app) setSortDesc(desc bool) {
	a.sortDesc, a.cfg.SortDesc = desc, desc
	a.sortDescSig.Set(desc)
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
}

func (a *app) clearFilters() {
	a.filterStatus, a.filterCategory, a.filterMfr, a.filterTypes = 0, "", "", 0
	a.cfg.CategoryFilter, a.cfg.ManufacturerFilter, a.cfg.DatasheetOnly = "", "", false
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
}

func (a *app) selectWorkbook(idx int) {
	a.workbookSel, a.sheetSel = idx, -1
	a.workbookSelSig.Set(idx)
	a.sheetSelSig.Set(-1)
	a.syncSheetChoices()
	a.refreshResults(0)
}

func (a *app) syncSheetChoices() {
	b := a.selectedBook()
	if b == nil {
		a.sheetChoicesSig.Set(nil)
		a.sheetChoiceSig.Set("")
		return
	}
	out := make([]string, 0, len(b.Sheets)+1)
	out = append(out, fmt.Sprintf("全部工作表 (%s 件)", formatInt(b.Count)))
	for _, sh := range b.Sheets {
		out = append(out, fmt.Sprintf("%s (%s 件)", sh.Name, formatInt(sh.Count)))
	}
	a.sheetChoicesSig.Set(out)
	idx := a.sheetSel + 1
	if idx < 0 || idx >= len(out) {
		idx = 0
	}
	a.sheetChoiceSig.Set(out[idx])
}

func (a *app) chooseSheet(label string) {
	if idx := slices.Index(a.sheetChoicesSig.Peek(), label); idx >= 0 {
		a.sheetSel = idx - 1
		a.sheetSelSig.Set(a.sheetSel)
		a.refreshResults(0)
		a.detailScroll.ScrollTo(0, 0)
	}
}

func (a *app) stepSheet(delta int) {
	b := a.selectedBook()
	if b == nil || len(b.Sheets) == 0 {
		return
	}
	next := a.sheetSel + delta
	if next < -1 {
		next = len(b.Sheets) - 1
	} else if next >= len(b.Sheets) {
		next = -1
	}
	a.sheetSel = next
	a.sheetSelSig.Set(next)
	a.syncSheetChoices()
	a.refreshResults(0)
	a.detailScroll.ScrollTo(0, 0)
}

func (a *app) jumpToPart(number string) bool {
	number = strings.TrimSpace(number)
	if number == "" {
		return false
	}
	for _, match := range []func(*Part) bool{
		func(p *Part) bool { return strings.EqualFold(p.BHSNo, number) },
		func(p *Part) bool { return strings.EqualFold(p.RelatedPart, number) },
		func(p *Part) bool { return strings.EqualFold(p.AlternateNo, number) },
	} {
		if i := slices.IndexFunc(a.results, match); i >= 0 {
			a.resultSel, a.inspectorOpen = i, true
			a.selectedIDSig.Set(a.results[i].ID)
			a.inspectorSig.Set(true)
			a.detailScroll.ScrollTo(0, 0)
			if a.resultListEl != nil {
				a.resultListEl.ScrollTo(i, 0)
			}
			return true
		}
	}
	for _, p := range a.parts {
		if strings.EqualFold(p.BHSNo, number) {
			a.query, a.workbookSel, a.sheetSel, a.inspectorOpen = number, -1, -1, true
			a.querySig.Set(number)
			a.workbookSelSig.Set(-1)
			a.sheetSelSig.Set(-1)
			a.refreshResults(p.ID)
			a.inspectorSig.Set(true)
			a.detailScroll.ScrollTo(0, 0)
			return true
		}
	}
	return false
}

func (a *app) showPartSource(p *Part) {
	i := slices.IndexFunc(a.books, func(b WorkbookInfo) bool { return b.SourceFile == p.SourceFile })
	if p.SourceFile == "" || i < 0 {
		return
	}
	shName := valueOr(p.SourceSheet, p.Subcategory)
	a.workbookSel, a.sheetSel = i, slices.IndexFunc(a.books[i].Sheets, func(s SheetInfo) bool { return s.Name == shName })
	a.workbookSelSig.Set(a.workbookSel)
	a.sheetSelSig.Set(a.sheetSel)
	a.syncSheetChoices()
	a.query = ""
	a.querySig.Set("")
	a.refreshResults(p.ID)
}

func (a *app) openAdd() {
	a.editing, a.draft = false, Part{Status: "active", Unit: "个", Origin: "manual"}
	if b := a.selectedBook(); b != nil {
		a.draft.Category = b.Category
		if sh := a.selectedSheet(); sh != "" {
			a.draft.SourceFile, a.draft.SourceSheet, a.draft.Subcategory = b.SourceFile, sh, sh
		}
	}
	a.formOpen = true
	a.formOpenSig.Set(true)
}

func (a *app) openEdit() {
	if p := a.selectedPart(); p != nil {
		a.editing, a.draft, a.formOpen = true, *p, true
		a.formOpenSig.Set(true)
	}
}

func (a *app) duplicateDraftCount(bhs string) int {
	bhs = strings.TrimSpace(bhs)
	n := 0
	for _, p := range a.parts {
		if bhs != "" && p.BHSNo == bhs && p.ID != a.draft.ID {
			n++
		}
	}
	return n
}

func (a *app) savePartDraft(p Part) string {
	p.BHSNo, p.Category = cleanField(p.BHSNo), cleanField(p.Category)
	p.DescriptionCN, p.DescriptionEN = cleanField(p.DescriptionCN), cleanField(p.DescriptionEN)
	p.Spec, p.Manufacturer = cleanField(p.Spec), cleanField(p.Manufacturer)
	p.OrderNo, p.Unit = cleanField(p.OrderNo), cleanField(p.Unit)
	p.Dispo, p.Cert = cleanField(p.Dispo), cleanField(p.Cert)
	p.Machine, p.Remark = cleanField(p.Machine), strings.TrimSpace(p.Remark)
	if p.BHSNo == "" {
		return "零件号不能为空。"
	}
	if p.Category == "" {
		return "类别不能为空。"
	}
	if p.SourceFile != "" && p.SourceSheet == "" {
		p.SourceFile = ""
	}
	if p.SourceFile == "" {
		p.SourceSheet = ""
	}
	p.Origin = valueOr(p.Origin, "manual")
	keepID := p.ID
	if _, err := a.store.SavePart(context.Background(), &p, !a.editing); err != nil {
		return "保存失败：" + err.Error()
	}
	if keepID == 0 {
		keepID = p.ID
	}
	a.formOpen = false
	a.formOpenSig.Set(false)
	if err := a.reload(keepID); err != nil {
		a.toast("保存成功，但重新读取失败：" + err.Error())
		return ""
	}
	a.toast("已保存 " + p.BHSNo)
	return ""
}

// Theme & Font Scale.
var desktopIsDark = func() bool { return mygo.Theme.IsDark() }

func (a *app) setFontScale(scale float64) {
	if c := float64(clampFontScale(scale)); c != a.cfg.FontScale {
		a.cfg.FontScale = c
		a.fontScaleSig.Set(c)
		_ = saveConfig(a.exeDir, a.cfg)
	}
}

func (a *app) toggleTheme() {
	if a.cfg.Theme == "light" || (a.cfg.Theme == "auto" && a.lightTheme) {
		a.cfg.Theme = "dark"
		a.toast("已切换为深色外观")
	} else {
		a.cfg.Theme = "light"
		a.toast("已切换为浅色外观")
	}
	a.applyTheme()
	_ = saveConfig(a.exeDir, a.cfg)
}

func (a *app) applyTheme() {
	switch a.cfg.Theme {
	case "light":
		a.lightTheme = true
	case "dark":
		a.lightTheme = false
	default:
		if a.appReady || mygo.App.IsReady() {
			a.systemDark = desktopIsDark()
			a.lightTheme = !a.systemDark
		} else {
			a.lightTheme = false
		}
	}
	a.lightThemeSig.Set(a.lightTheme)
	a.themeModeSig.Set(themeModeIndex(a.cfg.Theme))
	if a.uiCtx != nil {
		if a.lightTheme {
			a.uiCtx.SetTheme(themeLight)
		} else {
			a.uiCtx.SetTheme(themeDark)
		}
	}
}

func (a *app) themeButton() (string, string) {
	if a.cfg.Theme == "light" || (a.cfg.Theme == "auto" && !a.systemDark) {
		if a.cfg.Theme == "auto" {
			return "moon", "外观跟随系统（浅色），点击切换为深色"
		}
		return "moon", "浅色外观，点击切换为深色"
	}
	if a.cfg.Theme == "auto" {
		return "sun", "外观跟随系统（深色），点击切换为浅色"
	}
	return "sun", "深色外观，点击切换为浅色"
}

func (a *app) openDatasheetSettings() { a.datasheetModalOpen = true; a.settingsOpenSig.Set(true) }

func (a *app) savePathsSettings(dsText, mlText, exclText, readerText string) string {
	dsPaths := cleanPathList(strings.Split(dsText, "\n"))
	if len(dsPaths) == 0 {
		dsPaths = []string{`..\PartPDF_merged`, `PartPDF_merged`}
	}
	pathsChanged := !slices.EqualFunc(a.cfg.DatasheetPaths, dsPaths, strings.EqualFold)
	a.cfg.DatasheetPaths = dsPaths
	mlPaths := cleanPathList(strings.Split(mlText, "\n"))
	if len(mlPaths) == 0 {
		mlPaths = []string{`..\Masterlist`, `Masterlist`}
	}
	a.cfg.MasterlistPaths, a.cfg.ExcludedWorkbooks = mlPaths, cleanPathList(strings.Split(exclText, "\n"))
	if reader := strings.TrimSpace(readerText); reader != "" {
		if !filepath.IsAbs(reader) {
			reader = filepath.Join(a.exeDir, reader)
		}
		if abs, err := filepath.Abs(reader); err == nil {
			reader = abs
		}
		if !fileExists(reader) {
			return "只读阅读器路径不存在：" + reader
		}
		a.cfg.PDFReaderPath = reader
	} else {
		a.cfg.PDFReaderPath = ""
	}
	if err := saveConfig(a.exeDir, a.cfg); err != nil {
		return "保存配置文件失败: " + err.Error()
	}
	a.applyTraySetting()
	if pathsChanged {
		a.pdfScanner.SetPaths(dsPaths)
		a.scanDatasheetsAsync(true)
	} else {
		a.toast("路径配置已更新并保存")
	}
	a.restartAutoSync()
	a.datasheetModalOpen = false
	a.settingsOpenSig.Set(false)
	return ""
}

func (a *app) ensureLocalWorkbook(filename string) (string, error) {
	if local := localWorkbookFor(a.exeDir, filename); local != "" {
		return local, nil
	}
	for _, src := range resolveAllExcelPaths(a.exeDir, filename, a.cfg.MasterlistPaths) {
		dst := localWorkbookPath(a.exeDir, filename)
		if err := copyFileAtomic(src, dst); err != nil {
			return "", fmt.Errorf("复制原表副本失败: %w", err)
		}
		return dst, nil
	}
	return "", fmt.Errorf("未在原表目录中找到文件：%s，请先配置原表路径", filename)
}

func (a *app) openExcelFile(filename string) {
	if _, err := a.ensureLocalWorkbook(filename); err != nil {
		a.toast(err.Error())
		return
	}
	if err := openWorkbookInExcel(a.exeDir, filename, a.cfg.ExcelPassword, a.cfg.OpenExcelPassword); err != nil {
		a.toast("打开 Excel 失败: " + err.Error())
		return
	}
	a.toast("已打开本地副本: " + filename)
}

func (a *app) locateExcelFile(filename string) {
	resolved, err := a.ensureLocalWorkbook(filename)
	if err != nil {
		a.toast(err.Error())
		return
	}
	mygo.Shell.ShowItemInFolder(resolved)
}

func (a *app) triggerSync(dryRun bool) {
	a.syncModalOpen = true
	a.syncOpenSig.Set(true)
	a.syncRunningSig.Set(true)
	a.syncDryRunSig.Set(dryRun)
	a.syncResultSig.Set(nil)
	a.syncErrSig.Set("")
	go func() {
		res, err := syncExcelMasterlist(context.Background(), a.store, a.exeDir, a.cfg.MasterlistPaths, a.cfg.ExcludedWorkbooks, dryRun)
		a.publish(func() {
			a.syncRunningSig.Set(false)
			if err != nil {
				a.syncErrSig.Set(err.Error())
				return
			}
			a.syncResultSig.Set(res)
			if !dryRun && (res.NewPartsAdded > 0 || res.UpdatedParts > 0) {
				_ = a.reload(0)
			}
		})
	}()
}

// File list, datasheet scanning & system tray.
func (a *app) openFileList() {
	a.fileListQuery, a.fileListOnlyPart = "", false
	a.refreshFileListDisplay()
	a.fileListOpenSig.Set(true)
}

func (a *app) refreshFileListDisplay() {
	var files []PDFFile
	if a.fileListOnlyPart {
		if p := a.selectedPart(); p != nil {
			files = a.pdfScanner.FindForBHS(p.BHSNo)
		}
	} else {
		files = a.pdfScanner.SearchPDFs(a.fileListQuery)
	}
	grouped := map[string][]PDFFile{}
	var dirs []string
	for _, f := range files {
		if _, ok := grouped[f.Dir]; !ok {
			dirs = append(dirs, f.Dir)
		}
		grouped[f.Dir] = append(grouped[f.Dir], f)
	}
	slices.SortFunc(dirs, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	rows := make([]fileRow, 0, len(files)+len(dirs))
	for _, dir := range dirs {
		rows = append(rows, fileRow{dir: dir, header: true, count: len(grouped[dir])})
		for _, f := range grouped[dir] {
			rows = append(rows, fileRow{dir: dir, file: f})
		}
	}
	a.fileListRowsSig.Set(rows)
	a.fileListCountSig.Set(len(files))
	a.fileListDirCntSig.Set(len(dirs))
}

func (a *app) scanDatasheetsAsync(manual bool) {
	if a.pdfScanner.Scanning() {
		a.toast("正在扫描数据手册，请稍候")
		return
	}
	a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
	go func() {
		start := time.Now()
		a.pdfScanner.Scan()
		cnt, elapsed := a.pdfScanner.Count(), time.Since(start)
		a.publish(func() {
			a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
			if a.fileListOpenSig.Peek() {
				a.refreshFileListDisplay()
			}
			a.refreshTray()
			if manual {
				a.toast(fmt.Sprintf("数据手册扫描完成：%s 份 PDF，用时 %.1f 秒", formatInt(cnt), elapsed.Seconds()))
			}
		})
	}()
}

func (a *app) syncFileListAsync() {
	if a.fileListSyncingSig.Peek() || a.pdfScanner.Scanning() {
		return
	}
	a.fileListSyncingSig.Set(true)
	a.fileListStatusSig.Set("正在同步文件列表...")
	go func() {
		start := time.Now()
		added, removed, kept, err := a.pdfScanner.SyncFileList()
		elapsed := time.Since(start)
		a.publish(func() {
			a.fileListSyncingSig.Set(false)
			a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
			a.refreshFileListDisplay()
			a.refreshTray()
			if err != nil {
				a.fileListStatusSig.Set("同步失败：" + err.Error())
				return
			}
			a.fileListStatusSig.Set(fmt.Sprintf("同步完成：新增 %d 份，移除 %d 份，沿用缓存 %d 份，共 %s 份，用时 %.1f 秒",
				added, removed, kept, formatInt(a.pdfScanner.Count()), elapsed.Seconds()))
		})
	}()
}

func (a *app) fileLibraryMeta() string {
	cnt, scanning, since := a.pdfScanner.Count(), a.pdfScanner.Scanning(), "尚未建立索引"
	if at := a.pdfScanner.ScannedAt(); !at.IsZero() {
		switch {
		case a.pdfScanner.FromCache():
			d := time.Since(at)
			switch {
			case d < time.Minute:
				since = fmt.Sprintf("索引来自缓存（%d 秒前）", int(d.Seconds()))
			case d < time.Hour:
				since = fmt.Sprintf("索引来自缓存（%d 分钟前）", int(d.Minutes()))
			case d < 24*time.Hour:
				since = fmt.Sprintf("索引来自缓存（%d 小时前）", int(d.Hours()))
			default:
				since = fmt.Sprintf("索引来自缓存（%d 天前）", int(d.Hours()/24))
			}
		case scanning:
			since = "正在扫描..."
		default:
			since = fmt.Sprintf("索引更新于 %s", at.Format("01.02 15:04:05"))
		}
	} else if scanning {
		since = "正在扫描..."
	}
	return fmt.Sprintf("%s 份 PDF · %d 个根目录 · %s", formatInt(cnt), len(a.pdfScanner.Paths()), since)
}

func (a *app) openPDFInDefault(path string) {
	if err := a.OpenDatasheetPDF(path); err != nil {
		a.toast("打开 PDF 失败: " + err.Error())
		return
	}
	if a.cfg.ReadOnlyPDF {
		a.toast("已以只读方式打开手册")
	}
}

func (a *app) setupTray() {
	ic := trayIconBytes
	if len(ic) == 0 {
		ic = appIconBytes
	}
	if !a.cfg.TrayEnabled || len(ic) == 0 {
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "bhs-masterlist", Icon: ic, ToolTip: "电气柜器件库 · " + formatInt(a.summary.Total) + " 件", Menu: a.buildTrayMenu()})
	if err != nil {
		a.trayError = err.Error()
		log.Printf("tray: %v", err)
		a.trayStatusSig.Set(a.trayStatusLine())
		return
	}
	a.tray, a.trayReady = tray, true
	a.trayStatusSig.Set(a.trayStatusLine())
	tray.OnClick(a.showFromTray)
	tray.OnRightClick(func() { tray.SetMenu(a.buildTrayMenu()); mygo.RunOnMain(func() { tray.PopUpMenu() }) })
}

func (a *app) refreshTray() {
	if a.tray != nil && a.trayReady {
		a.tray.SetToolTip("电气柜器件库 · " + formatInt(a.summary.Total) + " 件")
	}
}

func (a *app) destroyTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray, a.trayReady = nil, false
	}
	a.trayStatusSig.Set(a.trayStatusLine())
}

func (a *app) applyTraySetting() {
	if a.cfg.TrayEnabled {
		if !a.trayReady {
			a.setupTray()
		}
	} else {
		a.destroyTray()
		if a.cfg.CloseToTray {
			a.cfg.CloseToTray = false
			_ = saveConfig(a.exeDir, a.cfg)
		}
	}
	a.trayStatusSig.Set(a.trayStatusLine())
}

func (a *app) buildTrayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{ID: "show", Label: "打开器件库", Click: func(*mygo.MenuItem, *mygo.Window) { a.showFromTray() }},
		{ID: "library", Label: "手册库文件列表...", Click: func(*mygo.MenuItem, *mygo.Window) { a.showFromTray(); a.publish(a.openFileList) }},
		{ID: "scan", Label: "重新扫描数据手册", Click: func(*mygo.MenuItem, *mygo.Window) { a.scanDatasheetsAsync(false) }},
		mygo.Separator(),
		{ID: "tray", Label: "关闭窗口时最小化到状态栏", Type: mygo.MenuItemCheckbox, Checked: a.cfg.CloseToTray, Click: func(item *mygo.MenuItem, _ *mygo.Window) {
			a.publish(func() {
				a.cfg.CloseToTray = item.IsChecked()
				a.trayStatusSig.Set(a.trayStatusLine())
				_ = saveConfig(a.exeDir, a.cfg)
			})
		}},
		mygo.Separator(),
		{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.quitting = true
			if a.store != nil {
				_ = a.store.Close()
				a.store = nil
			}
			a.destroyTray()
			mygo.App.Quit()
		}},
	})
}

func (a *app) showFromTray() {
	if a.win == nil {
		return
	}
	win := a.win
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		if !win.IsVisible() {
			win.Show()
		}
		if win.IsMinimized() {
			win.Restore()
		}
		win.Focus()
		win.SetSkipTaskbar(false)
	})
}

func (a *app) handleClose(e *mygo.CloseEvent) {
	if !a.quitting && a.cfg.CloseToTray && a.cfg.TrayEnabled && a.trayReady {
		e.PreventDefault()
		a.win.Hide()
		a.win.SetSkipTaskbar(true)
	}
}

func (a *app) trayStatusLine() string {
	switch {
	case !a.cfg.TrayEnabled:
		return "状态栏图标已关闭"
	case a.trayError != "":
		return "状态栏图标创建失败：" + a.trayError
	case !a.trayReady:
		return "状态栏图标未创建（窗口尚未就绪）"
	case a.cfg.CloseToTray:
		return "状态栏图标已启用，关闭窗口时隐藏到状态栏"
	default:
		return "状态栏图标已启用"
	}
}

func statusLabel(status string) string { return valueOr(statusLabels[status], "有效") }
func cleanField(s string) string       { return strings.Join(strings.Fields(strings.TrimSpace(s)), " ") }

func statusValue(label string) string {
	if label == "停用" {
		return "inactive"
	}
	if label == "历史" {
		return "obsolete"
	}
	return "active"
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func formatInt(n int) string {
	t := fmt.Sprintf("%d", n)
	for i := len(t) - 3; i > 0; i -= 3 {
		t = t[:i] + "," + t[i:]
	}
	return t
}

func formatImportedAt(v string) string {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.Format("2006.01.02 / 15:04")
	}
	return v
}

func originalTableName(file string) string {
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if len(stem) >= 14 && strings.EqualFold(stem[:14], "master e-list_") {
		return stem[14:]
	}
	return stem
}

func splitPartNumbers(value string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(" ,;/\n\r\t|、；，", r) }) {
		if f = strings.Trim(f, "()[]{}."); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func looksLikePartNumber(token string) bool {
	if len(token) < 6 {
		return false
	}
	digits := 0
	for _, r := range token {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '.':
		default:
			return false
		}
	}
	return digits >= 4
}
