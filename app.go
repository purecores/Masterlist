package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type matchKind uint8

const (
	matchNone matchKind = iota
	matchDirect
	matchSynonym
	matchTypo
	matchSubseq
)

type partMatchInfo struct {
	score      int
	kind       matchKind
	badgeLabel string
	badgeTip   string
	extraTerms []string
}

type fileRow struct {
	dir    string
	file   PDFFile
	header bool
	count  int
}

type app struct {
	win                                                                    *mygo.Window
	dbPath, exeDir, query, lastQuery, sortLabel, filterCategory, filterMfr string
	trayError, fileListQuery                                               string
	store                                                                  *Store
	cfg                                                                    Config
	tray                                                                   *mygo.Tray
	summary, allSummary                                                    Summary
	parts, allParts, extParts, results, resultsBuf                         []*Part
	books, allBooks                                                        []WorkbookInfo
	extBook                                                                WorkbookInfo
	enrichMap                                                              map[string]*PartEnrichment
	activeTokens                                                           []queryToken
	matchInfo                                                              map[int64]partMatchInfo
	workbookSel, sheetSel, resultSel, filterStatus, filterTypes            int
	filterEnrich                                                           int
	loading, trayReady, quitting, sortDesc, inspectorOpen                  bool
	formOpen, editing, datasheetModalOpen, syncModalOpen                   bool
	lightTheme, systemDark, appReady, fileListOnlyPart                     bool
	draft                                                                  Part
	pdfScanner                                                             *PDFScanner
	autoSync                                                               autoSyncState
	autoPDFSync                                                            autoSyncState

	loadingSig, sortDescSig, inspectorSig, detailPinnedSig      *ui.Signal[bool]
	lightThemeSig, formOpenSig, settingsOpenSig, syncOpenSig    *ui.Signal[bool]
	syncRunningSig, syncDryRunSig, fileListOpenSig              *ui.Signal[bool]
	pdfSyncOpenSig, pdfSyncRunningSig                           *ui.Signal[bool]
	fileListSyncingSig, surfaceFrostSig, compactModeSig         *ui.Signal[bool]
	wbPopOpenSig, sheetPopOpenSig, splitTechSig                 *ui.Signal[bool]
	loadErrSig, sheetChoiceSig, querySig, sortLabelSig          *ui.Signal[string]
	trayStatusSig, syncErrSig, pdfSyncErrSig, fileListStatusSig *ui.Signal[string]
	wbFilterSig, sheetFilterSig, colorThemeSig               *ui.Signal[string]
	workbookSelSig, sheetSelSig, filterVerSig, themeModeSig  *ui.Signal[int]
	surfaceModeSig, densityModeSig, themesVerSig             *ui.Signal[int]
	pdfVerSig, fileListCountSig, fileListDirCntSig           *ui.Signal[int]
	searchVerSig, extCountSig, extHitCntSig, headingVerSig   *ui.Signal[int]
	selectedIDSig                                            *ui.Signal[int64]
	fontScaleSig                                             *ui.Signal[float64]
	summarySig                                               *ui.Signal[Summary]
	booksSig                                                 *ui.Signal[[]WorkbookInfo]
	resultsSig                                               *ui.Signal[[]*Part]
	sheetChoicesSig                                          *ui.Signal[[]string]
	syncResultSig                                            *ui.Signal[*SyncResult]
	pdfSyncReportSig                                         *ui.Signal[*PDFSyncReport]
	fileListRowsSig                                          *ui.Signal[[]fileRow]
	colWidthsSig                                             *ui.Signal[[7]float32]
	compactWidthsSig                                         *ui.Signal[[5]float32]
	tokensSig                                                *ui.Signal[ThemeTokens]

	searchEl     ui.Element
	detailScroll *ui.ScrollState
	resultListEl *ui.ListElement[*Part, int64]
	uiCtx        *ui.Context
	bom          *bomWorkspace
}

const extWorkbookSel = -2

var (
	filterStatusOptions = []string{"全部状态", "有效", "停用", "历史"}
	filterTypeOptions   = []string{"全部器件", "有数据手册", "无数据手册"}
	filterEnrichOptions = []string{
		"全部 (不限)",
		"SAP 风险预警 (原表有效但 SAP 停用/淘汰)",
		"SAP 有后续替代料",
		"EPLAN 常用件 (Common)",
	}
	statusLabels  = map[string]string{"active": "有效", "inactive": "停用", "obsolete": "历史"}
	categoryNames = map[string]string{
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
		"断路器":       {"breaker", "空开", "微断", "mcb", "mccb", "circuit breaker"},
		"空开":        {"断路器", "微断", "breaker", "mcb", "circuit breaker"},
		"微断":        {"断路器", "空开", "mcb", "circuit breaker"},
		"breaker":   {"断路器", "空开", "微断", "mcb", "mccb"},
		"mcb":       {"断路器", "空开", "微断", "circuit breaker"},
		"端子":        {"terminal", "端子排", "wago", "万可"},
		"端子排":       {"terminal", "端子", "terminal block"},
		"terminal":  {"端子", "端子排", "wago"},
		"继电器":       {"relay", "contactor", "接触器"},
		"relay":     {"继电器", "接触器"},
		"接触器":       {"contactor", "relay", "继电器"},
		"contactor": {"接触器", "继电器"},
		"电源":        {"power supply", "dc power", "psu", "开关电源", "24v"},
		"开关电源":      {"power supply", "dc power", "psu", "电源"},
		"psu":       {"power supply", "dc power", "电源"},
		"变压器":       {"transformer"}, "transformer": {"变压器"},
		"变频器":      {"inverter", "vfd", "drive", "frequency"},
		"inverter": {"变频器", "vfd", "drive"},
		"熔断器":      {"fuse", "保险丝", "熔芯"}, "保险丝": {"fuse", "熔断器"}, "fuse": {"熔断器", "保险丝"},
		"线槽": {"cable duct", "wire channel", "duct", "槽"},
		"导轨": {"din rail", "rail"}, "rail": {"导轨"},
		"电机": {"motor", "马达"}, "马达": {"motor", "电机"}, "motor": {"电机", "马达"},
		"开关": {"switch"}, "switch": {"开关"},
		"限位": {"limit switch", "限位开关"}, "急停": {"emergency stop", "e-stop", "急停模块"},
		"传感器": {"sensor", "光电", "接近开关", "proximity"}, "sensor": {"传感器"},
		"光电": {"sensor", "photoelectric", "传感器"}, "接近开关": {"proximity", "inductive", "传感器"},
		"编码器": {"encoder"}, "encoder": {"编码器"},
		"按钮": {"push button", "button"}, "button": {"按钮"},
		"指示灯": {"pilot light", "indicator", "lamp", "light", "信号灯"},
		"风扇":  {"fan", "cooling", "散热"}, "fan": {"风扇"},
		"空调":  {"air conditioner", "cooling"},
		"滤波器": {"filter", "emc"}, "filter": {"滤波器"},
		"电缆": {"cable", "wire", "电线", "线缆"}, "电线": {"wire", "cable", "电缆"}, "cable": {"电缆", "电线"},
		"连接器": {"connector", "harting", "重载", "插头", "插座"}, "重载": {"heavy duty", "harting", "connector"},
		"插座": {"socket", "receptacle"}, "插头": {"plug", "connector"},
		"阀门": {"valve", "电磁阀"}, "电磁阀": {"solenoid", "valve", "阀门"},
		"开关柜": {"switch cabinet", "cabinet", "enclosure", "电箱", "机柜"},
		"电箱":  {"cabinet", "enclosure", "开关柜"}, "机柜": {"cabinet", "enclosure", "开关柜"},
		"铝板":  {"aluminum", "plate", "anodized"},
		"触摸屏": {"hmi", "touch panel", "display", "pc"}, "hmi": {"触摸屏", "touch panel"},
		"浪涌": {"surge", "spd", "防雷"}, "防雷": {"surge", "spd", "浪涌"},
		"温控":  {"thermostat", "temperature"},
		"蜂鸣器": {"horn", "buzzer", "alarm"},
		"万可":  {"wago"}, "西门子": {"siemens"}, "施耐德": {"schneider"},
		"魏德米勒": {"weidmuller"}, "菲尼克斯": {"phoenix"}, "欧姆龙": {"omron"},
		"伦茨": {"lenze"}, "倍福": {"beckhoff"}, "巴鲁夫": {"balluff"},
		"易福门": {"ifm"}, "施克": {"sick"}, "费斯托": {"festo"},
		"芬德": {"finder"}, "威纳尔": {"woehner"}, "威图": {"rittal"},
		"穆勒": {"moeller", "eaton"},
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
	frost := cfg.SurfaceStyle != "clean"
	compact := cfg.ListDensity != "comfort"
	surfaceIdx, densityIdx := 0, 0
	if !frost {
		surfaceIdx = 1
	}
	if !compact {
		densityIdx = 1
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
		pdfSyncOpenSig: ui.NewSignal(false), pdfSyncRunningSig: ui.NewSignal(false),
		pdfSyncErrSig: ui.NewSignal(""), pdfSyncReportSig: ui.NewSignal[*PDFSyncReport](nil),
		fileListOpenSig: ui.NewSignal(false), fileListStatusSig: ui.NewSignal(""), fileListSyncingSig: ui.NewSignal(false),
		fileListRowsSig: ui.NewSignalFunc[[]fileRow](nil, nil), fileListCountSig: ui.NewSignal(0),
		fileListDirCntSig: ui.NewSignal(0), searchVerSig: ui.NewSignal(0),
		extCountSig: ui.NewSignal(0), extHitCntSig: ui.NewSignal(0), headingVerSig: ui.NewSignal(0),
		surfaceFrostSig: ui.NewSignal(frost), compactModeSig: ui.NewSignal(compact),
		surfaceModeSig: ui.NewSignal(surfaceIdx), densityModeSig: ui.NewSignal(densityIdx),
		wbPopOpenSig: ui.NewSignal(false), wbFilterSig: ui.NewSignal(""),
		sheetPopOpenSig: ui.NewSignal(false), sheetFilterSig: ui.NewSignal(""),
		splitTechSig:     ui.NewSignal(cfg.SplitTechParams),
		colorThemeSig:    ui.NewSignal(GetTheme(cfg.ColorTheme).ID()),
		themesVerSig:     ui.NewSignal(0),
		tokensSig:        ui.NewSignal(GetTheme(cfg.ColorTheme).Resolve(false)),
		colWidthsSig:     ui.NewSignal([7]float32{88, 220, 175, 96, 102, 36, 52}),
		compactWidthsSig: ui.NewSignal([5]float32{92, 280, 160, 96, 86}),
		detailScroll:     ui.NewScrollState(),
		bom:              newBomWorkspace(),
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
	maxAge := a.pdfAutoSyncInterval()
	if !a.pdfScanner.HasIndex() || at.IsZero() || (maxAge > 0 && time.Since(at) >= maxAge) {
		a.scanDatasheetsAsync(false)
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		trimProcessMemory()
	}()
}

func (a *app) applyLoaded(parts []*Part, books []WorkbookInfo, summary Summary, keepID int64, selFile, selSheet string) {
	a.allParts, a.allBooks, a.allSummary = parts, books, summary
	if a.store != nil {
		if em := a.store.TakeEnrichments(); em != nil {
			a.enrichMap = em
		}
	}
	a.applyExcludedFilter(keepID, selFile, selSheet)
	if a.bom != nil && a.bom.bomA != nil && a.bom.bomB != nil {
		a.bomRecompute()
	}
}

func (a *app) applyExcludedFilter(keepID int64, selFile, selSheet string) {
	if selFile == "" {
		if b := a.selectedBook(); b != nil {
			selFile, selSheet = b.SourceFile, a.selectedSheet()
		}
	}
	parts, books, summary := a.allParts, a.allBooks, a.allSummary
	if len(a.cfg.ExcludedWorkbooks) > 0 && (len(parts) > 0 || len(books) > 0) {
		exclCache := make(map[string]bool, len(books)+4)
		isExcl := func(sf string) bool {
			if sf == "" {
				return false
			}
			if v, ok := exclCache[sf]; ok {
				return v
			}
			v := isSourceFileExcluded(a.exeDir, sf, a.cfg.MasterlistPaths, a.cfg.ExcludedWorkbooks)
			exclCache[sf] = v
			return v
		}
		fParts := make([]*Part, 0, len(parts))
		var sm Summary
		sm.ImportDate = summary.ImportDate
		for _, p := range parts {
			if isExcl(p.SourceFile) {
				continue
			}
			fParts = append(fParts, p)
			sm.Total++
			switch p.Status {
			case "inactive":
				sm.Inactive++
			case "obsolete":
				sm.Historical++
			default:
				sm.Active++
			}
		}
		fBooks := make([]WorkbookInfo, 0, len(books))
		for _, b := range books {
			if isExcl(b.SourceFile) {
				continue
			}
			fBooks = append(fBooks, b)
			sm.Files++
			sm.Sheets += len(b.Sheets)
		}
		parts, books, summary = fParts, fBooks, sm
	}
	a.parts, a.books, a.summary = parts, books, summary
	a.extParts = nil
	if a.store != nil {
		extCnt, extWb := a.store.ExtendedLibrarySummary(context.Background(), parts)
		a.extBook = extWb
		a.extCountSig.Set(extCnt)
	} else {
		a.extParts, a.extBook = buildExtendedParts(parts, a.enrichMap)
		a.extCountSig.Set(len(a.extParts))
	}
	a.summarySig.Set(summary)
	a.booksSig.Set(books)
	if selFile == virtualEplanSAPFile && a.extBook.Count > 0 {
		a.ensureExtParts()
		a.workbookSel, a.sheetSel = extWorkbookSel, -1
		for j, sh := range a.extBook.Sheets {
			if sh.Name == selSheet {
				a.sheetSel = j
				break
			}
		}
		a.workbookSelSig.Set(a.workbookSel)
		a.sheetSelSig.Set(a.sheetSel)
		a.syncSheetChoices()
	} else if selFile != "" || a.workbookSel >= len(books) || (a.workbookSel == extWorkbookSel && a.extBook.Count == 0) {
		a.workbookSel, a.sheetSel = -1, -1
		if selFile != "" {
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
		}
		a.workbookSelSig.Set(a.workbookSel)
		a.sheetSelSig.Set(a.sheetSel)
		a.syncSheetChoices()
	}
	a.refreshResults(keepID)
	a.refreshTray()
}

func (a *app) ensureExtParts() []*Part {
	if len(a.extParts) > 0 {
		return a.extParts
	}
	if a.store != nil {
		a.extParts, a.extBook = a.store.LoadExtendedParts(context.Background(), a.parts)
		a.extCountSig.Set(len(a.extParts))
		return a.extParts
	}
	if len(a.enrichMap) > 0 {
		a.extParts, a.extBook = buildExtendedParts(a.parts, a.enrichMap)
		a.extCountSig.Set(len(a.extParts))
	}
	return a.extParts
}

func (a *app) releaseExtParts() {
	if a.store != nil && len(a.extParts) > 0 && a.workbookSel != extWorkbookSel {
		a.extParts = nil
		go trimProcessMemory()
	}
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

func (a *app) selectedBook() *WorkbookInfo {
	if a.workbookSel == extWorkbookSel && a.extBook.Count > 0 {
		return &a.extBook
	}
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
	if id := a.selectedIDSig.Peek(); id != 0 {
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
	return a.filterStatus > 0 || a.filterCategory != "" || a.filterMfr != "" || a.filterTypes > 0 || a.filterEnrich > 0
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

type queryToken struct {
	raw     string
	norm    string
	syns    []string
	isASCII bool
}

func parseQueryTokens(q string) []queryToken {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(q)))
	if len(fields) == 0 {
		return nil
	}
	out := make([]queryToken, len(fields))
	for i, f := range fields {
		syns := expandQueryToken(f)
		out[i] = queryToken{raw: f, norm: normalizeAlnum(f), syns: syns[1:], isASCII: isASCII(f)}
	}
	return out
}

// damerauLevenshtein returns edit distance bounded by maxDist (returns maxDist+1 if exceeded).
func damerauLevenshtein(a, b string, maxDist int) int {
	la, lb := len(a), len(b)
	if la-lb > maxDist || lb-la > maxDist {
		return maxDist + 1
	}
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	var prev2, prev1, cur [36]int
	if lb >= len(cur) {
		return maxDist + 1
	}
	for j := 0; j <= lb; j++ {
		prev1[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		rowMin := i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := min(prev1[j]+1, min(cur[j-1]+1, prev1[j-1]+cost))
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if rowMin > maxDist {
			return maxDist + 1
		}
		prev2, prev1 = prev1, cur
	}
	return prev1[lb]
}

func isSubsequence(needle, hay string) bool {
	if len(needle) == 0 || len(needle) > len(hay) {
		return false
	}
	ni := 0
	for i := 0; i < len(hay) && ni < len(needle); i++ {
		if hay[i] == needle[ni] {
			ni++
		}
	}
	return ni == len(needle)
}

func scorePart(p *Part, tokens []queryToken) int {
	return scorePartDetail(p, tokens, true).score
}

// partFieldContains checks whether any searchable text on p (including SearchText & Enrich) contains lowerTarget (0 allocs).
func partAnyContainsFold(p *Part, lowerTarget string) bool {
	if p.SearchText != "" && foldContains(p.SearchText, lowerTarget) {
		return true
	}
	if foldContains(p.BHSNo, lowerTarget) || foldContains(p.DescriptionCN, lowerTarget) ||
		foldContains(p.DescriptionEN, lowerTarget) || foldContains(p.Spec, lowerTarget) ||
		foldContains(p.Manufacturer, lowerTarget) || foldContains(p.OrderNo, lowerTarget) ||
		foldContains(p.Category, lowerTarget) || foldContains(categoryName(p.Category), lowerTarget) ||
		foldContains(p.Remark, lowerTarget) || foldContains(p.AlternateNo, lowerTarget) ||
		foldContains(p.RelatedPart, lowerTarget) || foldContains(p.Machine, lowerTarget) ||
		foldContains(p.SourceFile, lowerTarget) || foldContains(p.SourceSheet, lowerTarget) {
		return true
	}
	if e := p.Enrich; e != nil {
		if foldContains(e.EplanMfr, lowerTarget) || foldContains(e.EplanType, lowerTarget) ||
			foldContains(e.EplanOrder, lowerTarget) || foldContains(e.EplanDesc1, lowerTarget) ||
			foldContains(e.EplanDesc2, lowerTarget) || foldContains(e.EplanDesc3, lowerTarget) ||
			foldContains(e.EplanTech, lowerTarget) || foldContains(e.SAPDesc, lowerTarget) ||
			foldContains(e.SAPMfr, lowerTarget) || foldContains(e.SAPDims, lowerTarget) ||
			foldContains(e.SAPOldNo, lowerTarget) || foldContains(e.SAPFollowUp, lowerTarget) ||
			foldContains(e.SAPStatus, lowerTarget) {
			return true
		}
		if _, zh := globalHeadingDict.Lookup(e.EplanDesc1); zh != "" && foldContains(zh, lowerTarget) {
			return true
		}
	}
	return false
}

func partAnyContainsAlnum(p *Part, normTarget string) bool {
	if p.SearchText != "" && alnumContains(p.SearchText, normTarget) {
		return true
	}
	if alnumContains(p.BHSNo, normTarget) || alnumContains(p.OrderNo, normTarget) ||
		alnumContains(p.Spec, normTarget) || alnumContains(p.DescriptionCN, normTarget) ||
		alnumContains(p.DescriptionEN, normTarget) || alnumContains(p.Manufacturer, normTarget) ||
		alnumContains(p.AlternateNo, normTarget) || alnumContains(p.RelatedPart, normTarget) {
		return true
	}
	if e := p.Enrich; e != nil {
		if alnumContains(e.EplanType, normTarget) || alnumContains(e.EplanOrder, normTarget) ||
			alnumContains(e.EplanTech, normTarget) || alnumContains(e.SAPDims, normTarget) ||
			alnumContains(e.SAPOldNo, normTarget) || alnumContains(e.SAPFollowUp, normTarget) {
			return true
		}
	}
	return false
}

func partBestFuzzyWord(p *Part, normTarget string, maxDist int) (int, string) {
	best, word := 0, ""
	check := func(s string) bool {
		if s == "" {
			return false
		}
		best, word = scanASCIIWordsFuzzy(s, normTarget, maxDist, best, word)
		return best >= 140
	}
	if check(p.SearchText) || check(p.Spec) || check(p.OrderNo) || check(p.DescriptionEN) || check(p.Manufacturer) || check(p.BHSNo) {
		return best, word
	}
	if e := p.Enrich; e != nil {
		if check(e.EplanType) || check(e.EplanOrder) || check(e.EplanTech) || check(e.SAPDesc) || check(e.EplanDesc1) || check(e.EplanMfr) {
			return best, word
		}
	}
	return best, word
}

func scorePartDetail(p *Part, tokens []queryToken, allowFuzzy bool) partMatchInfo {
	var info partMatchInfo
	total := 0
	var fuzzyFrom, fuzzyTo, hiddenField, hiddenVal string
	for _, tk := range tokens {
		best := 0
		tokKind := matchDirect
		matchedTerm := tk.raw
		matchedNorm := tk.norm
		r, n := tk.raw, tk.norm

		if p.BHSNo != "" {
			if foldEqual(p.BHSNo, r) || (n != "" && alnumEqual(p.BHSNo, n)) {
				best = max(best, 10000)
			} else if foldHasPrefix(p.BHSNo, r) || (n != "" && alnumHasPrefix(p.BHSNo, n)) {
				best = max(best, 5000)
			} else if foldContains(p.BHSNo, r) || (len(n) >= 3 && alnumContains(p.BHSNo, n)) {
				best = max(best, 2200)
			}
		}
		if best < 5000 {
			if foldEqual(p.OrderNo, r) || (n != "" && alnumEqual(p.OrderNo, n)) || foldEqual(p.Spec, r) || (n != "" && alnumEqual(p.Spec, n)) {
				best = max(best, 4000)
			} else if foldHasPrefix(p.OrderNo, r) || foldHasPrefix(p.Spec, r) ||
				(len(n) >= 3 && (alnumHasPrefix(p.OrderNo, n) || alnumHasPrefix(p.Spec, n))) {
				best = max(best, 2500)
			} else if foldContains(p.OrderNo, r) || foldContains(p.Spec, r) ||
				(len(n) >= 3 && (alnumContains(p.OrderNo, n) || alnumContains(p.Spec, n))) {
				best = max(best, 1500)
			}
		}
		if best < 1500 {
			if foldEqual(p.DescriptionCN, r) || foldEqual(p.DescriptionEN, r) {
				best = max(best, 1400)
			} else if foldHasPrefix(p.DescriptionCN, r) || foldHasPrefix(p.DescriptionEN, r) {
				best = max(best, 1100)
			} else if foldContains(p.DescriptionCN, r) || foldContains(p.DescriptionEN, r) {
				best = max(best, 850)
			}
		}
		if best < 850 && p.Manufacturer != "" {
			if foldEqual(p.Manufacturer, r) {
				best = max(best, 800)
			} else if foldHasPrefix(p.Manufacturer, r) {
				best = max(best, 650)
			} else if foldContains(p.Manufacturer, r) {
				best = max(best, 500)
			}
		}
		if best == 0 {
			if partAnyContainsFold(p, r) {
				best = 350
			} else if len(n) >= 3 && partAnyContainsAlnum(p, n) {
				best = 320
			}
		}
		if best == 0 {
			for _, syn := range tk.syns {
				if partAnyContainsFold(p, syn) {
					best = 260
					tokKind = matchSynonym
					matchedTerm = syn
					matchedNorm = normalizeAlnum(syn)
					break
				}
			}
		}
		if best == 0 && allowFuzzy && tk.isASCII && len(n) >= 4 {
			maxDist := 1
			if len(n) >= 7 {
				maxDist = 2
			}
			bestSc, bestWord := partBestFuzzyWord(p, n, maxDist)
			if bestSc > 0 {
				best = bestSc
				tokKind = matchTypo
				matchedTerm = bestWord
				matchedNorm = bestWord
			} else if len(n) >= 5 && (alnumSubseq(n, p.Spec) || alnumSubseq(n, p.OrderNo) || alnumSubseq(n, p.BHSNo)) {
				best = 120
				tokKind = matchSubseq
			}
		}
		if best == 0 {
			return partMatchInfo{}
		}
		total += best

		if tokKind == matchSynonym || tokKind == matchTypo {
			if matchedTerm != "" && !slices.Contains(info.extraTerms, matchedTerm) {
				info.extraTerms = append(info.extraTerms, matchedTerm)
			}
		}
		if tokKind > info.kind {
			info.kind = tokKind
			fuzzyFrom, fuzzyTo = tk.raw, matchedTerm
		}
		if hiddenField == "" {
			visHit := false
			if tokKind == matchSubseq {
				visHit = alnumSubseq(n, p.Spec) || alnumSubseq(n, p.BHSNo)
				if !visHit && alnumSubseq(n, p.OrderNo) {
					hiddenField, hiddenVal = "订货号", p.OrderNo
				}
			} else if !visibleMatchesTerm(p, matchedTerm, matchedNorm) {
				hiddenField, hiddenVal = detectHiddenHit(p, matchedTerm, matchedNorm)
			}
		}
	}
	if p.Status == "active" {
		total += 20
	}
	if p.Enrich != nil && strings.EqualFold(p.Enrich.EplanGroup, "common") {
		total += 15
	}
	info.score = total
	if info.kind == matchNone {
		info.kind = matchDirect
	}
	info.badgeLabel, info.badgeTip = formatMatchBadge(info.kind, fuzzyFrom, fuzzyTo, hiddenField, hiddenVal)
	return info
}

func visibleMatchesTerm(p *Part, raw, norm string) bool {
	if raw != "" {
		nameVal := p.DescriptionCN
		if nameVal == "" {
			nameVal = p.DescriptionEN
		}
		if foldContains(p.BHSNo, raw) || foldContains(nameVal, raw) ||
			foldContains(p.Spec, raw) || foldContains(p.Manufacturer, raw) ||
			foldContains(p.SourceLabel(), raw) {
			return true
		}
	}
	if len(norm) >= 3 {
		if alnumContains(p.BHSNo, norm) || alnumContains(p.Spec, norm) {
			return true
		}
	}
	return false
}

func detectHiddenHit(p *Part, raw, norm string) (string, string) {
	check := func(val string, tryAlnum bool) bool {
		if val == "" {
			return false
		}
		if raw != "" && foldContains(val, raw) {
			return true
		}
		if tryAlnum && len(norm) >= 3 && alnumContains(val, norm) {
			return true
		}
		return false
	}
	if p.DescriptionCN != "" && check(p.DescriptionEN, false) {
		return "英文名", p.DescriptionEN
	}
	if check(p.OrderNo, true) {
		return "订货号", p.OrderNo
	}
	for _, alt := range []string{p.AlternateNo, p.RelatedPart, p.CNPartNo, p.DonganPartNo, p.SPartNo} {
		if alt != "" && check(alt, true) {
			return "替代号", alt
		}
	}
	if p.Remark != "" && check(p.Remark, false) {
		return "备注", p.Remark
	}
	if p.Machine != "" && check(p.Machine, false) {
		return "机型", p.Machine
	}
	if check(p.Category, false) || check(categoryName(p.Category), false) {
		return "类别", categoryName(p.Category)
	}
	if p.SourceFile != "" && check(p.SourceFile, false) {
		return "原表", originalTableName(p.SourceFile)
	}
	if e := p.Enrich; e != nil {
		if e.SAPFollowUp != "" && check(e.SAPFollowUp, true) {
			return "替代料", e.SAPFollowUp
		}
		if e.SAPOldNo != "" && check(e.SAPOldNo, true) {
			return "旧料号", e.SAPOldNo
		}
		if e.EplanTech != "" && check(e.EplanTech, true) {
			return "EPLAN参数", e.EplanTech
		}
		if e.SAPDesc != "" && check(e.SAPDesc, false) {
			return "SAP描述", e.SAPDesc
		}
		if e.SAPDims != "" && check(e.SAPDims, true) {
			return "SAP规格", e.SAPDims
		}
	}
	return "", ""
}

func truncateSnippet(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}

func formatMatchBadge(kind matchKind, from, to, hiddenField, hiddenVal string) (string, string) {
	snip := truncateSnippet(hiddenVal, 36)
	switch kind {
	case matchTypo:
		tip := fmt.Sprintf("拼写容错匹配：%s ≈ %s", from, to)
		if hiddenField != "" {
			return "容错·" + hiddenField, fmt.Sprintf("%s（%s：%s）", tip, hiddenField, snip)
		}
		return "容错", tip
	case matchSubseq:
		tip := fmt.Sprintf("字符序列模糊匹配：%s", from)
		if hiddenField != "" {
			return "模糊·" + hiddenField, fmt.Sprintf("%s（%s：%s）", tip, hiddenField, snip)
		}
		return "模糊", tip
	case matchSynonym:
		tip := fmt.Sprintf("同义词匹配：%s → %s", from, to)
		if hiddenField != "" {
			return "同义·" + hiddenField, fmt.Sprintf("%s（%s：%s）", tip, hiddenField, snip)
		}
		return "同义", tip
	default:
		if hiddenField != "" {
			return hiddenField, fmt.Sprintf("%s命中：%s", hiddenField, snip)
		}
		return "", ""
	}
}

func highlightSpans(text string, tokens []queryToken, extraTerms []string, exactStyle, fuzzyStyle s.Attr) []ui.Span {
	if text == "" || len(tokens) == 0 {
		return []ui.Span{{Text: text}}
	}
	const (
		hlNone  uint8 = 0
		hlFuzzy uint8 = 1
		hlExact uint8 = 2
	)
	runeStarts := make([]int, 0, len(text)+1)
	lowerRunes := make([]rune, 0, len(text))
	for i, r := range text {
		runeStarts = append(runeStarts, i)
		lowerRunes = append(lowerRunes, unicode.ToLower(r))
	}
	runeStarts = append(runeStarts, len(text))
	nRunes := len(lowerRunes)
	mark := make([]uint8, nRunes)
	anyMarked := false

	setMark := func(idx int, level uint8) {
		if level > mark[idx] {
			mark[idx] = level
			anyMarked = true
		}
	}

	markSub := func(needle string, level uint8) bool {
		if needle == "" {
			return false
		}
		nr := []rune(strings.ToLower(needle))
		nl := len(nr)
		if nl == 0 || nl > nRunes {
			return false
		}
		hit := false
		for i := 0; i <= nRunes-nl; i++ {
			ok := true
			for j := 0; j < nl; j++ {
				if lowerRunes[i+j] != nr[j] {
					ok = false
					break
				}
			}
			if ok {
				for j := 0; j < nl; j++ {
					setMark(i+j, level)
				}
				hit = true
			}
		}
		return hit
	}

	var normRunes []rune
	var normToOrig []int
	normBuilt := false
	buildNorm := func() {
		if normBuilt {
			return
		}
		normBuilt = true
		normRunes = make([]rune, 0, nRunes)
		normToOrig = make([]int, 0, nRunes)
		for i, r := range lowerRunes {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				normRunes = append(normRunes, r)
				normToOrig = append(normToOrig, i)
			}
		}
	}

	for _, tk := range tokens {
		hit := markSub(tk.raw, hlExact)
		if !hit && len(tk.norm) >= 3 {
			buildNorm()
			nr := []rune(tk.norm)
			nl := len(nr)
			if nl > 0 && nl <= len(normRunes) {
				for i := 0; i <= len(normRunes)-nl; i++ {
					ok := true
					for j := 0; j < nl; j++ {
						if normRunes[i+j] != nr[j] {
							ok = false
							break
						}
					}
					if ok {
						lo, hi := normToOrig[i], normToOrig[i+nl-1]
						for k := lo; k <= hi; k++ {
							setMark(k, hlExact)
						}
						hit = true
					}
				}
			}
		}
		if !hit {
			for _, syn := range tk.syns {
				if markSub(syn, hlFuzzy) {
					hit = true
				}
			}
		}
		if !hit && tk.isASCII && len(tk.norm) >= 4 {
			maxDist := 1
			if len(tk.norm) >= 7 {
				maxDist = 2
			}
			i := 0
			for i < nRunes {
				r := lowerRunes[i]
				if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
					i++
					continue
				}
				j := i + 1
				for j < nRunes && ((lowerRunes[j] >= 'a' && lowerRunes[j] <= 'z') || (lowerRunes[j] >= '0' && lowerRunes[j] <= '9')) {
					j++
				}
				if j-i >= 3 {
					w := string(lowerRunes[i:j])
					if damerauLevenshtein(tk.norm, w, maxDist) <= maxDist {
						for k := i; k < j; k++ {
							setMark(k, hlFuzzy)
						}
						hit = true
					}
				}
				i = j
			}
		}
		if !hit && tk.isASCII && len(tk.norm) >= 5 {
			buildNorm()
			nr := []rune(tk.norm)
			ni := 0
			pos := make([]int, 0, len(nr))
			for i, r := range normRunes {
				if ni < len(nr) && r == nr[ni] {
					pos = append(pos, normToOrig[i])
					ni++
				}
			}
			if ni == len(nr) {
				for _, idx := range pos {
					setMark(idx, hlFuzzy)
				}
			}
		}
	}
	for _, extra := range extraTerms {
		markSub(extra, hlFuzzy)
	}
	if !anyMarked {
		return []ui.Span{{Text: text}}
	}

	out := make([]ui.Span, 0, 5)
	start := 0
	for i := 1; i <= nRunes; i++ {
		if i == nRunes || mark[i] != mark[start] {
			sp := ui.Span{Text: text[runeStarts[start]:runeStarts[i]]}
			switch mark[start] {
			case hlExact:
				sp.Style = exactStyle
			case hlFuzzy:
				sp.Style = fuzzyStyle
			}
			out = append(out, sp)
			start = i
		}
	}
	return out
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

	inExt := a.workbookSel == extWorkbookSel
	pool := a.parts
	if inExt {
		pool = a.ensureExtParts()
	}

	hadQuery := len(a.activeTokens) > 0
	qTokens := parseQueryTokens(a.query)
	selCat, selFile, sheet := "", "", a.selectedSheet()
	if b := a.selectedBook(); b != nil {
		selCat, selFile = b.Category, b.SourceFile
	}
	catF, mfrF, stF, enF := strings.ToLower(a.filterCategory), strings.ToLower(strings.TrimSpace(a.filterMfr)), a.filterStatus, a.filterEnrich

	baseMatch := func(p *Part) bool {
		if isPureLetterBHS(p.BHSNo) {
			return false
		}
		if (!inExt && selCat != "" && p.Category != selCat && p.SourceFile != selFile) ||
			(sheet != "" && p.SourceSheet != sheet && p.Subcategory != sheet) ||
			(stF == 1 && p.Status != "active") || (stF == 2 && p.Status != "inactive") || (stF == 3 && p.Status != "obsolete") ||
			(catF != "" && !foldEqual(p.Category, catF) && !foldEqual(categoryName(p.Category), catF)) ||
			(mfrF != "" && !foldContains(p.Manufacturer, mfrF)) {
			return false
		}
		if a.filterTypes > 0 {
			hasPDF := a.pdfScanner.HasMatch(p.BHSNo)
			if (a.filterTypes == 1 && !hasPDF) || (a.filterTypes == 2 && hasPDF) {
				return false
			}
		}
		switch enF {
		case 1:
			if sapRiskWarning(p) == "" {
				return false
			}
		case 2:
			if p.Enrich == nil || p.Enrich.ValidFollowUp() == "" {
				return false
			}
		case 3:
			if p.Enrich == nil || !strings.EqualFold(p.Enrich.EplanGroup, "common") {
				return false
			}
		}
		return true
	}

	filtered := a.resultsBuf[:0]
	var matches map[int64]partMatchInfo
	if len(qTokens) > 0 {
		matches = make(map[int64]partMatchInfo, 64)
	}
	runPass := func(allowFuzzy bool) {
		filtered = filtered[:0]
		if matches != nil {
			clear(matches)
		}
		for _, p := range pool {
			if !baseMatch(p) {
				continue
			}
			if len(qTokens) > 0 {
				mi := scorePartDetail(p, qTokens, allowFuzzy)
				if mi.score == 0 {
					continue
				}
				matches[p.ID] = mi
			}
			filtered = append(filtered, p)
		}
	}
	runPass(false)
	if len(filtered) == 0 && len(qTokens) > 0 {
		runPass(true)
	}
	a.resultsBuf = filtered

	if len(filtered) > 1 {
		mode, desc := sortModeFromLabel(a.sortLabel), a.sortDesc
		slices.SortFunc(filtered, func(x, y *Part) int {
			if matches != nil {
				if sx, sy := matches[x.ID].score, matches[y.ID].score; sx != sy {
					return sy - sx
				}
			}
			return comparePartsOrdered(mode, desc, x, y)
		})
	}

	queryChanged := a.query != a.lastQuery
	a.lastQuery = a.query
	a.activeTokens = qTokens
	a.matchInfo = matches
	a.results, a.resultSel = filtered, -1
	if keepID != 0 {
		a.resultSel = slices.IndexFunc(filtered, func(p *Part) bool { return p.ID == keepID })
	}
	if a.resultSel == -1 && len(filtered) > 0 {
		a.resultSel = 0
	}
	var selID int64
	if a.resultSel >= 0 {
		selID = filtered[a.resultSel].ID
	}
	extHits := 0
	if !inExt && len(filtered) == 0 && len(qTokens) > 0 && a.extCountSig.Peek() > 0 {
		extHits = a.countExtMatches(qTokens)
	}
	a.extHitCntSig.Set(extHits)
	a.resultsSig.Set(filtered)
	a.selectedIDSig.Set(selID)
	a.filterVerSig.Set(a.filterVerSig.Peek() + 1)
	if len(qTokens) > 0 || hadQuery {
		a.searchVerSig.Set(a.searchVerSig.Peek() + 1)
	}
	if queryChanged && a.resultListEl != nil && len(filtered) > 0 {
		a.resultListEl.ScrollTo(0, s.Start)
	}
}

func (a *app) countExtMatches(qTokens []queryToken) int {
	if len(qTokens) == 0 || a.extCountSig.Peek() == 0 {
		return 0
	}
	ext := a.ensureExtParts()
	cnt := 0
	for _, p := range ext {
		if scorePartDetail(p, qTokens, false).score > 0 {
			cnt++
		}
	}
	if cnt == 0 {
		for _, p := range ext {
			if scorePartDetail(p, qTokens, true).score > 0 {
				cnt++
			}
		}
	}
	return cnt
}

func isLeadingNineBHS(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) > 0 && s[0] == '9'
}

func comparePartsOrdered(mode SortMode, desc bool, x, y *Part) int {
	if mode == SortBHS {
		if (x.BHSNo == "") != (y.BHSNo == "") {
			if x.BHSNo == "" {
				return 1
			}
			return -1
		}
		xNine, yNine := isLeadingNineBHS(x.BHSNo), isLeadingNineBHS(y.BHSNo)
		if xNine != yNine {
			if xNine {
				return 1
			}
			return -1
		}
	}
	c := compareParts(mode, x, y)
	if desc {
		return -c
	}
	return c
}

func compareParts(mode SortMode, x, y *Part) int {
	var c int
	switch mode {
	case SortBHS:
		c = compareNaturalBHSFold(x.BHSNo, y.BHSNo)
	case SortName:
		c = compareFold(x.Name(), y.Name())
	case SortManufacturer:
		c = compareFold(x.Manufacturer, y.Manufacturer)
	case SortSpec:
		c = compareFold(x.Spec, y.Spec)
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

func runeVisualPx(r rune, fontSize float32, mono bool) float32 {
	if r >= 0x2E80 {
		if mono {
			return 1.04 * fontSize
		}
		return 1.02 * fontSize
	}
	if mono {
		return 0.62 * fontSize
	}
	switch {
	case r >= 'A' && r <= 'Z':
		return 0.72 * fontSize
	case r >= '0' && r <= '9':
		return 0.63 * fontSize
	case r == ' ' || r == '.' || r == '-' || r == '/' || r == ',' || r == 'i' || r == 'l' || r == 'I':
		return 0.36 * fontSize
	default:
		return 0.58 * fontSize
	}
}

func visualTextPx(s string, fontSize float32) float32 {
	var total float32
	for _, r := range s {
		total += runeVisualPx(r, fontSize, false)
	}
	return total
}

// truncateMiddleToPx shortens text by replacing its middle with "..." while keeping
// both its leading prefix and trailing suffix intact whenever visual width exceeds maxPx.
func truncateMiddleToPx(text string, maxPx, fontSize float32, mono bool) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || maxPx <= 0 {
		return text, false
	}
	runes := []rune(text)
	widths := make([]float32, len(runes))
	var total float32
	for i, r := range runes {
		w := runeVisualPx(r, fontSize, mono)
		widths[i] = w
		total += w
	}
	if total <= maxPx || len(runes) <= 5 {
		return text, false
	}
	ellipsisW := runeVisualPx('.', fontSize, mono) * 3
	budget := maxPx - ellipsisW
	if budget <= fontSize*2 {
		return text, false
	}
	headBudget := budget * 0.53
	tailBudget := budget - headBudget

	var headW float32
	hi := 0
	for hi < len(runes) && headW+widths[hi] <= headBudget {
		headW += widths[hi]
		hi++
	}
	var tailW float32
	ti := len(runes)
	for ti > hi && tailW+widths[ti-1] <= tailBudget {
		tailW += widths[ti-1]
		ti--
	}
	// Distribute any leftover budget cleanly to head/tail without overlap.
	rem := budget - headW - tailW
	for hi < ti && widths[hi] <= rem {
		headW += widths[hi]
		rem -= widths[hi]
		hi++
	}
	for ti > hi && widths[ti-1] <= rem {
		tailW += widths[ti-1]
		rem -= widths[ti-1]
		ti--
	}
	if hi >= ti {
		return text, false
	}
	if hi < 2 {
		hi = min(2, len(runes)-2)
	}
	if ti > len(runes)-2 {
		ti = max(hi+1, len(runes)-2)
	}
	head := strings.TrimRight(string(runes[:hi]), " ")
	tail := strings.TrimLeft(string(runes[ti:]), " ")
	if head == "" || tail == "" {
		return text, false
	}
	return head + "..." + tail, true
}

func percentileF(vals []float32, p float32, fallback float32) float32 {
	if len(vals) == 0 {
		return fallback
	}
	return vals[int(float32(len(vals)-1)*p)]
}

func computeColumnWidths(availW float32, parts []*Part) [7]float32 {
	const (
		padH    float32 = 24 // 12px left + 12px right
		gaps    float32 = 48 // 6 gaps * 8px
		pdfW    float32 = 36
		statusW float32 = 52
	)
	minW := [5]float32{76, 136, 108, 64, 68}
	maxIdeal := [5]float32{112, 340, 250, 128, 136}
	maxCap := [5]float32{120, 560, 420, 172, 180}
	fallbacks := [5]float32{88, 220, 172, 92, 98}

	n := min(len(parts), 300)
	var ideal, p98 [5]float32
	if n > 0 {
		var cols [5][]float32
		for c := range cols {
			cols[c] = make([]float32, 0, n)
		}
		step := max(len(parts)/n, 1)
		for i := 0; i < len(parts) && len(cols[0]) < n; i += step {
			p := parts[i]
			cols[0] = append(cols[0], visualTextPx(valueOr(p.BHSNo, "未编号"), 11.5)+10)
			cols[1] = append(cols[1], visualTextPx(p.Name(), 12)+12)
			cols[2] = append(cols[2], visualTextPx(valueOr(p.Spec, "—"), 11.5)+10)
			cols[3] = append(cols[3], visualTextPx(valueOr(p.Manufacturer, "—"), 11.5)+10)
			cols[4] = append(cols[4], visualTextPx(p.SourceLabel(), 10.5)+10)
		}
		for c := range cols {
			slices.Sort(cols[c])
			p90 := percentileF(cols[c], 0.90, fallbacks[c])
			ideal[c] = min(max(p90, minW[c]), maxIdeal[c])
			p98[c] = min(max(percentileF(cols[c], 0.98, ideal[c]), ideal[c]), maxCap[c])
		}
	} else {
		ideal = fallbacks
		p98 = fallbacks
	}

	budget := availW - (padH + gaps + pdfW + statusW)
	var sumMin, sumIdeal float32
	for c := range 5 {
		sumMin += minW[c]
		sumIdeal += ideal[c]
	}

	var w [5]float32
	switch {
	case budget <= sumMin:
		w = minW
	case budget < sumIdeal:
		// Tight viewport: fit cleanly with zero horizontal waste, prioritizing Name & Spec.
		extra := budget - sumMin
		priority := [5]float32{0.9, 1.4, 1.25, 0.85, 0.8}
		var totalDemand float32
		var demand [5]float32
		for c := range 5 {
			demand[c] = max(ideal[c]-minW[c], 0) * priority[c]
			totalDemand += demand[c]
		}
		for c := range 5 {
			w[c] = minW[c]
			if totalDemand > 0 {
				w[c] += extra * (demand[c] / totalDemand)
			}
		}
	default:
		// Surplus viewport: first uncover real truncated content (p98 > ideal), then share by content weight.
		w = ideal
		rem := budget - sumIdeal
		var needSum float32
		var need [5]float32
		for c := range 5 {
			need[c] = max(p98[c]-w[c], 0)
			needSum += need[c]
		}
		if needSum > 0 && rem > 0 {
			give := min(rem, needSum)
			for c := range 5 {
				w[c] += give * (need[c] / needSum)
			}
			rem -= give
		}
		if rem > 0 {
			// Share remaining space proportionally to actual content length of Name & Spec (and a touch of Mfr/Sheet).
			weights := [5]float32{0, max(ideal[1], 100) * 1.15, max(ideal[2], 80) * 0.95, max(ideal[3], 40) * 0.25, max(ideal[4], 40) * 0.25}
			var wSum float32
			for c := range 5 {
				wSum += weights[c]
			}
			for c := range 5 {
				if wSum > 0 && weights[c] > 0 {
					w[c] += rem * (weights[c] / wSum)
				}
			}
		}
	}
	return [7]float32{w[0], w[1], w[2], w[3], w[4], pdfW, statusW}
}

// computeCompactWidths calculates aligned single-row column widths so the center dot
// between Spec (right-aligned) and Manufacturer (left-aligned) sits on a fixed vertical spine.
// Returned slots: [0]=BHS, [1]=Name, [2]=Spec, [3]=Manufacturer, [4]=Actions (copy + PDF).
func computeCompactWidths(availW float32, parts []*Part) [5]float32 {
	const (
		padH float32 = 36 // 18px left + 18px right (Margin 8 + Padding 10)
		dotW float32 = 12 // center dot spine
		actW float32 = 86 // copy icon + PDF pill
		gaps float32 = 34 // 10 + 10 + 2 + 2 + 10
	)
	minW := [4]float32{88, 160, 108, 68}
	maxIdeal := [4]float32{106, 420, 210, 124}
	fallbacks := [4]float32{92, 280, 154, 92}

	n := min(len(parts), 300)
	var ideal [4]float32
	if n > 0 {
		var cols [4][]float32
		for c := range cols {
			cols[c] = make([]float32, 0, n)
		}
		step := max(len(parts)/n, 1)
		for i := 0; i < len(parts) && len(cols[0]) < n; i += step {
			p := parts[i]
			cols[0] = append(cols[0], visualTextPx(valueOr(p.BHSNo, "未编号"), 12)+10)
			cols[1] = append(cols[1], visualTextPx(p.Name(), 12.5)+18)
			cols[2] = append(cols[2], visualTextPx(p.Spec, 11.5)+10)
			cols[3] = append(cols[3], visualTextPx(p.Manufacturer, 11.5)+8)
		}
		for c := range cols {
			slices.Sort(cols[c])
			p90 := percentileF(cols[c], 0.90, fallbacks[c])
			ideal[c] = min(max(p90, minW[c]), maxIdeal[c])
		}
	} else {
		ideal = fallbacks
	}

	budget := availW - (padH + dotW + actW + gaps)
	var sumMin, sumIdeal float32
	for c := range 4 {
		sumMin += minW[c]
		sumIdeal += ideal[c]
	}

	var w [4]float32
	switch {
	case budget <= sumMin:
		w = minW
	case budget < sumIdeal:
		extra := budget - sumMin
		prio := [4]float32{0.8, 1.5, 1.15, 0.85}
		var total float32
		var dem [4]float32
		for c := range 4 {
			dem[c] = max(ideal[c]-minW[c], 0) * prio[c]
			total += dem[c]
		}
		for c := range 4 {
			w[c] = minW[c]
			if total > 0 {
				w[c] += extra * (dem[c] / total)
			}
		}
	default:
		w = ideal
		rem := budget - sumIdeal
		// Give 62% of surplus to Name, 28% to Spec (expanding leftward from dot), 10% to Brand (rightward from dot).
		w[1] += rem * 0.62
		w[2] += min(rem*0.28, 90)
		w[3] += min(rem*0.10, 48)
		used := rem*0.62 + min(rem*0.28, 90) + min(rem*0.10, 48)
		if left := rem - used; left > 0 {
			w[1] += left
		}
	}
	return [5]float32{w[0], w[1], w[2], w[3], actW}
}

func (a *app) setSurfaceStyle(style string) {
	if style != "clean" {
		style = "frost"
	}
	a.cfg.SurfaceStyle = style
	frost := style == "frost"
	a.surfaceFrostSig.Set(frost)
	if frost {
		a.surfaceModeSig.Set(0)
	} else {
		a.surfaceModeSig.Set(1)
	}
	a.applyWindowVibrancy()
	_ = saveConfig(a.exeDir, a.cfg)
}

func (a *app) setListDensity(density string) {
	if density != "comfort" {
		density = "compact"
	}
	a.cfg.ListDensity = density
	compact := density == "compact"
	a.compactModeSig.Set(compact)
	if compact {
		a.densityModeSig.Set(0)
	} else {
		a.densityModeSig.Set(1)
	}
	_ = saveConfig(a.exeDir, a.cfg)
}

func (a *app) applyWindowVibrancy() {
	if a.win == nil {
		return
	}
	tk := a.tokensSig.Peek()
	if a.cfg.SurfaceStyle != "clean" {
		v := tk.Vibrancy
		if v == mygo.VibrancyNone {
			v = mygo.VibrancyMica
		}
		a.win.SetVibrancy(v)
	} else {
		a.win.SetVibrancy(mygo.VibrancyNone)
	}
}

func (a *app) tk() ThemeTokens { return a.tokensSig.Get() }

func (a *app) setColorTheme(id string) {
	prov := GetTheme(id)
	a.cfg.ColorTheme = prov.ID()
	a.colorThemeSig.Set(prov.ID())
	a.applyTheme()
	_ = saveConfig(a.exeDir, a.cfg)
}

func (a *app) reloadExternalThemes() {
	n := LoadExternalThemes(a.exeDir)
	a.themesVerSig.Set(a.themesVerSig.Peek() + 1)
	a.applyTheme()
	a.toast(fmt.Sprintf("已重新加载主题（外部 %d 套）", n))
}

func (a *app) setSort(label string) {
	a.sortLabel, a.cfg.SortMode, a.cfg.SortDesc = label, sortModeFromLabel(label), a.sortDesc
	a.sortLabelSig.Set(label)
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
	if a.resultListEl != nil && len(a.results) > 0 {
		a.resultListEl.ScrollTo(0, s.Start)
	}
}

func (a *app) setSortDesc(desc bool) {
	a.sortDesc, a.cfg.SortDesc = desc, desc
	a.sortDescSig.Set(desc)
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
	if a.resultListEl != nil && len(a.results) > 0 {
		a.resultListEl.ScrollTo(0, s.Start)
	}
}

func (a *app) toggleSortByMode(mode SortMode) {
	lbl := sortModeLabel(mode)
	if lbl == "" {
		return
	}
	if sortModeFromLabel(a.sortLabel) == mode {
		a.setSortDesc(!a.sortDesc)
		return
	}
	a.sortDesc = mode == SortBHS || mode == SortUpdated
	a.sortDescSig.Set(a.sortDesc)
	a.setSort(lbl)
}

func (a *app) clearFilters() {
	a.filterStatus, a.filterCategory, a.filterMfr, a.filterTypes, a.filterEnrich = 0, "", "", 0, 0
	a.cfg.CategoryFilter, a.cfg.ManufacturerFilter, a.cfg.DatasheetOnly = "", "", false
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
}

func (a *app) selectWorkbook(idx int) {
	a.workbookSel, a.sheetSel = idx, -1
	if idx != extWorkbookSel {
		a.releaseExtParts()
	}
	a.workbookSelSig.Set(idx)
	a.sheetSelSig.Set(-1)
	a.syncSheetChoices()
	a.refreshResults(0)
	if a.resultListEl != nil && len(a.results) > 0 {
		a.resultListEl.ScrollTo(0, s.Start)
	}
	a.detailScroll.ScrollTo(0, 0)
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
			a.syncSheetChoices()
			a.refreshResults(p.ID)
			a.inspectorSig.Set(true)
			a.detailScroll.ScrollTo(0, 0)
			return true
		}
	}
	for _, p := range a.ensureExtParts() {
		if strings.EqualFold(p.BHSNo, number) {
			a.query, a.workbookSel, a.sheetSel, a.inspectorOpen = number, extWorkbookSel, -1, true
			a.querySig.Set(number)
			a.workbookSelSig.Set(extWorkbookSel)
			a.sheetSelSig.Set(-1)
			a.syncSheetChoices()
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
	var p *Part
	if a.bom != nil && a.bom.activeSig.Peek() {
		p = a.bomSelectedPart()
	} else {
		p = a.selectedPart()
	}
	if p != nil {
		if p.Origin == "eplan_sap" || p.Origin == "bom_transient" || p.ID <= 0 {
			draft := *p
			draft.ID, draft.Origin, draft.SourceFile, draft.SourceSheet = 0, "manual", "", ""
			if draft.Category == "" || draft.Category == "EPLAN / SAP 扩展库" {
				draft.Category = "Electronic"
			}
			a.editing, a.draft, a.formOpen = false, draft, true
			a.formOpenSig.Set(true)
			return
		}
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
			a.lightTheme = true
		}
	}
	prov := GetTheme(a.cfg.ColorTheme)
	tok := prov.Resolve(!a.lightTheme)
	a.lightThemeSig.Set(a.lightTheme)
	a.themeModeSig.Set(themeModeIndex(a.cfg.Theme))
	a.colorThemeSig.Set(prov.ID())
	a.tokensSig.Set(tok)
	a.applyWindowVibrancy()
	if a.uiCtx != nil {
		a.uiCtx.SetTheme(tok.BuildUITheme())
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

func (a *app) savePathsSettings(dsText, newPartsText, mlText, exclText, readerText string) string {
	dsPaths := cleanPathList(strings.Split(dsText, "\n"))
	if len(dsPaths) == 0 {
		dsPaths = []string{`..\PartPDF_merged`, `PartPDF_merged`}
	}
	pathsChanged := !slices.EqualFunc(a.cfg.DatasheetPaths, dsPaths, strings.EqualFold)
	a.cfg.DatasheetPaths = dsPaths
	a.cfg.PDFNewPartsPath = cleanPathEntry(newPartsText)
	if a.cfg.PDFNewPartsPath == "" {
		a.cfg.PDFNewPartsPath = defaultPDFNewPartsPath
	}
	mlPaths := cleanPathList(strings.Split(mlText, "\n"))
	if len(mlPaths) == 0 {
		mlPaths = []string{`..\Masterlist`, `Masterlist`}
	}
	exclPaths := cleanPathList(strings.Split(exclText, "\n"))
	exclChanged := !slices.EqualFunc(a.cfg.ExcludedWorkbooks, exclPaths, strings.EqualFold) || !slices.EqualFunc(a.cfg.MasterlistPaths, mlPaths, strings.EqualFold)
	a.cfg.MasterlistPaths, a.cfg.ExcludedWorkbooks = mlPaths, exclPaths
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
	if exclChanged && (len(a.allParts) > 0 || len(a.allBooks) > 0) {
		a.applyExcludedFilter(0, "", "")
	}
	a.applyTraySetting()
	if pathsChanged {
		a.pdfScanner.SetPaths(dsPaths)
		a.scanDatasheetsAsync(true)
	} else {
		a.toast("路径配置已更新并保存")
	}
	a.restartAutoSync()
	a.restartPDFAutoSync()
	a.datasheetModalOpen = false
	a.settingsOpenSig.Set(false)
	return ""
}

func (a *app) resolveWorkbookForOpen(filename string) (path string, isSource bool, err error) {
	if src := resolveSourceExcelPath(a.exeDir, filename, a.cfg.MasterlistPaths); src != "" {
		return src, true, nil
	}
	if local := localWorkbookFor(a.exeDir, filename); local != "" {
		return local, false, nil
	}
	return "", false, fmt.Errorf("未在原表目录中找到源文件：%s，请检查原表路径配置", filename)
}

func (a *app) openExcelFile(filename string) {
	target, isSource, err := a.resolveWorkbookForOpen(filename)
	if err != nil {
		a.toast(err.Error())
		return
	}
	if err := openPathInExcel(target, a.cfg.ExcelPassword, a.cfg.OpenExcelPassword); err != nil {
		a.toast("打开 Excel 失败: " + err.Error())
		return
	}
	if isSource {
		a.toast("已打开原表源文件: " + filename)
	} else {
		a.toast("源文件暂不可达，已打开本地副本: " + filename)
	}
}

func (a *app) locateExcelFile(filename string) {
	resolved, _, err := a.resolveWorkbookForOpen(filename)
	if err != nil {
		a.toast(err.Error())
		return
	}
	mygo.Shell.ShowItemInFolder(resolved)
}

func (a *app) saveEnrichmentSettings(eplanText, sapText, imgDirText string) bool {
	ep, sp, im := cleanPathEntry(eplanText), cleanPathEntry(sapText), cleanPathEntry(imgDirText)
	changed := !strings.EqualFold(a.cfg.EplanExcelPath, ep) || !strings.EqualFold(a.cfg.SAPExcelPath, sp) || !strings.EqualFold(a.cfg.EplanImageDir, im)
	a.cfg.EplanExcelPath, a.cfg.SAPExcelPath, a.cfg.EplanImageDir = ep, sp, im
	return changed
}

func (a *app) triggerSync(dryRun bool) {
	a.syncModalOpen = true
	a.syncOpenSig.Set(true)
	a.syncRunningSig.Set(true)
	a.syncDryRunSig.Set(dryRun)
	a.syncResultSig.Set(nil)
	a.syncErrSig.Set("")
	go func() {
		res, err := syncAllSources(context.Background(), a.store, a.exeDir, a.cfg.MasterlistPaths, a.cfg.ExcludedWorkbooks, a.cfg.EplanExcelPath, a.cfg.SAPExcelPath, dryRun)
		var pdfRep *PDFSyncReport
		if err == nil && !dryRun && len(res.NewBHSNumbers) > 0 && a.pdfScanner != nil && strings.TrimSpace(a.cfg.PDFNewPartsPath) != "" {
			if r, pErr := a.pdfScanner.SyncNewPartsDir(a.cfg.PDFNewPartsPath, res.NewBHSNumbers); r != nil {
				pdfRep = r
				res.NewPartsPDFAdded = r.Added
				res.NewPartsPDFUpdated = r.Updated
				res.NewPartsPDFMatches = r.MatchedNewBHS
				res.NewPartsPDFNote = r.SummaryMessage
			} else if pErr != nil {
				res.NewPartsPDFNote = pErr.Error()
			}
		}
		a.publish(func() {
			a.syncRunningSig.Set(false)
			if err != nil {
				a.syncErrSig.Set(err.Error())
				return
			}
			if pdfRep != nil {
				a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
				if len(pdfRep.Added) > 0 || len(pdfRep.Updated) > 0 {
					a.pdfSyncReportSig.Set(pdfRep)
				}
				if a.fileListOpenSig.Peek() {
					a.refreshFileListDisplay()
				}
			}
			a.syncResultSig.Set(res)
			if !dryRun && (res.NewPartsAdded > 0 || res.UpdatedParts > 0 || res.ExcludedPruned > 0 || res.EnrichEplanRows > 0 || res.EnrichSAPRows > 0) {
				_ = a.reload(0)
			}
			go trimProcessMemory()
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
		dirFiles := grouped[dir]
		sortPDFFilesByTimeDesc(dirFiles)
		rows = append(rows, fileRow{dir: dir, header: true, count: len(dirFiles)})
		for _, f := range dirFiles {
			rows = append(rows, fileRow{dir: dir, file: f})
		}
	}
	a.fileListRowsSig.Set(rows)
	a.fileListCountSig.Set(len(files))
	a.fileListDirCntSig.Set(len(dirs))
}

func (a *app) scanDatasheetsAsync(manual bool) {
	if a.pdfScanner.Scanning() {
		if manual {
			a.toast("正在扫描数据手册，请稍候")
		}
		return
	}
	if manual {
		a.triggerPDFSync(true)
		return
	}
	a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
	go func() {
		rep, _ := a.pdfScanner.SyncWithReport(false)
		a.publish(func() {
			a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
			if rep != nil {
				a.pdfSyncReportSig.Set(rep)
			}
			if a.fileListOpenSig.Peek() {
				a.refreshFileListDisplay()
			}
			a.refreshTray()
		})
	}()
}

// triggerPDFSync opens the intuitive PDF Sync modal (mirroring Excel's syncDialog)
// and executes either a full datasheet scan or a fast NEW PARTS incremental sync.
func (a *app) triggerPDFSync(full bool) {
	a.pdfSyncOpenSig.Set(true)
	if a.pdfSyncRunningSig.Peek() || a.pdfScanner.Scanning() {
		return
	}
	a.pdfSyncRunningSig.Set(true)
	a.pdfSyncErrSig.Set("")
	a.fileListSyncingSig.Set(true)
	if full {
		a.fileListStatusSig.Set("正在全量同步数据手册…")
	} else {
		a.fileListStatusSig.Set("正在增量扫描 NEW PARTS 手册…")
	}
	newPartsDir := a.cfg.PDFNewPartsPath
	go func() {
		var (
			rep *PDFSyncReport
			err error
		)
		if full {
			rep, err = a.pdfScanner.SyncWithReport(true)
		} else {
			rep, err = a.pdfScanner.SyncNewPartsDir(newPartsDir, nil)
		}
		a.publish(func() {
			a.pdfSyncRunningSig.Set(false)
			a.fileListSyncingSig.Set(false)
			a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
			if a.fileListOpenSig.Peek() {
				a.refreshFileListDisplay()
			}
			a.refreshTray()
			if rep != nil {
				a.pdfSyncReportSig.Set(rep)
			}
			if err != nil {
				a.pdfSyncErrSig.Set(err.Error())
				a.fileListStatusSig.Set("同步失败：" + err.Error())
				return
			}
			if rep != nil {
				a.fileListStatusSig.Set(rep.SummaryMessage)
			}
			go trimProcessMemory()
		})
	}()
}

func (a *app) syncFileListAsync() {
	a.triggerPDFSync(true)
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
	if !a.cfg.TrayEnabled || len(ic) == 0 || (!a.appReady && !mygo.App.IsReady()) {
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
	// Refresh dynamic menu items just before the OS opens the tray menu; do NOT call
	// PopUpMenu() here because Windows already opens the attached Menu on right-click.
	tray.OnMenuWillOpen(func() { tray.SetMenu(a.buildTrayMenu()) })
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
		{ID: "scan", Label: "同步数据手册...", Click: func(*mygo.MenuItem, *mygo.Window) { a.showFromTray(); a.publish(func() { a.triggerPDFSync(true) }) }},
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
			if a.quitting {
				return
			}
			a.quitting = true
			a.stopAutoSync()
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
		go trimProcessMemory()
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
	return isValidMaterialNo(token)
}
