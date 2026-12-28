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
		e.EplanTech != "" || e.EplanDesc2 != "" || e.EplanDesc3 != ""
}

func (e *PartEnrichment) HasSAP() bool {
	if e == nil {
		return false
	}
	return e.SAPStatus != "" || e.SAPDesc != "" || e.SAPPrice > 0 || e.SAPSpare != "" ||
		e.SAPOldNo != "" || e.SAPFollowUp != "" || e.SAPProcType != "" || e.SAPDims != ""
}

// EplanHeading returns EPLAN column I (Part: Designation 1), which is the part's
// heading / category name in English (or Chinese in localized exports).
func (e *PartEnrichment) EplanHeading() string {
	if e == nil {
		return ""
	}
	return strings.TrimSpace(e.EplanDesc1)
}

// EplanAllTech returns all EPLAN technical parameters from column K (Designation 2),
// column L (Designation 3), and column J (key Technical characteristics), intelligently
// formatted for units/decimals/spacing and deduplicated cleanly.
func (e *PartEnrichment) EplanAllTech() string {
	if e == nil {
		return ""
	}
	var rawParts []string
	var seenKeys []string
	addFormatted := func(raw string, prepend bool) {
		for _, item := range splitFormattedTechParams(raw) {
			key := techDedupKey(item)
			covered := false
			for _, cur := range seenKeys {
				if cur == key || (len(key) >= 3 && strings.Contains(cur, key)) {
					covered = true
					break
				}
			}
			if covered {
				continue
			}
			if prepend {
				rawParts = append([]string{item}, rawParts...)
				seenKeys = append([]string{key}, seenKeys...)
			} else {
				rawParts = append(rawParts, item)
				seenKeys = append(seenKeys, key)
			}
		}
	}
	addFormatted(e.EplanDesc2, false)
	addFormatted(e.EplanDesc3, false)
	// Include column J (primary key parameter) at the front if it isn't already covered by K/L.
	if j := strings.TrimSpace(e.EplanTech); j != "" {
		jItems := splitFormattedTechParams(j)
		for i := len(jItems) - 1; i >= 0; i-- {
			addFormatted(jItems[i], true)
		}
	}
	return strings.Join(rawParts, ", ")
}

// SAPFormattedDims returns SAP Size/dimensions cleanly formatted for units and layout.
func (e *PartEnrichment) SAPFormattedDims() string {
	if e == nil {
		return ""
	}
	return formatTechParams(e.SAPDims)
}

// ValidFollowUp extracts only genuine numeric follow-up material numbers (pure digits
// or legacy digits.digits), filtering out non-material placeholders like REPLACEMENT_PC.
func (e *PartEnrichment) ValidFollowUp() string {
	if e == nil {
		return ""
	}
	var out []string
	for _, tok := range splitPartNumbers(e.SAPFollowUp) {
		if isValidMaterialNo(tok) {
			out = append(out, tok)
		}
	}
	return strings.Join(out, ", ")
}

// FullEplanDesc returns the heading (column I) for English display compatibility.
func (e *PartEnrichment) FullEplanDesc() string {
	return e.EplanHeading()
}

// SAPCleanDesc strips the SAP Size/dimensions spec (column K) from SAP Material Description
// (column C) so the description only shows the material category without duplicating specs.
// Handles both exact suffix/substring matches and SAP's 40-char MAKTX truncation overlap.
func (e *PartEnrichment) SAPCleanDesc() string {
	if e == nil {
		return ""
	}
	return sapCleanDesc(e.SAPDesc, e.SAPDims)
}

func sapCleanDesc(desc, dims string) string {
	desc = strings.TrimSpace(desc)
	dims = strings.TrimSpace(dims)
	if desc == "" || dims == "" {
		return desc
	}
	dl, kl := strings.ToLower(desc), strings.ToLower(dims)
	if dl == kl {
		return ""
	}
	// 1. Exact suffix match (most common: "CABLE 3X35+3G6 MM2" minus "3X35+3G6 MM2").
	if strings.HasSuffix(dl, kl) {
		return strings.TrimRight(desc[:len(desc)-len(dims)], " ,;-/:·")
	}
	// 2. Exact embedded substring match.
	if idx := strings.Index(dl, kl); idx >= 0 {
		left := strings.TrimRight(desc[:idx], " ,;-/:·")
		right := strings.TrimLeft(desc[idx+len(dims):], " ,;-/:·")
		switch {
		case left == "":
			return right
		case right == "":
			return left
		default:
			return left + " " + right
		}
	}
	// 3. SAP 40-char truncation overlap (e.g. "SOFTWARE WINCC PACKAGE V7.5 128 VAR. ASI"
	//    ending with a prefix of "WINCC PACKAGE V7.5 128 VAR. ASIA").
	maxCheck := min(len(dl), len(kl))
	for n := maxCheck; n >= 6; n-- {
		if strings.HasSuffix(dl, kl[:n]) {
			cut := len(desc) - n
			if cut == 0 || desc[cut-1] == ' ' || desc[cut-1] == ',' || desc[cut-1] == '-' || desc[cut-1] == '/' {
				return strings.TrimRight(desc[:cut], " ,;-/:·")
			}
		}
	}
	return desc
}

func sapStatusShortLabel(code string) string {
	return strings.TrimSpace(code)
}

// sapSpareGrade returns the concise SAP spare grade letter ("A", "B", "C", "V", "X", ...)
// and returns "" when no grade is assigned (empty or "0").
func sapSpareGrade(flag string) string {
	g := strings.ToUpper(strings.TrimSpace(flag))
	if g == "" || g == "0" {
		return ""
	}
	return g
}

func sapSpareShortLabel(flag string) string {
	return sapSpareGrade(flag)
}

func sapProcShortLabel(proc string) string {
	switch strings.ToUpper(strings.TrimSpace(proc)) {
	case "F":
		return "F · 外购"
	case "E":
		return "E · 自制"
	case "":
		return ""
	default:
		return proc
	}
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

func (s *Store) loadMatchedEnrichmentsInterned(ctx context.Context, intern *stringInterner) (map[string]*PartEnrichment, error) {
	out := make(map[string]*PartEnrichment, 4096)
	const pageSize = 1000
	lastBHS := ""
	for {
		rows, err := s.db.Query(ctx,
			`SELECT e.bhs_no,e.eplan_group,e.eplan_product,e.eplan_mfr,e.eplan_type,e.eplan_order,e.eplan_desc1,e.eplan_desc2,e.eplan_desc3,e.eplan_tech,e.sap_plant,e.sap_desc,e.sap_spare,e.sap_price,e.sap_old_no,e.sap_followup,e.sap_status,e.sap_proc_type,e.sap_mfr,e.sap_dims
			 FROM enrichment e
			 WHERE e.bhs_no > ? AND EXISTS (SELECT 1 FROM parts p WHERE p.bhs_no = e.bhs_no)
			 ORDER BY e.bhs_no LIMIT ?`,
			lastBHS, pageSize)
		if err != nil {
			return nil, err
		}
		if len(rows.Values) == 0 {
			break
		}
		for _, v := range rows.Values {
			bhs := cloneStr(asStr(v, 0))
			if bhs == "" {
				continue
			}
			lastBHS = bhs
			out[bhs] = decodeEnrichmentRow(v, bhs, intern)
		}
		if len(rows.Values) < pageSize {
			break
		}
	}
	return out, nil
}

// LookupEnrichment fetches one EPLAN/SAP enrichment record directly from SQLite on demand.
func (s *Store) LookupEnrichment(ctx context.Context, bhs string) *PartEnrichment {
	if s == nil || s.db == nil || strings.TrimSpace(bhs) == "" {
		return nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT bhs_no,eplan_group,eplan_product,eplan_mfr,eplan_type,eplan_order,eplan_desc1,eplan_desc2,eplan_desc3,eplan_tech,sap_plant,sap_desc,sap_spare,sap_price,sap_old_no,sap_followup,sap_status,sap_proc_type,sap_mfr,sap_dims FROM enrichment WHERE bhs_no = ? LIMIT 1`,
		strings.TrimSpace(bhs))
	if err != nil || len(rows.Values) == 0 {
		return nil
	}
	return decodeEnrichmentRow(rows.Values[0], cloneStr(asStr(rows.Values[0], 0)), newStringInterner(16))
}

// ExtendedLibrarySummary computes the virtual EPLAN/SAP extended library counts directly in SQLite
// with ~0 bytes of Go heap overhead so startup never has to materialize 9,000+ virtual Parts.
func (s *Store) ExtendedLibrarySummary(ctx context.Context, masterParts []*Part) (int, WorkbookInfo) {
	if s == nil || s.db == nil {
		return 0, WorkbookInfo{}
	}
	existing := make(map[string]struct{}, len(masterParts))
	for _, p := range masterParts {
		if p.BHSNo != "" {
			existing[strings.ToLower(p.BHSNo)] = struct{}{}
		}
	}
	rows, err := s.db.Query(ctx, `SELECT bhs_no, eplan_group FROM enrichment`)
	if err != nil {
		return 0, WorkbookInfo{}
	}
	commonCnt, uncommonCnt := 0, 0
	for _, v := range rows.Values {
		bhs := asStr(v, 0)
		if bhs == "" || isPureLetterBHS(bhs) {
			continue
		}
		if _, ok := existing[strings.ToLower(bhs)]; ok {
			continue
		}
		if strings.EqualFold(asStr(v, 1), "common") {
			commonCnt++
		} else {
			uncommonCnt++
		}
	}
	total := commonCnt + uncommonCnt
	if total == 0 {
		return 0, WorkbookInfo{}
	}
	wb := WorkbookInfo{Category: "EPLAN / SAP 扩展库", SourceFile: virtualEplanSAPFile, Count: total}
	if commonCnt > 0 {
		wb.Sheets = append(wb.Sheets, SheetInfo{Name: extSheetCommon, Count: commonCnt})
	}
	if uncommonCnt > 0 {
		wb.Sheets = append(wb.Sheets, SheetInfo{Name: extSheetUncommon, Count: uncommonCnt})
	}
	return total, wb
}

// LoadExtendedParts materializes virtual extended Parts directly from SQLite on demand.
func (s *Store) LoadExtendedParts(ctx context.Context, masterParts []*Part) ([]*Part, WorkbookInfo) {
	if s == nil || s.db == nil {
		return nil, WorkbookInfo{}
	}
	intern := newStringInterner(512)
	allEnrich, err := s.loadEnrichmentsInterned(ctx, intern)
	if err != nil || len(allEnrich) == 0 {
		return nil, WorkbookInfo{}
	}
	parts, wb := buildExtendedParts(masterParts, allEnrich)
	s.ShrinkMemory(ctx)
	return parts, wb
}

func decodeEnrichmentRow(v []any, bhs string, intern *stringInterner) *PartEnrichment {
	return &PartEnrichment{
		BHSNo: bhs, EplanGroup: intern.Intern(asStr(v, 1)), EplanProduct: intern.Intern(asStr(v, 2)),
		EplanMfr: intern.Intern(asStr(v, 3)), EplanType: cloneStr(asStr(v, 4)), EplanOrder: cloneStr(asStr(v, 5)),
		EplanDesc1: intern.Intern(asStr(v, 6)), EplanDesc2: cloneStr(asStr(v, 7)), EplanDesc3: cloneStr(asStr(v, 8)),
		EplanTech: cloneStr(asStr(v, 9)), SAPPlant: intern.Intern(asStr(v, 10)), SAPDesc: cloneStr(asStr(v, 11)),
		SAPSpare: intern.Intern(asStr(v, 12)), SAPPrice: asFloat(v, 13), SAPOldNo: cloneStr(asStr(v, 14)),
		SAPFollowUp: cloneStr(asStr(v, 15)), SAPStatus: intern.Intern(asStr(v, 16)), SAPProcType: intern.Intern(asStr(v, 17)),
		SAPMfr: intern.Intern(asStr(v, 18)), SAPDims: cloneStr(asStr(v, 19)),
	}
}

func (s *Store) LoadEnrichments(ctx context.Context) (map[string]*PartEnrichment, error) {
	return s.loadEnrichmentsInterned(ctx, newStringInterner(512))
}

func (s *Store) loadEnrichmentsInterned(ctx context.Context, intern *stringInterner) (map[string]*PartEnrichment, error) {
	out := make(map[string]*PartEnrichment, 4096)
	const pageSize = 1000
	lastBHS := ""
	for {
		// Skip ignored columns (image/macros/W/H/D) and page 1,000 rows at a time to avoid transient FFI spikes.
		rows, err := s.db.Query(ctx,
			`SELECT bhs_no,eplan_group,eplan_product,eplan_mfr,eplan_type,eplan_order,eplan_desc1,eplan_desc2,eplan_desc3,eplan_tech,sap_plant,sap_desc,sap_spare,sap_price,sap_old_no,sap_followup,sap_status,sap_proc_type,sap_mfr,sap_dims FROM enrichment WHERE bhs_no > ? ORDER BY bhs_no LIMIT ?`,
			lastBHS, pageSize)
		if err != nil {
			return nil, err
		}
		if len(rows.Values) == 0 {
			break
		}
		for _, v := range rows.Values {
			bhs := cloneStr(asStr(v, 0))
			if bhs == "" {
				continue
			}
			lastBHS = bhs
			out[bhs] = decodeEnrichmentRow(v, bhs, intern)
		}
		if len(rows.Values) < pageSize {
			break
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
		p.Manufacturer = normalizeBrand(valueOr(e.EplanMfr, e.SAPMfr))
	}
	if strings.TrimSpace(p.Spec) == "" {
		p.Spec = valueOr(e.EplanType, valueOr(e.EplanAllTech(), e.SAPDims))
	}
	if strings.TrimSpace(p.DescriptionEN) == "" {
		p.DescriptionEN = valueOr(e.EplanHeading(), e.SAPCleanDesc())
	}
	if strings.TrimSpace(p.AlternateNo) == "" && e.SAPOldNo != "" {
		p.AlternateNo = e.SAPOldNo
	}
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
	intern := newStringInterner(256)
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
			DescriptionEN: intern.Intern(valueOr(e.EplanHeading(), e.SAPCleanDesc())),
			Spec:          valueOr(e.EplanType, valueOr(e.EplanAllTech(), e.SAPDims)),
			Manufacturer:  intern.Intern(normalizeBrand(valueOr(e.EplanMfr, e.SAPMfr))),
			OrderNo:       e.EplanOrder,
			Category:      "EPLAN / SAP 扩展库",
			Subcategory:   sheet,
			Price:         e.SAPPriceText(),
			SpareLevel:    intern.Intern(sapSpareGrade(e.SAPSpare)),
			AlternateNo:   e.SAPOldNo,
			RelatedPart:   e.ValidFollowUp(),
			Status:        status,
			Origin:        "eplan_sap",
			SourceFile:    virtualEplanSAPFile,
			SourceSheet:   sheet,
			Discontinued:  e.IsSAPBlocked(),
			Enrich:        e,
		}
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
		switch {
		case n == "partnumber":
			colIdx["bhs"] = i
		case n == "groupnumber":
			colIdx["grp"] = i
		case n == "productgrouping":
			colIdx["prod"] = i
		case n == "manufacturer":
			colIdx["mfr"] = i
		case n == "typenumber":
			colIdx["type"] = i
		case n == "ordernumber":
			colIdx["order"] = i
		case strings.HasPrefix(n, "part:designation1"):
			colIdx["d1"] = i
		case strings.HasPrefix(n, "part:designation2"):
			colIdx["d2"] = i
		case strings.HasPrefix(n, "part:designation3"):
			colIdx["d3"] = i
		case n == "technicalcharacteristics":
			colIdx["tech"] = i
		}
		// Explicitly ignore Image file, Schematic macro, Graphical macro, Width, Height, Depth.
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
			learnedHeadings := map[string]string{}
			for bhs, e := range epMap {
				cur := merged[bhs]
				if cur == nil {
					merged[bhs] = e
					continue
				}
				// Auto-learn EN <-> ZH heading pairs when syncing opposite-language EPLAN exports.
				oldH, newH := strings.TrimSpace(cur.EplanDesc1), strings.TrimSpace(e.EplanDesc1)
				if oldH != "" && newH != "" && hasCJK(oldH) != hasCJK(newH) {
					if hasCJK(newH) {
						learnedHeadings[oldH] = newH
					} else {
						learnedHeadings[newH] = oldH
					}
				}
				cur.EplanGroup, cur.EplanProduct, cur.EplanMfr = e.EplanGroup, e.EplanProduct, e.EplanMfr
				cur.EplanType, cur.EplanOrder = e.EplanType, e.EplanOrder
				cur.EplanDesc1, cur.EplanDesc2, cur.EplanDesc3, cur.EplanTech = e.EplanDesc1, e.EplanDesc2, e.EplanDesc3, e.EplanTech
				cur.EplanImage, cur.EplanSMacro, cur.EplanGMacro = e.EplanImage, e.EplanSMacro, e.EplanGMacro
				cur.EplanWidth, cur.EplanHeight, cur.EplanDepth = e.EplanWidth, e.EplanHeight, e.EplanDepth
			}
			if !dryRun && len(learnedHeadings) > 0 {
				_, _ = globalHeadingDict.MergeUserPairs(exeDir, learnedHeadings)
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
