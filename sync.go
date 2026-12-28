package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	xls "github.com/shakinm/xlsReader/xls"
	"github.com/xuri/excelize/v2"
)

type SyncResult struct {
	FilesScanned      int      `json:"files_scanned"`
	LocalCopies       int      `json:"local_copies"`
	LocalCopiesKept   int      `json:"local_copies_kept"`
	LocalCopiesFailed int      `json:"local_copies_failed"`
	FilesSkipped      int      `json:"files_skipped"`
	SheetsScanned     int      `json:"sheets_scanned"`
	NewPartsAdded     int      `json:"new_parts_added"`
	UpdatedParts      int      `json:"updated_parts"`
	UnchangedParts    int      `json:"unchanged_parts"`
	ManualPreserved   int      `json:"manual_preserved"`
	ExcludedPruned    int      `json:"excluded_pruned"`
	EnrichEplanRows    int               `json:"enrich_eplan_rows"`
	EnrichSAPRows      int               `json:"enrich_sap_rows"`
	EnrichMerged       int               `json:"enrich_merged"`
	NewBHSNumbers      []string          `json:"new_bhs_numbers,omitempty"`
	NewPartsPDFAdded   []PDFFile         `json:"new_parts_pdf_added,omitempty"`
	NewPartsPDFUpdated []PDFFile         `json:"new_parts_pdf_updated,omitempty"`
	NewPartsPDFMatches map[string]string `json:"new_parts_pdf_matches,omitempty"`
	NewPartsPDFNote    string            `json:"new_parts_pdf_note,omitempty"`
	Errors             []string          `json:"errors"`
	SummaryMessage     string            `json:"summary_message"`
	DryRun             bool              `json:"dry_run"`
}

var (
	oldWordRe    = regexp.MustCompile(`(?i)\bold\b`)
	scientificRe = regexp.MustCompile(`^\d+(\.\d+)?[eE]+[+-]?\d+$`)
)

func cleanCellText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := true
	for _, r := range s {
		if r == '\r' || r == '\u200b' {
			continue
		}
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		} else if r == 0x3000 || r == 0x00A0 {
			r = ' '
		}
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSuffix(b.String(), " ")
}

func normalizeHeaderName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if !unicode.IsSpace(r) && r != '_' && r != '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func categoryFromFilename(filename string) string {
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if len(base) >= 14 && strings.EqualFold(base[:14], "master e-list_") {
		base = base[14:]
	}
	raw := cleanCellText(base)
	if strings.Contains(raw, "&") && !strings.Contains(raw, " & ") {
		parts := strings.Split(raw, "&")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		raw = strings.Join(parts, " & ")
	}
	return cleanCellText(raw)
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func splitDescription(raw string) (string, string) {
	var cn, en []string
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r", ""), "\n") {
		if line = cleanCellText(line); line == "" {
			continue
		}
		if hasCJK(line) {
			cn = append(cn, line)
		} else {
			en = append(en, line)
		}
	}
	return strings.Join(cn, " "), strings.Join(en, " ")
}

// isPureLetterBHS reports whether a BHS part number contains letters but no
// digits at all (e.g. "TBD", "N/A", "Spare", "Option").
func isPureLetterBHS(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsDigit(r) {
			return false
		}
		if unicode.IsLetter(r) {
			hasLetter = true
		}
	}
	return hasLetter
}

func cleanBHS(val string) string {
	val = strings.ReplaceAll(cleanCellText(val), " ", "")
	if scientificRe.MatchString(val) {
		var f float64
		if _, err := fmt.Sscanf(val, "%g", &f); err == nil && f < 1e15 {
			val = fmt.Sprintf("%.0f", f)
		}
	}
	if isPureLetterBHS(val) {
		return ""
	}
	for _, r := range val {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return val
		}
	}
	return ""
}

func rowStatus(sheet, category, activeFlag string) string {
	ls, lc := strings.ToLower(sheet), strings.ToLower(category)
	if strings.Contains(ls, "obsolete") || strings.Contains(lc, "obsolete") ||
		oldWordRe.MatchString(sheet) || oldWordRe.MatchString(category) ||
		strings.Contains(sheet, "历史") || strings.Contains(category, "历史") ||
		strings.Contains(sheet, "作废") || strings.Contains(category, "作废") {
		return "obsolete"
	}
	if strings.Contains(ls, "inactive") || strings.Contains(lc, "inactive") ||
		strings.Contains(ls, "inative") || strings.Contains(lc, "inative") ||
		strings.Contains(sheet, "停用") || strings.Contains(category, "停用") {
		return "inactive"
	}
	switch strings.ToLower(strings.TrimSpace(activeFlag)) {
	case "no", "0", "false", "n", "停用", "否", "无效":
		return "inactive"
	case "obsolete", "历史", "作废":
		return "obsolete"
	}
	return "active"
}

func normalizeSourceStem(filename string) string {
	base := filepath.Base(filename)
	return strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
}

const normSourceSQL = `lower(replace(replace(replace(source_file, '.xlsx', ''), '.xlsm', ''), '.xls', ''))`

// Workbook reader (.xlsx via excelize with O(1) style pre-scan, .xls via xlsReader).
type worksheetData struct {
	name string
	rows [][]string
}

type workbookReader struct {
	excel     *excelize.File
	sheets    []worksheetData
	err       string
	hasRed    bool
	redStyles map[int]bool
}

func (w *workbookReader) Close() {
	if w != nil && w.excel != nil {
		_ = w.excel.Close()
		w.excel = nil
	}
}

func openWorkbook(filePath string) (*workbookReader, error) {
	if strings.EqualFold(filepath.Ext(filePath), ".xls") {
		book, err := xls.OpenFile(filePath)
		if err != nil {
			return nil, err
		}
		wb := &workbookReader{}
		for i := range book.GetNumberSheets() {
			sheet, err := book.GetSheet(i)
			if err != nil {
				if wb.err == "" {
					wb.err = fmt.Sprintf("第 %d 个工作表读取失败: %v", i+1, err)
				}
				continue
			}
			rows := make([][]string, 0, sheet.GetNumberRows())
			for _, row := range sheet.GetRows() {
				cols := row.GetCols()
				cells := make([]string, len(cols))
				for j, cell := range cols {
					cells[j] = cell.GetString()
				}
				rows = append(rows, cells)
			}
			wb.sheets = append(wb.sheets, worksheetData{sheet.GetName(), rows})
		}
		return wb, nil
	}
	f, err := excelize.OpenFile(filePath)
	if err != nil {
		return nil, err
	}
	wb := &workbookReader{excel: f, redStyles: map[int]bool{}}
	// Pre-scan stylesheet once: if no style has a red font/fill, skip per-cell style lookups.
	if f.Styles != nil && f.Styles.CellXfs != nil {
		for id := range len(f.Styles.CellXfs.Xf) {
			if st, err := f.GetStyle(id); err == nil && styleIsRed(st) {
				wb.redStyles[id] = true
				wb.hasRed = true
			} else {
				wb.redStyles[id] = false
			}
		}
	}
	for _, name := range f.GetSheetList() {
		rows, err := f.GetRows(name)
		if err != nil {
			if wb.err == "" {
				wb.err = fmt.Sprintf("工作表 %s 读取失败: %v", name, err)
			}
			continue
		}
		wb.sheets = append(wb.sheets, worksheetData{name, rows})
	}
	return wb, nil
}

func (w *workbookReader) cellRed(sheet string, row, col int) bool {
	if !w.hasRed || w.excel == nil || row < 1 || col < 1 {
		return false
	}
	cell, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return false
	}
	id, err := w.excel.GetCellStyle(sheet, cell)
	return err == nil && w.redStyles[id]
}

func styleIsRed(st *excelize.Style) bool {
	if st == nil {
		return false
	}
	if st.Font != nil && (isRedColor(st.Font.Color) || st.Font.ColorIndexed == 2) {
		return true
	}
	return slices.ContainsFunc(st.Fill.Color, isRedColor)
}

func isRedColor(v string) bool {
	v = strings.TrimPrefix(strings.TrimSpace(v), "#")
	if len(v) > 6 {
		v = v[len(v)-6:]
	}
	if len(v) != 6 {
		return false
	}
	r, e1 := strconv.ParseInt(v[0:2], 16, 64)
	g, e2 := strconv.ParseInt(v[2:4], 16, 64)
	b, e3 := strconv.ParseInt(v[4:6], 16, 64)
	return e1 == nil && e2 == nil && e3 == nil && r >= 0xB0 && g <= 0x80 && b <= 0x80
}

// Column mapping & header detection.
const (
	colBHS = iota
	colDescCN
	colDescEN
	colDescCombo
	colSpec
	colMfr
	colOrderNo
	colUnit
	colDispo
	colCert
	colMachine
	colRemark
	colImportFlag
	colPrice
	colSpareLevel
	colActiveFlag
	colAlternateNo
	colRelatedPart
	colCount
)

type colMapping struct {
	cols [colCount]int
	alt  *colMapping
}

func emptyMapping() colMapping {
	var m colMapping
	for i := range m.cols {
		m.cols[i] = -1
	}
	return m
}

func (m *colMapping) assign(f, c int) {
	if m.cols[f] == -1 {
		m.cols[f] = c
		return
	}
	if m.alt == nil {
		alt := emptyMapping()
		m.alt = &alt
	}
	if m.alt.cols[f] == -1 {
		m.alt.cols[f] = c
	}
}

var headerRules = []struct {
	field int
	subs  []string
	exact []string
}{
	{colDescCN, []string{"descriptioncn", "中文"}, []string{"零件名称中文"}},
	{colDescEN, []string{"descriptionen", "英文"}, []string{"零件名称英文"}},
	{colDescCombo, []string{"description", "零件名称"}, []string{"名称", "品名"}},
	{colSpec, []string{"specification", "型号", "规格"}, []string{"type"}},
	{colMfr, []string{"manufacture", "品牌", "供应商", "厂商", "制作商", "制造商", "生产商"}, nil},
	{colOrderNo, []string{"idno", "订货号", "orderno"}, nil},
	{colUnit, []string{"unit", "单位"}, nil},
	{colDispo, []string{"dispo", "属性"}, nil},
	{colCert, []string{"cert", "认证"}, nil},
	{colMachine, []string{"machine", "机型", "功能"}, nil},
	{colRemark, []string{"remark", "备注"}, nil},
	{colImportFlag, []string{"import", "whr", "进口"}, nil},
	{colPrice, []string{"price", "价格", "单价"}, nil},
	{colSpareLevel, []string{"spare", "备件"}, nil},
	{colActiveFlag, []string{"激活", "i/a", "active", "有效"}, nil},
	{colAlternateNo, []string{"二手零件", "二手件", "alternate", "旧零件", "gno"}, nil},
	{colRelatedPart, []string{"关联零件", "相关零件", "relatedpart", "组装件"}, nil},
}

func detectHeaders(rows [][]string) (int, colMapping) {
	for r := range min(10, len(rows)) {
		hasBHS, cur := false, emptyMapping()
		for c, cell := range rows[r] {
			h := normalizeHeaderName(cell)
			if h == "" {
				continue
			}
			if (strings.Contains(h, "bhs") && (strings.Contains(h, "part") || strings.Contains(h, "零件"))) ||
				h == "bhsno" || h == "materialnumber" || h == "bhs零件号" || h == "零件号" || h == "bhs编号" {
				cur.assign(colBHS, c)
				hasBHS = true
				continue
			}
		ruleLoop:
			for _, rule := range headerRules {
				for _, sub := range rule.subs {
					if strings.Contains(h, sub) {
						cur.assign(rule.field, c)
						break ruleLoop
					}
				}
				if slices.Contains(rule.exact, h) {
					cur.assign(rule.field, c)
					break
				}
			}
		}
		if hasBHS {
			return r, cur
		}
	}
	return -1, emptyMapping()
}

func getCell(row []string, col int) string {
	if col >= 0 && col < len(row) {
		return cleanCellText(row[col])
	}
	return ""
}

func partsFromRow(row []string, m colMapping, fileName, sheetName, category string, sourceRow int64, red bool) []*Part {
	primary := partFromRowWith(row, &m, fileName, sheetName, category, sourceRow, nil, red)
	var parts []*Part
	if primary != nil {
		parts = append(parts, primary)
	}
	if m.alt != nil && m.alt.cols[colBHS] >= 0 {
		if sec := partFromRowWith(row, m.alt, fileName, sheetName, category, sourceRow, &m, false); sec != nil &&
			(primary == nil || sec.BHSNo != primary.BHSNo || sec.Spec != primary.Spec || sec.DescriptionCN != primary.DescriptionCN) {
			parts = append(parts, sec)
		}
	}
	return parts
}

func partFromRowWith(row []string, m *colMapping, fileName, sheetName, category string, sourceRow int64, fb *colMapping, red bool) *Part {
	shared := func(f int) string {
		if m.cols[f] >= 0 {
			if v := getCell(row, m.cols[f]); v != "" {
				return v
			}
		}
		if fb != nil && fb.cols[f] >= 0 {
			return getCell(row, fb.cols[f])
		}
		return ""
	}
	bhsNo := cleanBHS(getCell(row, m.cols[colBHS]))
	descCN, descEN := getCell(row, m.cols[colDescCN]), getCell(row, m.cols[colDescEN])
	if c := m.cols[colDescCombo]; c >= 0 && c < len(row) && (descCN == "" || descEN == "") {
		cn, en := splitDescription(row[c])
		descCN, descEN = valueOr(descCN, cn), valueOr(descEN, en)
	}
	if (descCN != "" || descEN != "") && !hasCJK(descCN) && hasCJK(descEN) {
		descCN, descEN = descEN, descCN
	}
	spec := shared(colSpec)
	if (bhsNo == "" && descCN == "" && descEN == "") ||
		(bhsNo != "" && len([]rune(bhsNo)) < 6 && descCN == "" && descEN == "" && spec == "" && shared(colMfr) == "" && shared(colOrderNo) == "") {
		return nil
	}
	joined := strings.TrimSpace(bhsNo + " " + descCN + " " + descEN + " " + spec)
	for _, pfx := range []string{"===", "---", "***", "###"} {
		if strings.HasPrefix(joined, pfx) {
			return nil
		}
	}
	activeFlag := shared(colActiveFlag)
	return &Part{
		BHSNo: bhsNo, DescriptionCN: descCN, DescriptionEN: descEN, Spec: spec,
		Manufacturer: shared(colMfr), OrderNo: shared(colOrderNo), Category: category, Subcategory: sheetName,
		Unit: valueOr(shared(colUnit), "个"), Dispo: shared(colDispo), Cert: shared(colCert), Machine: shared(colMachine),
		ImportFlag: shared(colImportFlag), Remark: shared(colRemark), Price: shared(colPrice),
		SpareLevel: shared(colSpareLevel), ActiveFlag: activeFlag, AlternateNo: shared(colAlternateNo),
		RelatedPart: shared(colRelatedPart), Status: rowStatus(sheetName, category, activeFlag),
		Discontinued: red, SourceFile: fileName, SourceSheet: sheetName, SourceRow: sourceRow,
	}
}

// Workbook discovery, local cache, and Excel COM opener.
func collectWorkbooks(exeDir string, paths, excluded []string) (map[string]string, int, []string) {
	type cand struct {
		rank int
		path string
	}
	extRank := map[string]int{".xlsx": 3, ".xlsm": 2, ".xls": 1}
	cands, skipped := map[string]cand{}, 0
	var notes []string
	for _, p := range paths {
		dir := resolveConfiguredDir(exeDir, p)
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			notes = append(notes, fmt.Sprintf("%s: %v", dir, err))
			continue
		}
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), "~$") {
				continue
			}
			name := e.Name()
			rank := extRank[strings.ToLower(filepath.Ext(name))]
			if rank == 0 {
				continue
			}
			full := filepath.Join(dir, name)
			if workbookExcluded(exeDir, name, full, excluded) || !strings.HasPrefix(strings.ToLower(name), "master e-list_") {
				skipped++
				continue
			}
			stem := normalizeSourceStem(name)
			if cur, ok := cands[stem]; !ok || rank > cur.rank {
				cands[stem] = cand{rank, full}
			}
		}
	}
	files := make(map[string]string, len(cands))
	for _, c := range cands {
		files[filepath.Base(c.path)] = c.path
	}
	return files, skipped, notes
}

func normalizeExcludeEntry(exeDir, raw string) (entry string, isExcelFile, hasSep bool) {
	s := strings.Trim(os.ExpandEnv(expandWindowsEnv(strings.TrimSpace(raw))), `"'`)
	if s == "" {
		return "", false, false
	}
	hasSep = strings.ContainsAny(s, `/\`)
	if !hasSep {
		return s, true, false
	}
	s = filepath.Clean(s)
	if !filepath.IsAbs(s) && !strings.HasPrefix(s, `\\`) {
		s = filepath.Clean(filepath.Join(exeDir, s))
	}
	ext := strings.ToLower(filepath.Ext(s))
	isExcelFile = ext == ".xlsx" || ext == ".xlsm" || ext == ".xls"
	return s, isExcelFile, true
}

func workbookExcluded(exeDir, name, fullPath string, excluded []string) bool {
	lowerFull := strings.ToLower(filepath.Clean(fullPath))
	stem := normalizeSourceStem(name)
	for _, raw := range excluded {
		entry, _, hasSep := normalizeExcludeEntry(exeDir, raw)
		if entry == "" {
			continue
		}
		if !hasSep {
			if strings.EqualFold(entry, name) || normalizeSourceStem(entry) == stem {
				return true
			}
			continue
		}
		le := strings.ToLower(entry)
		if lowerFull == le || strings.HasPrefix(lowerFull, le+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func isSourceFileExcluded(exeDir, sourceFile string, masterlistPaths, excluded []string) bool {
	sourceFile = strings.TrimSpace(sourceFile)
	if sourceFile == "" || len(excluded) == 0 {
		return false
	}
	base := filepath.Base(sourceFile)
	stem := normalizeSourceStem(base)
	for _, raw := range excluded {
		entry, isFile, hasSep := normalizeExcludeEntry(exeDir, raw)
		if entry == "" {
			continue
		}
		if !hasSep {
			if strings.EqualFold(entry, base) || normalizeSourceStem(entry) == stem {
				return true
			}
			continue
		}
		if isFile {
			if strings.EqualFold(filepath.Base(entry), base) || normalizeSourceStem(entry) == stem {
				return true
			}
		}
	}
	cands := resolveAllExcelPaths(exeDir, base, masterlistPaths)
	if len(cands) > 0 {
		allExcluded := true
		for _, c := range cands {
			if !workbookExcluded(exeDir, filepath.Base(c), c, excluded) {
				allExcluded = false
				break
			}
		}
		if allExcluded {
			return true
		}
	}
	return false
}

func localWorkbookDir(exeDir string) string { return filepath.Join(exeDir, "data", "workbooks") }

func localWorkbookPath(exeDir, fileName string) string {
	stem := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	sum := sha256.Sum256([]byte(strings.ToLower(stem)))
	return filepath.Join(localWorkbookDir(exeDir), sanitizeFileName(stem)+" _"+hex.EncodeToString(sum[:6])+filepath.Ext(fileName))
}

func localWorkbookFor(exeDir, fileName string) string {
	if dst := localWorkbookPath(exeDir, fileName); fileExists(dst) {
		return dst
	}
	return ""
}

func hasLocalWorkbooks(exeDir string) bool {
	entries, err := os.ReadDir(localWorkbookDir(exeDir))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), "master e-list_")
	})
}

func syncLocalWorkbooks(exeDir string, files map[string]string) (copied, unchanged, missing int, notes []string) {
	if err := os.MkdirAll(localWorkbookDir(exeDir), 0o755); err != nil {
		return 0, 0, 0, []string{err.Error()}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, src := range files {
		wg.Add(1)
		go func(sourcePath string) {
			defer wg.Done()
			fileName := filepath.Base(sourcePath)
			dst := localWorkbookPath(exeDir, fileName)
			srcInfo, err := os.Stat(sourcePath)
			if err != nil {
				return
			}
			if dstInfo, err := os.Stat(dst); err == nil && dstInfo.Size() == srcInfo.Size() && !dstInfo.ModTime().Before(srcInfo.ModTime()) {
				mu.Lock()
				unchanged++
				mu.Unlock()
				return
			}
			err = copyFileAtomic(sourcePath, dst)
			mu.Lock()
			if err != nil {
				missing++
				notes = append(notes, fmt.Sprintf("%s: %v", fileName, err))
			} else {
				copied++
			}
			mu.Unlock()
		}(src)
	}
	wg.Wait()
	return
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if fi, err := os.Stat(src); err == nil {
		_ = os.Chtimes(tmp, time.Now(), fi.ModTime())
	}
	_ = os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var shellOpenPath = func(path string) error { return mygo.Shell.OpenPath(path) }

func openPathInExcel(path, password string, usePassword bool) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("未找到原表文件")
	}
	if usePassword && password != "" {
		if err := openInExcelWithPassword(path, password); err == nil {
			return nil
		}
	}
	return shellOpenPath(path)
}

func openWorkbookInExcel(exeDir, fileName, password string, usePassword bool) error {
	path := localWorkbookFor(exeDir, fileName)
	if path == "" {
		return fmt.Errorf("本地还没有这份原表的副本，请先同步原表")
	}
	return openPathInExcel(path, password, usePassword)
}

func openInExcelWithPassword(path, password string) error {
	_, err := openWorkbookCOM(path, password, false)
	return err
}

func openWorkbookCOM(path, password string, closeAfter bool) (readOnly bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	defer ole.CoUninitialize()
	unknown, err := oleutil.CreateObject("Excel.Application")
	if err != nil {
		return false, fmt.Errorf("Excel 不可用: %w", err)
	}
	defer unknown.Release()
	excel, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return false, err
	}
	defer excel.Release()
	_, _ = oleutil.PutProperty(excel, "Visible", false)
	_, _ = oleutil.PutProperty(excel, "DisplayAlerts", false)
	wbVar, err := oleutil.GetProperty(excel, "Workbooks")
	if err != nil {
		return false, fmt.Errorf("无法取得 Excel 工作簿集合: %w", err)
	}
	books := wbVar.ToIDispatch()
	if books == nil {
		return false, fmt.Errorf("Excel 未返回工作簿集合")
	}
	defer books.Release()
	var opened *ole.VARIANT
	if password != "" {
		// Workbooks.Open(Filename, UpdateLinks, ReadOnly, Format, Password, WriteResPassword, IgnoreReadOnlyRecommended)
		opened, err = oleutil.CallMethod(books, "Open", path, nil, false, nil, password, password, true)
		if err != nil {
			opened, err = oleutil.CallMethod(books, "Open", path, nil, true, nil, password, password, true)
		}
	} else {
		opened, err = oleutil.CallMethod(books, "Open", path, nil, false, nil, nil, nil, true)
	}
	if err != nil {
		return false, err
	}
	if wb := opened.ToIDispatch(); wb != nil {
		if ro, roErr := oleutil.GetProperty(wb, "ReadOnly"); roErr == nil {
			readOnly, _ = ro.Value().(bool)
			ro.Clear()
		}
		if closeAfter {
			_, _ = oleutil.CallMethod(wb, "Close", false)
		}
	}
	opened.Clear()
	if closeAfter {
		_, _ = oleutil.CallMethod(excel, "Quit")
		return readOnly, nil
	}
	_ = oleutil.MustPutProperty(excel, "DisplayAlerts", true)
	_, err = oleutil.PutProperty(excel, "Visible", true)
	return readOnly, err
}

// High-performance in-memory diffing + SHA-256 fingerprint + batched single-transaction sync.
type existingImport struct {
	id     int64
	origin string
	p      Part
}
type rowKey struct {
	sheet, key string
	row        int64
}
type sheetKey struct{ sheet, key string }
type bhsSpecKey struct{ bhs, spec string }

type workbookExistingIndex struct {
	byRow      map[rowKey]*existingImport
	bySheetKey map[sheetKey][]*existingImport
	byBHSSpec  map[bhsSpecKey][]*existingImport
}

func loadWorkbookExisting(ctx context.Context, store *Store, stem string) (*workbookExistingIndex, error) {
	rows, err := store.db.Query(ctx, `SELECT id,origin,bhs_no,description_cn,description_en,spec,manufacturer,order_no,category,subcategory,unit,dispo,cert,machine,import_flag,remark,price,spare_level,active_flag,alternate_no,related_part,status,extra_json,source_file,source_sheet,source_row FROM parts WHERE `+normSourceSQL+`=?`, stem)
	if err != nil {
		return nil, err
	}
	idx := &workbookExistingIndex{
		byRow:      make(map[rowKey]*existingImport, len(rows.Values)),
		bySheetKey: make(map[sheetKey][]*existingImport, len(rows.Values)),
		byBHSSpec:  make(map[bhsSpecKey][]*existingImport, len(rows.Values)),
	}
	for _, v := range rows.Values {
		p := Part{
			BHSNo: asStr(v, 2), DescriptionCN: asStr(v, 3), DescriptionEN: asStr(v, 4), Spec: asStr(v, 5),
			Manufacturer: asStr(v, 6), OrderNo: asStr(v, 7), Category: asStr(v, 8), Subcategory: asStr(v, 9),
			Unit: asStr(v, 10), Dispo: asStr(v, 11), Cert: asStr(v, 12), Machine: asStr(v, 13),
			ImportFlag: asStr(v, 14), Remark: asStr(v, 15), Price: asStr(v, 16), SpareLevel: asStr(v, 17),
			ActiveFlag: asStr(v, 18), AlternateNo: asStr(v, 19), RelatedPart: asStr(v, 20), Status: asStr(v, 21),
			ExtraJSON: asStr(v, 22), SourceFile: asStr(v, 23), SourceSheet: asStr(v, 24), SourceRow: asInt(v, 25),
		}
		p.Discontinued = strings.Contains(p.ExtraJSON, `"discontinued":true`)
		item := &existingImport{asInt(v, 0), asStr(v, 1), p}
		k := valueOr(p.BHSNo, p.DescriptionCN)
		if _, ok := idx.byRow[rowKey{p.SourceSheet, k, p.SourceRow}]; !ok {
			idx.byRow[rowKey{p.SourceSheet, k, p.SourceRow}] = item
		}
		idx.bySheetKey[sheetKey{p.SourceSheet, k}] = append(idx.bySheetKey[sheetKey{p.SourceSheet, k}], item)
		if p.BHSNo != "" {
			idx.byBHSSpec[bhsSpecKey{p.BHSNo, p.Spec}] = append(idx.byBHSSpec[bhsSpecKey{p.BHSNo, p.Spec}], item)
		}
	}
	return idx, nil
}

func (idx *workbookExistingIndex) find(sheet string, sourceRow int64, fresh *Part) *existingImport {
	k := valueOr(fresh.BHSNo, fresh.DescriptionCN)
	if hit := idx.byRow[rowKey{sheet, k, sourceRow}]; hit != nil {
		return hit
	}
	for _, hit := range idx.bySheetKey[sheetKey{sheet, k}] {
		if importedPartEqual(&hit.p, fresh, true) {
			return hit
		}
	}
	if fresh.BHSNo != "" {
		if hits := idx.byBHSSpec[bhsSpecKey{fresh.BHSNo, fresh.Spec}]; len(hits) == 1 && importedPartEqual(&hits[0].p, fresh, false) {
			return hits[0]
		}
	}
	return nil
}

func importedPartEqual(old, fresh *Part, checkSheet bool) bool {
	return normalizeSourceStem(old.SourceFile) == normalizeSourceStem(fresh.SourceFile) &&
		old.BHSNo == fresh.BHSNo && old.DescriptionCN == fresh.DescriptionCN && old.DescriptionEN == fresh.DescriptionEN &&
		old.Spec == fresh.Spec && old.Manufacturer == fresh.Manufacturer && old.OrderNo == fresh.OrderNo &&
		old.Category == fresh.Category && old.Subcategory == fresh.Subcategory && old.Unit == fresh.Unit &&
		old.Dispo == fresh.Dispo && old.Cert == fresh.Cert && old.Machine == fresh.Machine &&
		old.ImportFlag == fresh.ImportFlag && old.Remark == fresh.Remark && old.Price == fresh.Price &&
		old.SpareLevel == fresh.SpareLevel && old.ActiveFlag == fresh.ActiveFlag &&
		old.AlternateNo == fresh.AlternateNo && old.RelatedPart == fresh.RelatedPart &&
		old.Status == fresh.Status && old.Discontinued == fresh.Discontinued &&
		(!checkSheet || old.SourceSheet == fresh.SourceSheet)
}

func discontinuedExtra(d bool) string {
	if d {
		return `{"discontinued":true}`
	}
	return "{}"
}

func syncExcelMasterlist(ctx context.Context, store *Store, exeDir string, paths, excluded []string, dryRun bool) (*SyncResult, error) {
	res := &SyncResult{DryRun: dryRun}
	now := time.Now().Format(time.RFC3339)

	var stmts []sqlite.Statement
	var toInsert []*Part
	seenNewBHS := make(map[string]bool)
	anyChanged := false

	if !dryRun && len(excluded) > 0 {
		if rows, err := store.db.Query(ctx, `SELECT DISTINCT source_file FROM parts WHERE source_file<>'' UNION SELECT DISTINCT source_file FROM source_sheets WHERE source_file<>''`); err == nil {
			for _, v := range rows.Values {
				sf := asStr(v, 0)
				if isSourceFileExcluded(exeDir, sf, paths, excluded) {
					stem := normalizeSourceStem(sf)
					stmts = append(stmts,
						sqlite.Statement{SQL: `DELETE FROM parts WHERE source_file=? AND origin<>'manual'`, Args: []any{sf}},
						sqlite.Statement{SQL: `DELETE FROM source_sheets WHERE source_file=?`, Args: []any{sf}},
						sqlite.Statement{SQL: `DELETE FROM meta WHERE key=?`, Args: []any{"wb_fp:" + stem}},
					)
					if local := localWorkbookFor(exeDir, sf); local != "" {
						_ = os.Remove(local)
					}
					res.ExcludedPruned++
					anyChanged = true
				}
			}
		}
	}

	files, skipped, notes := collectWorkbooks(exeDir, paths, excluded)
	res.FilesSkipped = skipped
	res.Errors = append(res.Errors, notes...)
	if len(files) == 0 {
		if !dryRun && len(stmts) > 0 {
			if _, err := store.db.Transaction(ctx, stmts); err != nil {
				return res, err
			}
		}
		res.SummaryMessage = "未检索到 Master E-list_*.xlsx / *.xls 原表，请检查原表路径设置。"
		return res, nil
	}
	res.FilesScanned = len(files)

	if !dryRun {
		res.LocalCopies, res.LocalCopiesKept, res.LocalCopiesFailed, notes = syncLocalWorkbooks(exeDir, files)
		res.Errors = append(res.Errors, notes...)
		for name := range files {
			if local := localWorkbookFor(exeDir, name); local != "" {
				files[name] = local
			}
		}
	}

	savedFP := map[string]string{}
	if rows, err := store.db.Query(ctx, `SELECT key,value FROM meta WHERE key LIKE 'wb_fp:%'`); err == nil {
		for _, v := range rows.Values {
			savedFP[asStr(v, 0)] = asStr(v, 1)
		}
	}

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, fileName := range names {
		stem := normalizeSourceStem(fileName)
		fpKey := "wb_fp:" + stem
		sha, _ := fileSHA256(files[fileName])
		if sha != "" && savedFP[fpKey] != "" {
			if parts := strings.Split(savedFP[fpKey], "|"); len(parts) == 4 && parts[0] == sha {
				sh, _ := strconv.Atoi(parts[1])
				unc, _ := strconv.Atoi(parts[2])
				man, _ := strconv.Atoi(parts[3])
				res.SheetsScanned, res.UnchangedParts, res.ManualPreserved = res.SheetsScanned+sh, res.UnchangedParts+unc, res.ManualPreserved+man
				continue
			}
		}

		wb, err := openWorkbook(files[fileName])
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 打开失败: %v", fileName, err))
			continue
		}
		if wb.err != "" {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", fileName, wb.err))
		}
		existingIdx, err := loadWorkbookExisting(ctx, store, stem)
		if err != nil {
			wb.Close()
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 读取已有记录失败: %v", fileName, err))
			continue
		}
		if !dryRun && len(existingIdx.byRow) > 0 {
			stmts = append(stmts,
				sqlite.Statement{SQL: `DELETE FROM source_sheets WHERE ` + normSourceSQL + `=? AND lower(source_file)<>lower(?)`, Args: []any{stem, fileName}},
				sqlite.Statement{SQL: `UPDATE parts SET source_file=? WHERE ` + normSourceSQL + `=? AND lower(source_file)<>lower(?)`, Args: []any{fileName, stem, fileName}},
			)
		}

		category := categoryFromFilename(fileName)
		wbSheets, wbImported, wbManual := 0, 0, 0
		for _, sheet := range wb.sheets {
			if len(sheet.rows) == 0 {
				continue
			}
			wbSheets++
			headerIdx, m := detectHeaders(sheet.rows)
			if headerIdx < 0 || m.cols[colBHS] < 0 {
				continue
			}
			if !dryRun {
				stmts = append(stmts, sqlite.Statement{
					SQL: `INSERT OR IGNORE INTO source_sheets (source_file,source_sheet,category) VALUES (?,?,?)`, Args: []any{fileName, sheet.name, category},
				})
			}
			for r := headerIdx + 1; r < len(sheet.rows); r++ {
				red := wb.cellRed(sheet.name, r+1, m.cols[colBHS]+1)
				for _, p := range partsFromRow(sheet.rows[r], m, fileName, sheet.name, category, int64(r+1), red) {
					if red {
						p.Status = "obsolete"
					}
					p.Origin, p.SearchText = "import", partSearchText(p)
					existing := existingIdx.find(sheet.name, p.SourceRow, p)
					if existing == nil {
						res.NewPartsAdded++
						if bhs := strings.TrimSpace(p.BHSNo); bhs != "" && !seenNewBHS[strings.ToLower(bhs)] {
							seenNewBHS[strings.ToLower(bhs)] = true
							res.NewBHSNumbers = append(res.NewBHSNumbers, bhs)
						}
						wbImported++
						anyChanged = true
						if !dryRun {
							toInsert = append(toInsert, p)
						}
					} else if existing.origin == "manual" {
						res.ManualPreserved++
						wbManual++
					} else if importedPartEqual(&existing.p, p, true) {
						res.UnchangedParts++
						wbImported++
					} else {
						res.UpdatedParts++
						wbImported++
						anyChanged = true
						if !dryRun {
							stmts = append(stmts, sqlite.Statement{
								SQL: `UPDATE parts SET bhs_no=?,description_cn=?,description_en=?,spec=?,manufacturer=?,order_no=?,category=?,subcategory=?,unit=?,dispo=?,cert=?,machine=?,import_flag=?,remark=?,price=?,spare_level=?,active_flag=?,alternate_no=?,related_part=?,status=?,search_text=?,extra_json=?,source_file=?,source_sheet=?,source_row=?,updated_at=? WHERE id=?`,
								Args: []any{
									p.BHSNo, p.DescriptionCN, p.DescriptionEN, p.Spec, p.Manufacturer, p.OrderNo,
									p.Category, p.Subcategory, p.Unit, p.Dispo, p.Cert, p.Machine, p.ImportFlag, p.Remark,
									p.Price, p.SpareLevel, p.ActiveFlag, p.AlternateNo, p.RelatedPart, p.Status,
									p.SearchText, discontinuedExtra(p.Discontinued), p.SourceFile, p.SourceSheet, p.SourceRow, now, existing.id,
								},
							})
						}
					}
				}
			}
		}
		wb.Close()
		res.SheetsScanned += wbSheets
		if !dryRun && sha != "" {
			stmts = append(stmts, sqlite.Statement{
				SQL:  `INSERT OR REPLACE INTO meta (key,value) VALUES (?,?)`,
				Args: []any{fpKey, fmt.Sprintf("%s|%d|%d|%d", sha, wbSheets, wbImported, wbManual)},
			})
		}
	}

	if !dryRun && (anyChanged || len(stmts) > 0) {
		const batchSize = 35
		const rowPH = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
		for i := 0; i < len(toInsert); i += batchSize {
			batch := toInsert[i:min(i+batchSize, len(toInsert))]
			var sb strings.Builder
			sb.WriteString(`INSERT INTO parts (bhs_no,description_cn,description_en,spec,manufacturer,order_no,category,subcategory,unit,dispo,cert,machine,import_flag,remark,price,spare_level,active_flag,alternate_no,related_part,status,origin,search_text,extra_json,source_file,source_sheet,source_row,created_at,updated_at) VALUES `)
			args := make([]any, 0, len(batch)*28)
			for j, p := range batch {
				if j > 0 {
					sb.WriteByte(',')
				}
				sb.WriteString(rowPH)
				args = append(args,
					p.BHSNo, p.DescriptionCN, p.DescriptionEN, p.Spec, p.Manufacturer, p.OrderNo,
					p.Category, p.Subcategory, p.Unit, p.Dispo, p.Cert, p.Machine, p.ImportFlag, p.Remark,
					p.Price, p.SpareLevel, p.ActiveFlag, p.AlternateNo, p.RelatedPart, p.Status, "import",
					p.SearchText, discontinuedExtra(p.Discontinued), p.SourceFile, p.SourceSheet, p.SourceRow, now, now,
				)
			}
			stmts = append(stmts, sqlite.Statement{SQL: sb.String(), Args: args})
		}
		stmts = append(stmts,
			sqlite.Statement{SQL: `INSERT OR REPLACE INTO meta (key,value) VALUES ('imported_at',?)`, Args: []any{time.Now().Format("2006.01.02 / 15:04")}},
			sqlite.Statement{SQL: `INSERT INTO activity (action,title,detail,operator,created_at) VALUES ('excel_sync','从 Excel 原表同步',?,'设计同步',?)`,
				Args: []any{fmt.Sprintf("新增 %d 件，更新 %d 件，保护手工维护 %d 件", res.NewPartsAdded, res.UpdatedParts, res.ManualPreserved), now}},
		)
		if _, err := store.db.Transaction(ctx, stmts); err != nil {
			return res, err
		}
	}

	skipNote := ""
	if res.FilesSkipped > 0 {
		skipNote = fmt.Sprintf("，跳过 %d 份非 Master E-list 表格或已排除的表格", res.FilesSkipped)
	}
	if dryRun {
		res.SummaryMessage = fmt.Sprintf("检测完成：已扫描 %d 份 Master E-list 表格（%d 个工作表）%s，检测到新增 %d 件器件，更新 %d 件，无变更 %d 件，已保护手工维护 %d 件。",
			res.FilesScanned, res.SheetsScanned, skipNote, res.NewPartsAdded, res.UpdatedParts, res.UnchangedParts, res.ManualPreserved)
	} else {
		res.SummaryMessage = fmt.Sprintf("同步成功：已同步 %d 份 Master E-list 表格（%d 个工作表）%s，成功入库新增 %d 件器件，更新 %d 件，已保护手工维护 %d 件。",
			res.FilesScanned, res.SheetsScanned, skipNote, res.NewPartsAdded, res.UpdatedParts, res.ManualPreserved)
	}
	if store != nil {
		store.ShrinkMemory(ctx)
	}
	return res, nil
}

type autoSyncState struct {
	mu         sync.Mutex
	stop       chan struct{}
	jobRunning bool
}

func (a *app) startAutoSync() {
	a.autoSync.mu.Lock()
	defer a.autoSync.mu.Unlock()
	if a.autoSync.stop != nil || a.cfg.AutoSyncMinutes <= 0 {
		return
	}
	stop := make(chan struct{})
	a.autoSync.stop = stop
	interval := time.Duration(a.cfg.AutoSyncMinutes) * time.Minute
	go func() {
		timer := time.NewTimer(min(interval, 5*time.Minute))
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return
			case <-timer.C:
			}
			a.publish(a.runAutoSync)
			timer.Reset(interval)
		}
	}()
}

func (a *app) stopAutoSync() {
	a.autoSync.mu.Lock()
	defer a.autoSync.mu.Unlock()
	if a.autoSync.stop != nil {
		close(a.autoSync.stop)
		a.autoSync.stop = nil
	}
}

func (a *app) restartAutoSync() { a.stopAutoSync(); a.startAutoSync() }

func (a *app) pdfAutoSyncInterval() time.Duration {
	if a.cfg.PDFAutoSyncHours <= 0 {
		return 0
	}
	return time.Duration(a.cfg.PDFAutoSyncHours) * time.Hour
}

func (a *app) startPDFAutoSync() {
	a.autoPDFSync.mu.Lock()
	defer a.autoPDFSync.mu.Unlock()
	interval := a.pdfAutoSyncInterval()
	if a.autoPDFSync.stop != nil || interval <= 0 {
		return
	}
	stop := make(chan struct{})
	a.autoPDFSync.stop = stop
	// Align the first tick to ScannedAt + interval so restarts don't lose track of the 24h cadence.
	firstDelay := interval
	if at := a.pdfScanner.ScannedAt(); !at.IsZero() {
		if rem := interval - time.Since(at); rem > time.Minute {
			firstDelay = rem
		} else {
			firstDelay = interval
		}
	}
	go func() {
		timer := time.NewTimer(firstDelay)
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return
			case <-timer.C:
			}
			a.publish(a.runAutoPDFSync)
			timer.Reset(interval)
		}
	}()
}

func (a *app) stopPDFAutoSync() {
	a.autoPDFSync.mu.Lock()
	defer a.autoPDFSync.mu.Unlock()
	if a.autoPDFSync.stop != nil {
		close(a.autoPDFSync.stop)
		a.autoPDFSync.stop = nil
	}
}

func (a *app) restartPDFAutoSync() { a.stopPDFAutoSync(); a.startPDFAutoSync() }

func (a *app) runAutoPDFSync() {
	if a.pdfScanner == nil || a.cfg.PDFAutoSyncHours <= 0 {
		return
	}
	a.autoPDFSync.mu.Lock()
	if a.autoPDFSync.jobRunning {
		a.autoPDFSync.mu.Unlock()
		return
	}
	a.autoPDFSync.jobRunning = true
	a.autoPDFSync.mu.Unlock()
	go func() {
		rep, err := a.pdfScanner.SyncWithReport(true)
		a.publish(func() {
			a.autoPDFSync.mu.Lock()
			a.autoPDFSync.jobRunning = false
			a.autoPDFSync.mu.Unlock()
			a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
			if rep != nil {
				a.pdfSyncReportSig.Set(rep)
			}
			if a.fileListOpenSig.Peek() {
				a.refreshFileListDisplay()
			}
			a.refreshTray()
			if err == nil && rep != nil && (len(rep.Added) > 0 || len(rep.Updated) > 0) {
				a.toast(fmt.Sprintf("定时手册同步完成：新增 %d 份，更新 %d 份", len(rep.Added), len(rep.Updated)))
			}
		})
	}()
}

func syncAllSources(ctx context.Context, store *Store, exeDir string, paths, excluded []string, eplanPath, sapPath string, dryRun bool) (*SyncResult, error) {
	res, err := syncExcelMasterlist(ctx, store, exeDir, paths, excluded, dryRun)
	if err != nil {
		return res, err
	}
	est, eErr := syncEnrichmentWorkbooks(ctx, store, exeDir, eplanPath, sapPath, dryRun)
	res.Errors = append(res.Errors, est.Errors...)
	res.EnrichEplanRows, res.EnrichSAPRows, res.EnrichMerged = est.EplanRows, est.SAPRows, est.Merged
	if eErr != nil {
		res.Errors = append(res.Errors, "同步 EPLAN/SAP 增强库失败: "+eErr.Error())
	} else if est.EplanRows > 0 || est.SAPRows > 0 {
		note := fmt.Sprintf(" EPLAN/SAP 增强库：EPLAN %s 条、SAP %s 条，合并覆盖 %s 件物料。",
			formatInt(est.EplanRows), formatInt(est.SAPRows), formatInt(est.Merged))
		if res.FilesScanned == 0 {
			res.SummaryMessage = "已同步 EPLAN/SAP 增强库：" + strings.TrimSpace(note)
		} else {
			res.SummaryMessage += note
		}
	}
	if store != nil {
		store.ShrinkMemory(ctx)
	}
	return res, nil
}

func (a *app) runAutoSync() {
	if a.store == nil || a.cfg.AutoSyncMinutes <= 0 {
		return
	}
	a.autoSync.mu.Lock()
	if a.autoSync.jobRunning {
		a.autoSync.mu.Unlock()
		return
	}
	a.autoSync.jobRunning = true
	a.autoSync.mu.Unlock()
	store, exeDir, paths, excl := a.store, a.exeDir, slices.Clone(a.cfg.MasterlistPaths), slices.Clone(a.cfg.ExcludedWorkbooks)
	epPath, sapPath, newPartsDir := a.cfg.EplanExcelPath, a.cfg.SAPExcelPath, a.cfg.PDFNewPartsPath
	go func() {
		res, err := syncAllSources(context.Background(), store, exeDir, paths, excl, epPath, sapPath, false)
		var pdfRep *PDFSyncReport
		if err == nil && len(res.NewBHSNumbers) > 0 && a.pdfScanner != nil && strings.TrimSpace(newPartsDir) != "" {
			if r, pErr := a.pdfScanner.SyncNewPartsDir(newPartsDir, res.NewBHSNumbers); r != nil {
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
			a.autoSync.mu.Lock()
			a.autoSync.jobRunning = false
			a.autoSync.mu.Unlock()
			if pdfRep != nil {
				a.pdfVerSig.Set(a.pdfVerSig.Peek() + 1)
				if len(pdfRep.Added) > 0 || len(pdfRep.Updated) > 0 {
					a.pdfSyncReportSig.Set(pdfRep)
				}
				if a.fileListOpenSig.Peek() {
					a.refreshFileListDisplay()
				}
			}
			if err == nil && (res.NewPartsAdded > 0 || res.UpdatedParts > 0 || res.ExcludedPruned > 0 || res.EnrichEplanRows > 0 || res.EnrichSAPRows > 0) {
				_ = a.reload(0)
			}
		})
	}()
}
