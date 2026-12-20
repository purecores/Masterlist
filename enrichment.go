package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/xuri/excelize/v2"
)

const (
	virtualEplanSAPFile = "__eplan_sap__"
	extSheetCommon      = "常用件 (Common)"
	extSheetUncommon    = "非常用件 (Uncommon)"
)

// PartEnrichment holds supplementary EPLAN part library & SAP Plant 6100 data
// joined 1:1 with Masterlist parts via BHSNo.
type PartEnrichment struct {
	BHSNo string

	// EPLAN part library fields
	EplanGroup   string
	EplanProduct string
	EplanMfr     string
	EplanType    string
	EplanOrder   string
	EplanDesc1   string
	EplanDesc2   string
	EplanDesc3   string
	EplanTech    string
	EplanImage   string
	EplanSMacro  string
	EplanGMacro  string
	EplanWidth   float64
	EplanHeight  float64
	EplanDepth   float64

	// SAP Plant 6100 material master fields
	SAPPlant    string
	SAPDesc     string
	SAPSpare    string
	SAPPrice    float64
	SAPOldNo    string
	SAPFollowUp string
	SAPStatus   string
	SAPProcType string
	SAPMfr      string
	SAPDims     string
}

func (e *PartEnrichment) HasEplan() bool {
	if e == nil {
		return false
	}
	return e.EplanGroup != "" || e.EplanDesc1 != "" || e.EplanType != "" || e.EplanOrder != "" ||
		e.EplanTech != "" || e.EplanSMacro != "" || e.EplanGMacro != "" || e.EplanImage != "" || e.HasDims()
}

func (e *PartEnrichment) HasSAP() bool {
	if e == nil {
		return false
	}
	return e.SAPStatus != "" || e.SAPDesc != "" || e.SAPPrice > 0 || e.SAPSpare != "" ||
		e.SAPOldNo != "" || e.SAPFollowUp != "" || e.SAPProcType != "" || e.SAPDims != ""
}

func (e *PartEnrichment) HasDims() bool {
	return e != nil && (e.EplanWidth > 0 || e.EplanHeight > 0 || e.EplanDepth > 0)
}

func (e *PartEnrichment) HasMacro() bool {
	return e != nil && (e.EplanSMacro != "" || e.EplanGMacro != "")
}

func (e *PartEnrichment) DimsText() string {
	if !e.HasDims() {
		return ""
	}
	fmtNum := func(v float64) string {
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprintf("%s × %s × %s mm (宽×高×深)", fmtNum(e.EplanWidth), fmtNum(e.EplanHeight), fmtNum(e.EplanDepth))
}

func (e *PartEnrichment) FullEplanDesc() string {
	if e == nil {
		return ""
	}
	var parts []string
	for _, s := range []string{e.EplanDesc1, e.EplanDesc2, e.EplanDesc3} {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(parts, s) {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

func (e *PartEnrichment) SAPPriceText() string {
	if e == nil || e.SAPPrice <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f", e.SAPPrice)
}

func (e *PartEnrichment) IsSAPBlocked() bool {
	return e != nil && isSAPBlockedStatus(e.SAPStatus)
}

func isSAPBlockedStatus(code string) bool {
	switch strings.TrimSpace(code) {
	case "95", "97", "98", "99":
		return true
	}
	return false
}

func sapStatusLabel(code string) string {
	switch strings.TrimSpace(code) {
	case "50":
		return "50 · 正常在用"
	case "01":
		return "01 · 新建/待批"
	case "95":
		return "95 · 停用限制"
	case "97":
		return "97 · 冻结/停用"
	case "98":
		return "98 · 停产/仅备件"
	case "99":
		return "99 · 淘汰/废止"
	case "":
		return ""
	default:
		return code
	}
}

func sapSpareLabel(flag string) string {
	switch strings.ToUpper(strings.TrimSpace(flag)) {
	case "A":
		return "A（关键备件）"
	case "B":
		return "B（常用备件）"
	case "C":
		return "C（一般备件）"
	case "V":
		return "V（易损件）"
	case "X":
		return "X（备件）"
	case "0":
		return "0（非备件）"
	case "":
		return ""
	default:
		return flag
	}
}

func sapProcLabel(proc string) string {
	switch strings.ToUpper(strings.TrimSpace(proc)) {
	case "F":
		return "F（外购）"
	case "E":
		return "E（自制）"
	case "":
		return ""
	default:
		return proc
	}
}

func eplanGroupLabel(grp string) string {
	switch strings.ToLower(strings.TrimSpace(grp)) {
	case "common":
		return "Common（常用件）"
	case "uncommon":
		return "Uncommon（非常用件）"
	default:
		return grp
	}
}

func sapRiskWarning(p *Part) string {
	if p == nil || p.Enrich == nil || !p.Enrich.IsSAPBlocked() {
		return ""
	}
	if p.Status == "active" {
		return "SAP " + p.Enrich.SAPStatus
	}
	return ""
}

func (e *PartEnrichment) ResolveImagePath(imgRoot string) string {
	if e == nil || e.EplanImage == "" || strings.TrimSpace(imgRoot) == "" {
		return ""
	}
	rel := strings.TrimSpace(e.EplanImage)
	for _, prefix := range []string{`$(MD_IMG)\`, `$(MD_IMG)/`, `$(md_img)\`, `$(md_img)/`} {
		if strings.HasPrefix(rel, prefix) {
			rel = rel[len(prefix):]
			break
		}
	}
	rel = filepath.FromSlash(strings.ReplaceAll(rel, `\`, `/`))
	if filepath.IsAbs(rel) && fileExists(rel) {
		return rel
	}
	full := filepath.Join(imgRoot, rel)
	if fileExists(full) {
		return full
	}
	return ""
}

func ensureEnrichmentTable(ctx context.Context, db *sqlite.DB) error {
	_, err := db.Execute(ctx, `CREATE TABLE IF NOT EXISTS enrichment (
		bhs_no TEXT PRIMARY KEY,
		eplan_group TEXT NOT NULL DEFAULT '',
		eplan_product TEXT NOT NULL DEFAULT '',
		eplan_mfr TEXT NOT NULL DEFAULT '',
		eplan_type TEXT NOT NULL DEFAULT '',
		eplan_order TEXT NOT NULL DEFAULT '',
		eplan_desc1 TEXT NOT NULL DEFAULT '',
		eplan_desc2 TEXT NOT NULL DEFAULT '',
		eplan_desc3 TEXT NOT NULL DEFAULT '',
		eplan_tech TEXT NOT NULL DEFAULT '',
		eplan_image TEXT NOT NULL DEFAULT '',
		eplan_smacro TEXT NOT NULL DEFAULT '',
		eplan_gmacro TEXT NOT NULL DEFAULT '',
		eplan_width REAL NOT NULL DEFAULT 0,
		eplan_height REAL NOT NULL DEFAULT 0,
		eplan_depth REAL NOT NULL DEFAULT 0,
		sap_plant TEXT NOT NULL DEFAULT '',
		sap_desc TEXT NOT NULL DEFAULT '',
		sap_spare TEXT NOT NULL DEFAULT '',
		sap_price REAL NOT NULL DEFAULT 0,
		sap_old_no TEXT NOT NULL DEFAULT '',
		sap_followup TEXT NOT NULL DEFAULT '',
		sap_status TEXT NOT NULL DEFAULT '',
		sap_proc_type TEXT NOT NULL DEFAULT '',
		sap_mfr TEXT NOT NULL DEFAULT '',
		sap_dims TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`)
	return err
}

func asFloat(v []any, i int) float64 {
	if i >= len(v) || v[i] == nil {
		return 0
	}
	switch x := v[i].(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	}
	return 0
}

func (s *Store) LoadEnrichments(ctx context.Context) (map[string]*PartEnrichment, error) {
	rows, err := s.db.Query(ctx, `SELECT bhs_no,eplan_group,eplan_product,eplan_mfr,eplan_type,eplan_order,eplan_desc1,eplan_desc2,eplan_desc3,eplan_tech,eplan_image,eplan_smacro,eplan_gmacro,eplan_width,eplan_height,eplan_depth,sap_plant,sap_desc,sap_spare,sap_price,sap_old_no,sap_followup,sap_status,sap_proc_type,sap_mfr,sap_dims FROM enrichment`)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*PartEnrichment, len(rows.Values))
	for _, v := range rows.Values {
		bhs := asStr(v, 0)
		if bhs == "" {
			continue
		}
		out[bhs] = &PartEnrichment{
			BHSNo: bhs, EplanGroup: asStr(v, 1), EplanProduct: asStr(v, 2), EplanMfr: asStr(v, 3),
			EplanType: asStr(v, 4), EplanOrder: asStr(v, 5), EplanDesc1: asStr(v, 6), EplanDesc2: asStr(v, 7),
			EplanDesc3: asStr(v, 8), EplanTech: asStr(v, 9), EplanImage: asStr(v, 10), EplanSMacro: asStr(v, 11),
			EplanGMacro: asStr(v, 12), EplanWidth: asFloat(v, 13), EplanHeight: asFloat(v, 14), EplanDepth: asFloat(v, 15),
			SAPPlant: asStr(v, 16), SAPDesc: asStr(v, 17), SAPSpare: asStr(v, 18), SAPPrice: asFloat(v, 19),
			SAPOldNo: asStr(v, 20), SAPFollowUp: asStr(v, 21), SAPStatus: asStr(v, 22), SAPProcType: asStr(v, 23),
			SAPMfr: asStr(v, 24), SAPDims: asStr(v, 25),
		}
	}
	return out, nil
}

// applyEnrichment attaches EPLAN/SAP data to a Masterlist Part and fills only
// blank fields non-destructively so manual & Excel Masterlist edits stay intact.
func applyEnrichment(p *Part, e *PartEnrichment) {
	if p == nil || e == nil {
		return
	}
	p.Enrich = e
	if strings.TrimSpace(p.Price) == "" && e.SAPPrice > 0 {
		p.Price = e.SAPPriceText()
	}
	if strings.TrimSpace(p.SpareLevel) == "" && e.SAPSpare != "" && e.SAPSpare != "0" {
		p.SpareLevel = e.SAPSpare
	}
	if strings.TrimSpace(p.OrderNo) == "" && e.EplanOrder != "" {
		p.OrderNo = e.EplanOrder
	}
	if strings.TrimSpace(p.Manufacturer) == "" {
		p.Manufacturer = valueOr(e.EplanMfr, e.SAPMfr)
	}
	if strings.TrimSpace(p.Spec) == "" {
		p.Spec = valueOr(e.EplanType, valueOr(e.EplanTech, e.SAPDims))
	}
	if strings.TrimSpace(p.DescriptionEN) == "" {
		p.DescriptionEN = valueOr(e.FullEplanDesc(), e.SAPDesc)
	}
	if strings.TrimSpace(p.AlternateNo) == "" && e.SAPOldNo != "" {
		p.AlternateNo = e.SAPOldNo
	}
	p.prepared = false
	p.prepare()
}

// buildExtendedParts builds virtual read-only Part records for EPLAN/SAP
// materials that are not yet present in the Masterlist workbooks.
func buildExtendedParts(masterParts []*Part, enrichments map[string]*PartEnrichment) ([]*Part, WorkbookInfo) {
	if len(enrichments) == 0 {
		return nil, WorkbookInfo{}
	}
	existing := make(map[string]struct{}, len(masterParts))
	for _, p := range masterParts {
		if p.BHSNo != "" {
			existing[strings.ToLower(p.BHSNo)] = struct{}{}
		}
	}
	keys := make([]string, 0, len(enrichments))
	for bhs := range enrichments {
		if _, ok := existing[strings.ToLower(bhs)]; !ok && !isPureLetterBHS(bhs) {
			keys = append(keys, bhs)
		}
	}
	slices.Sort(keys)
	out := make([]*Part, 0, len(keys))
	commonCnt, uncommonCnt := 0, 0
	for i, bhs := range keys {
		e := enrichments[bhs]
		sheet := extSheetUncommon
		if strings.EqualFold(e.EplanGroup, "common") {
			sheet = extSheetCommon
			commonCnt++
		} else {
			uncommonCnt++
		}
		status := "active"
		switch e.SAPStatus {
		case "99":
			status = "obsolete"
		case "95", "97", "98":
			status = "inactive"
		}
		p := &Part{
			ID:            -int64(i + 1),
			BHSNo:         e.BHSNo,
			DescriptionEN: valueOr(e.FullEplanDesc(), e.SAPDesc),
			Spec:          valueOr(e.EplanType, valueOr(e.EplanTech, e.SAPDims)),
			Manufacturer:  valueOr(e.EplanMfr, e.SAPMfr),
			OrderNo:       e.EplanOrder,
			Category:      "EPLAN / SAP 扩展库",
			Subcategory:   sheet,
			Price:         e.SAPPriceText(),
			SpareLevel:    e.SAPSpare,
			AlternateNo:   e.SAPOldNo,
			RelatedPart:   e.SAPFollowUp,
			Status:        status,
			Origin:        "eplan_sap",
			SourceFile:    virtualEplanSAPFile,
			SourceSheet:   sheet,
			Discontinued:  e.IsSAPBlocked(),
			Enrich:        e,
		}
		p.prepare()
		out = append(out, p)
	}
	wb := WorkbookInfo{
		Category:   "EPLAN / SAP 扩展库",
		SourceFile: virtualEplanSAPFile,
		Count:      len(out),
	}
	if commonCnt > 0 {
		wb.Sheets = append(wb.Sheets, SheetInfo{Name: extSheetCommon, Count: commonCnt})
	}
	if uncommonCnt > 0 {
		wb.Sheets = append(wb.Sheets, SheetInfo{Name: extSheetUncommon, Count: uncommonCnt})
	}
	return out, wb
}

func resolveConfiguredFile(exeDir, configured string) string {
	p := cleanPathEntry(os.ExpandEnv(expandWindowsEnv(configured)))
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) && !strings.HasPrefix(p, `\\`) {
		p = filepath.Join(exeDir, p)
	}
	return filepath.Clean(p)
}

func parseFloatCell(s string) float64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseEplanWorkbook(path string) (map[string]*PartEnrichment, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("工作簿没有工作表")
	}
	rows, err := f.Rows(sheets[0])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}
	hdr, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	colIdx := map[string]int{}
	for i, h := range hdr {
		n := normalizeHeaderName(h)
		switch n {
		case "partnumber":
			colIdx["bhs"] = i
		case "groupnumber":
			colIdx["grp"] = i
		case "productgrouping":
			colIdx["prod"] = i
		case "manufacturer":
			colIdx["mfr"] = i
		case "typenumber":
			colIdx["type"] = i
		case "ordernumber":
			colIdx["order"] = i
		case "part:designation1enus":
			colIdx["d1"] = i
		case "part:designation2enus":
			colIdx["d2"] = i
		case "part:designation3enus":
			colIdx["d3"] = i
		case "technicalcharacteristics":
			colIdx["tech"] = i
		case "imagefile":
			colIdx["img"] = i
		case "schematicmacro":
			colIdx["smac"] = i
		case "graphicalmacro":
			colIdx["gmac"] = i
		case "width":
			colIdx["w"] = i
		case "height":
			colIdx["h"] = i
		case "depth":
			colIdx["d"] = i
		}
	}
	bhsCol, ok := colIdx["bhs"]
	if !ok {
		return nil, fmt.Errorf("未找到 EPLAN 'Part number' 列")
	}
	cell := func(row []string, key string) string {
		idx, exists := colIdx[key]
		if !exists || idx < 0 || idx >= len(row) {
			return ""
		}
		return cleanCellText(row[idx])
	}
	out := make(map[string]*PartEnrichment, 4096)
	for rows.Next() {
		row, err := rows.Columns()
		if err != nil || bhsCol >= len(row) {
			continue
		}
		bhs := cleanBHS(row[bhsCol])
		if bhs == "" {
			continue
		}
		out[bhs] = &PartEnrichment{
			BHSNo:        bhs,
			EplanGroup:   cell(row, "grp"),
			EplanProduct: cell(row, "prod"),
			EplanMfr:     cell(row, "mfr"),
			EplanType:    cell(row, "type"),
			EplanOrder:   cell(row, "order"),
			EplanDesc1:   cell(row, "d1"),
			EplanDesc2:   cell(row, "d2"),
			EplanDesc3:   cell(row, "d3"),
			EplanTech:    cell(row, "tech"),
			EplanImage:   cell(row, "img"),
			EplanSMacro:  cell(row, "smac"),
			EplanGMacro:  cell(row, "gmac"),
			EplanWidth:   parseFloatCell(cell(row, "w")),
			EplanHeight:  parseFloatCell(cell(row, "h")),
			EplanDepth:   parseFloatCell(cell(row, "d")),
		}
	}
	return out, nil
}

func parseSAPWorkbook(path string) (map[string]*PartEnrichment, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("工作簿没有工作表")
	}
	rows, err := f.Rows(sheets[0])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}
	hdr, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	colIdx := map[string]int{}
	for i, h := range hdr {
		n := normalizeHeaderName(h)
		switch {
		case n == "material":
			colIdx["bhs"] = i
		case n == "plnt" || n == "plant":
			colIdx["plnt"] = i
		case n == "materialdescription":
			colIdx["desc"] = i
		case strings.HasPrefix(n, "sparepartflag"):
			colIdx["spare"] = i
		case n == "netprice":
			colIdx["price"] = i
		case strings.HasPrefix(n, "oldmaterialno"):
			colIdx["old"] = i
		case n == "followupmaterial":
			colIdx["follow"] = i
		case n == "plantspecificmaterialstatus":
			colIdx["status"] = i
		case n == "proctype":
			colIdx["proc"] = i
		case n == "manufacturername":
			colIdx["mfr"] = i
		case strings.HasPrefix(n, "size/dimensions") || n == "sizedimensions":
			colIdx["dims"] = i
		}
	}
	bhsCol, ok := colIdx["bhs"]
	if !ok {
		return nil, fmt.Errorf("未找到 SAP 'Material' 列")
	}
	cell := func(row []string, key string) string {
		idx, exists := colIdx[key]
		if !exists || idx < 0 || idx >= len(row) {
			return ""
		}
		return cleanCellText(row[idx])
	}
	out := make(map[string]*PartEnrichment, 4096)
	for rows.Next() {
		row, err := rows.Columns()
		if err != nil || bhsCol >= len(row) {
			continue
		}
		bhs := cleanBHS(row[bhsCol])
		if bhs == "" {
			continue
		}
		out[bhs] = &PartEnrichment{
			BHSNo:       bhs,
			SAPPlant:    cell(row, "plnt"),
			SAPDesc:     cell(row, "desc"),
			SAPSpare:    cell(row, "spare"),
			SAPPrice:    parseFloatCell(cell(row, "price")),
			SAPOldNo:    cell(row, "old"),
			SAPFollowUp: cell(row, "follow"),
			SAPStatus:   cell(row, "status"),
			SAPProcType: cell(row, "proc"),
			SAPMfr:      cell(row, "mfr"),
			SAPDims:     cell(row, "dims"),
		}
	}
	return out, nil
}

type EnrichmentSyncStats struct {
	EplanRows int
	SAPRows   int
	Merged    int
	Skipped   bool
	Errors    []string
}

func syncEnrichmentWorkbooks(ctx context.Context, store *Store, exeDir, eplanCfg, sapCfg string, dryRun bool) (EnrichmentSyncStats, error) {
	var stats EnrichmentSyncStats
	eplanPath := resolveConfiguredFile(exeDir, eplanCfg)
	sapPath := resolveConfiguredFile(exeDir, sapCfg)
	if eplanPath == "" && sapPath == "" {
		return stats, nil
	}

	savedFP := map[string]string{}
	if rows, err := store.db.Query(ctx, `SELECT key,value FROM meta WHERE key IN ('enrich_fp:eplan','enrich_fp:sap')`); err == nil {
		for _, v := range rows.Values {
			savedFP[asStr(v, 0)] = asStr(v, 1)
		}
	}

	var epSHA, sapSHA string
	epChanged, sapChanged := false, false
	if eplanPath != "" {
		if !fileExists(eplanPath) {
			stats.Errors = append(stats.Errors, "EPLAN 表不存在: "+eplanPath)
		} else {
			epSHA, _ = fileSHA256(eplanPath)
			epChanged = epSHA == "" || savedFP["enrich_fp:eplan"] != epSHA
		}
	}
	if sapPath != "" {
		if !fileExists(sapPath) {
			stats.Errors = append(stats.Errors, "SAP 表不存在: "+sapPath)
		} else {
			sapSHA, _ = fileSHA256(sapPath)
			sapChanged = sapSHA == "" || savedFP["enrich_fp:sap"] != sapSHA
		}
	}
	if !epChanged && !sapChanged {
		stats.Skipped = true
		return stats, nil
	}

	merged, err := store.LoadEnrichments(ctx)
	if err != nil {
		merged = map[string]*PartEnrichment{}
	}
	if epChanged {
		epMap, err := parseEplanWorkbook(eplanPath)
		if err != nil {
			stats.Errors = append(stats.Errors, "读取 EPLAN 表失败: "+err.Error())
		} else {
			stats.EplanRows = len(epMap)
			for bhs, e := range epMap {
				cur := merged[bhs]
				if cur == nil {
					merged[bhs] = e
					continue
				}
				cur.EplanGroup, cur.EplanProduct, cur.EplanMfr = e.EplanGroup, e.EplanProduct, e.EplanMfr
				cur.EplanType, cur.EplanOrder = e.EplanType, e.EplanOrder
				cur.EplanDesc1, cur.EplanDesc2, cur.EplanDesc3, cur.EplanTech = e.EplanDesc1, e.EplanDesc2, e.EplanDesc3, e.EplanTech
				cur.EplanImage, cur.EplanSMacro, cur.EplanGMacro = e.EplanImage, e.EplanSMacro, e.EplanGMacro
				cur.EplanWidth, cur.EplanHeight, cur.EplanDepth = e.EplanWidth, e.EplanHeight, e.EplanDepth
			}
		}
	}
	if sapChanged {
		sapMap, err := parseSAPWorkbook(sapPath)
		if err != nil {
			stats.Errors = append(stats.Errors, "读取 SAP 表失败: "+err.Error())
		} else {
			stats.SAPRows = len(sapMap)
			for bhs, s := range sapMap {
				cur := merged[bhs]
				if cur == nil {
					merged[bhs] = s
					continue
				}
				cur.SAPPlant, cur.SAPDesc, cur.SAPSpare, cur.SAPPrice = s.SAPPlant, s.SAPDesc, s.SAPSpare, s.SAPPrice
				cur.SAPOldNo, cur.SAPFollowUp, cur.SAPStatus, cur.SAPProcType = s.SAPOldNo, s.SAPFollowUp, s.SAPStatus, s.SAPProcType
				cur.SAPMfr, cur.SAPDims = s.SAPMfr, s.SAPDims
			}
		}
	}
	stats.Merged = len(merged)
	if dryRun || (stats.EplanRows == 0 && stats.SAPRows == 0) {
		return stats, nil
	}

	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	now := time.Now().Format(time.RFC3339)
	const batchSize = 35 // 35 * 27 = 945 params < 999 SQLite limit
	const rowPH = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	stmts := make([]sqlite.Statement, 0, len(keys)/batchSize+4)
	for i := 0; i < len(keys); i += batchSize {
		batch := keys[i:min(i+batchSize, len(keys))]
		var sb strings.Builder
		sb.WriteString(`INSERT OR REPLACE INTO enrichment (bhs_no,eplan_group,eplan_product,eplan_mfr,eplan_type,eplan_order,eplan_desc1,eplan_desc2,eplan_desc3,eplan_tech,eplan_image,eplan_smacro,eplan_gmacro,eplan_width,eplan_height,eplan_depth,sap_plant,sap_desc,sap_spare,sap_price,sap_old_no,sap_followup,sap_status,sap_proc_type,sap_mfr,sap_dims,updated_at) VALUES `)
		args := make([]any, 0, len(batch)*27)
		for j, k := range batch {
			e := merged[k]
			if j > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(rowPH)
			args = append(args,
				e.BHSNo, e.EplanGroup, e.EplanProduct, e.EplanMfr, e.EplanType, e.EplanOrder,
				e.EplanDesc1, e.EplanDesc2, e.EplanDesc3, e.EplanTech, e.EplanImage, e.EplanSMacro, e.EplanGMacro,
				e.EplanWidth, e.EplanHeight, e.EplanDepth,
				e.SAPPlant, e.SAPDesc, e.SAPSpare, e.SAPPrice, e.SAPOldNo, e.SAPFollowUp,
				e.SAPStatus, e.SAPProcType, e.SAPMfr, e.SAPDims, now,
			)
		}
		stmts = append(stmts, sqlite.Statement{SQL: sb.String(), Args: args})
	}
	if epChanged && epSHA != "" && stats.EplanRows > 0 {
		stmts = append(stmts, sqlite.Statement{SQL: `INSERT OR REPLACE INTO meta (key,value) VALUES ('enrich_fp:eplan',?)`, Args: []any{epSHA}})
	}
	if sapChanged && sapSHA != "" && stats.SAPRows > 0 {
		stmts = append(stmts, sqlite.Statement{SQL: `INSERT OR REPLACE INTO meta (key,value) VALUES ('enrich_fp:sap',?)`, Args: []any{sapSHA}})
	}
	if _, err := store.db.Transaction(ctx, stmts); err != nil {
		return stats, err
	}
	return stats, nil
}
