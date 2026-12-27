package bomdiff

import (
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shakinm/xlsReader/xls"
	"github.com/xuri/excelize/v2"
)

type sapColumns struct {
	level        int
	component    int
	description  int
	itemCategory int
	size         int
	qty          int
	uom          int
	itemNo       int
}

type vcColumns struct {
	position    int
	material    int
	description int
	qty         int
}

var (
	reLeadDots = regexp.MustCompile(`^[.．。]+`)
	reDigits   = regexp.MustCompile(`\d+`)
	rePureDig  = regexp.MustCompile(`^\d+$`)
	reGrpCode  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*`)
	reMatCode  = regexp.MustCompile(`^\d{5,}$`)
	reMatToks  = regexp.MustCompile(`\d{5,}`)
)

func normText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " "))
}

func headerKey(s string) string {
	s = strings.ToLower(normText(s))
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}

func cellAt(row []string, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return normText(row[col])
}

func parseExcelNumber(raw string) float64 {
	s := normText(raw)
	if s == "" {
		return 0
	}
	s = strings.NewReplacer("%", "", " ", "", "'", "").Replace(s)
	if s == "" {
		return 0
	}
	comma := strings.LastIndex(s, ",")
	dot := strings.LastIndex(s, ".")
	if comma >= 0 && dot >= 0 {
		if comma > dot {
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
	} else if comma >= 0 {
		parts := strings.Split(s, ",")
		if len(parts) == 2 && len(parts[1]) > 0 && len(parts[1]) <= 3 {
			s = parts[0] + "." + parts[1]
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func parseLevel(raw string) int {
	s := normText(raw)
	if s == "" {
		return 0
	}
	if m := reLeadDots.FindString(s); m != "" {
		return len([]rune(m))
	}
	if m := reDigits.FindString(s); m != "" {
		v, _ := strconv.Atoi(m)
		if v > 0 {
			return v
		}
	}
	return 0
}

func normalizeNumericID(raw string) string {
	s := normText(raw)
	if s == "" || !rePureDig.MatchString(s) {
		return s
	}
	trimmed := strings.TrimLeft(s, "0")
	if trimmed == "" {
		return "0"
	}
	return trimmed
}

func normalizeSAPItemNo(raw string) string {
	s := normText(raw)
	if s == "" {
		return ""
	}
	if rePureDig.MatchString(s) && len(s) < 4 {
		return strings.Repeat("0", 4-len(s)) + s
	}
	return s
}

func findSAPColumns(headerRow []string) (sapColumns, bool) {
	keys := make([]string, len(headerRow))
	for i, c := range headerRow {
		keys[i] = headerKey(c)
	}
	findFirst := func(pred func(string) bool) int {
		for i, k := range keys {
			if k != "" && pred(k) {
				return i
			}
		}
		return -1
	}

	comp := findFirst(func(v string) bool { return strings.Contains(v, "component number") || v == "component" || v == "组件" || v == "物料号" })
	qty := findFirst(func(v string) bool {
		return strings.Contains(v, "comp. qty") || strings.Contains(v, "component qty") || v == "qty" || v == "quantity" || v == "数量"
	})
	if comp < 0 || qty < 0 {
		return sapColumns{}, false
	}

	cols := sapColumns{
		level:        findFirst(func(v string) bool { return strings.Contains(v, "explosion level") || v == "level" || v == "层级" }),
		component:    comp,
		description:  findFirst(func(v string) bool { return strings.Contains(v, "object description") || strings.Contains(v, "material description") || v == "description" || v == "描述" }),
		itemCategory: findFirst(func(v string) bool { return strings.Contains(v, "item category") || v == "category" }),
		size:         findFirst(func(v string) bool { return strings.Contains(v, "size/dimensions") || v == "size" || v == "规格" }),
		qty:          qty,
		uom:          findFirst(func(v string) bool { return strings.Contains(v, "component uom") || v == "uom" || strings.HasSuffix(v, " uom") || v == "单位" }),
		itemNo:       findFirst(func(v string) bool { return strings.Contains(v, "item number") || v == "项目号" }),
	}
	if cols.level < 0 {
		cols.level = 0
	}
	if cols.description < 0 {
		cols.description = 2
	}
	if cols.itemCategory < 0 {
		cols.itemCategory = 3
	}
	if cols.size < 0 {
		cols.size = 4
	}
	if cols.uom < 0 {
		cols.uom = 6
	}
	if cols.itemNo < 0 {
		cols.itemNo = 8
	}
	return cols, true
}

func readWorkbookSheets(path string) (sheetNames []string, sheetRows map[string][][]string, hiddenRows map[string]map[int]bool, activeSheet string, err error) {
	ext := strings.ToLower(filepath.Ext(path))
	sheetRows = make(map[string][][]string)
	hiddenRows = make(map[string]map[int]bool)

	if ext == ".xls" {
		wb, openErr := xls.OpenFile(path)
		if openErr != nil {
			return nil, nil, nil, "", openErr
		}
		for i := 0; i < wb.GetNumberSheets(); i++ {
			sh, shErr := wb.GetSheet(i)
			if shErr != nil || sh == nil {
				continue
			}
			name := sh.GetName()
			sheetNames = append(sheetNames, name)
			var rows [][]string
			for r := 0; r <= sh.GetNumberRows(); r++ {
				rowObj, rowErr := sh.GetRow(r)
				if rowErr != nil || rowObj == nil {
					rows = append(rows, nil)
					continue
				}
				cols := rowObj.GetCols()
				line := make([]string, len(cols))
				for c, cell := range cols {
					if cell != nil {
						line[c] = normText(cell.GetString())
					}
				}
				rows = append(rows, line)
			}
			sheetRows[name] = rows
		}
		return sheetNames, sheetRows, hiddenRows, "", nil
	}

	f, openErr := excelize.OpenFile(path)
	if openErr != nil {
		return nil, nil, nil, "", openErr
	}
	defer f.Close()

	sheetNames = f.GetSheetList()
	if idx := f.GetActiveSheetIndex(); idx >= 0 && idx < len(sheetNames) {
		activeSheet = sheetNames[idx]
	}
	for _, name := range sheetNames {
		rows, rErr := f.GetRows(name)
		if rErr != nil {
			continue
		}
		sheetRows[name] = rows
		hid := make(map[int]bool)
		for i := range rows {
			vis, vErr := f.GetRowVisible(name, i+1)
			if vErr == nil && !vis {
				hid[i] = true
			}
		}
		if len(hid) > 0 {
			hiddenRows[name] = hid
		}
	}
	return sheetNames, sheetRows, hiddenRows, activeSheet, nil
}

// ParseSAPBomFile parses an SAP CS12 exploded BOM workbook (.xlsx / .xlsm / .xls).
func ParseSAPBomFile(path string) (RawBomDataset, error) {
	sheetNames, sheetRows, _, _, err := readWorkbookSheets(path)
	if err != nil {
		return RawBomDataset{}, fmt.Errorf("打开 BOM 文件失败: %w", err)
	}
	return parseSAPBomFromSheets(filepath.Base(path), path, sheetNames, sheetRows)
}

func parseSAPBomFromSheets(fileName, filePath string, sheetNames []string, sheetRows map[string][][]string) (RawBomDataset, error) {
	// Prioritize "Data" sheet like SAP exports
	ordered := make([]string, 0, len(sheetNames))
	for _, n := range sheetNames {
		if strings.EqualFold(n, "Data") {
			ordered = append(ordered, n)
		}
	}
	for _, n := range sheetNames {
		if !strings.EqualFold(n, "Data") {
			ordered = append(ordered, n)
		}
	}

	bestSheet := ""
	bestHeader := -1
	bestDataRows := -1
	var bestCols sapColumns
	var bestRows [][]string

	for _, name := range ordered {
		rows := sheetRows[name]
		limit := min(len(rows), 50)
		for rIdx := 0; rIdx < limit; rIdx++ {
			cols, ok := findSAPColumns(rows[rIdx])
			if !ok {
				continue
			}
			cnt := 0
			for i := rIdx + 1; i < len(rows); i++ {
				if cellAt(rows[i], cols.component) != "" && parseLevel(cellAt(rows[i], cols.level)) > 0 {
					cnt++
				}
			}
			if cnt > bestDataRows {
				bestDataRows = cnt
				bestSheet = name
				bestHeader = rIdx
				bestCols = cols
				bestRows = rows
			}
			break
		}
	}
	if bestSheet == "" || bestDataRows <= 0 {
		return RawBomDataset{}, errors.New("未在工作簿中识别到 SAP CS12 展开 BOM 表头与数据行")
	}

	findMeta := func(pred func(string) bool, fallbackRow int) string {
		for r := 0; r < bestHeader && r < len(bestRows); r++ {
			lbl := headerKey(cellAt(bestRows[r], 0))
			if lbl != "" && pred(lbl) {
				return cellAt(bestRows[r], 1)
			}
		}
		if fallbackRow < len(bestRows) {
			return cellAt(bestRows[fallbackRow], 1)
		}
		return ""
	}

	orderRaw := findMeta(func(l string) bool { return strings.Contains(l, "sales order") || strings.Contains(l, "订单") }, 0)
	plantInfo := findMeta(func(l string) bool { return strings.Contains(l, "plant") || strings.Contains(l, "usage") }, 1)
	machineDesc := findMeta(func(l string) bool { return l == "description" || strings.Contains(l, "machine") }, 2)
	baseQty := findMeta(func(l string) bool { return strings.Contains(l, "base qty") || strings.Contains(l, "base quantity") }, 4)

	orderNo, itemNo := splitOrderItem(orderRaw)
	meta := BomMeta{
		FileName:     fileName,
		FilePath:     filePath,
		OrderItemRaw: orderRaw,
		OrderNo:      orderNo,
		ItemNo:       itemNo,
		PlantInfo:    plantInfo,
		MachineDesc:  machineDesc,
		BaseQty:      baseQty,
	}

	rows := make([]RawBomRow, 0, bestDataRows)
	for i := bestHeader + 1; i < len(bestRows); i++ {
		r := bestRows[i]
		comp := cellAt(r, bestCols.component)
		if comp == "" {
			continue
		}
		lvl := parseLevel(cellAt(r, bestCols.level))
		if lvl <= 0 {
			continue
		}
		rows = append(rows, RawBomRow{
			RowIndex:     i + 1,
			Level:        lvl,
			Component:    comp,
			Description:  cellAt(r, bestCols.description),
			ItemCategory: cellAt(r, bestCols.itemCategory),
			Size:         cellAt(r, bestCols.size),
			Qty:          parseExcelNumber(cellAt(r, bestCols.qty)),
			UoM:          cellAt(r, bestCols.uom),
			SAPItemNo:    normalizeSAPItemNo(cellAt(r, bestCols.itemNo)),
		})
	}
	if len(rows) == 0 {
		return RawBomDataset{}, fmt.Errorf("工作表 %q 中没有有效的 BOM 展开行", bestSheet)
	}
	return RawBomDataset{Meta: meta, Rows: rows}, nil
}

func splitOrderItem(raw string) (orderNo, itemNo string) {
	parts := strings.Split(raw, "/")
	if len(parts) < 2 {
		return normalizeNumericID(raw), ""
	}
	return normalizeNumericID(parts[0]), normalizeNumericID(strings.Join(parts[1:], "/"))
}

// ParseVCChecklistFile parses a VC checklist workbook (respecting Excel hidden/filtered rows via GetRowVisible
// and extracting bottom 1:1 substitute rules).
func ParseVCChecklistFile(path string) (*VcChecklistData, error) {
	sheetNames, sheetRows, hiddenRows, activeSheet, err := readWorkbookSheets(path)
	if err != nil {
		return nil, fmt.Errorf("打开 VC 选配表失败: %w", err)
	}
	return parseVCFromSheets(filepath.Base(path), path, sheetNames, sheetRows, hiddenRows, activeSheet)
}

func findVCColumns(rows [][]string, headerIdx int) (vcColumns, bool) {
	if headerIdx >= len(rows) {
		return vcColumns{}, false
	}
	keys := make([]string, len(rows[headerIdx]))
	for i, c := range rows[headerIdx] {
		keys[i] = headerKey(c)
	}
	pos := slices.Index(keys, "position")
	desc := slices.IndexFunc(keys, func(v string) bool { return v == "designation" || v == "description" })
	qty := slices.IndexFunc(keys, func(v string) bool { return v == "quantity" || v == "qty" })
	if pos < 0 || desc < 0 || qty < 0 {
		return vcColumns{}, false
	}
	mat := slices.Index(keys, "material")
	if mat < 0 && headerIdx+1 < len(rows) {
		for i, c := range rows[headerIdx+1] {
			if headerKey(c) == "material" {
				mat = i
				break
			}
		}
	}
	if mat < 0 {
		mat = 2
	}
	return vcColumns{position: pos, material: mat, description: desc, qty: qty}, true
}

func parseVCFromSheets(fileName, filePath string, sheetNames []string, sheetRows map[string][][]string, hiddenRows map[string]map[int]bool, activeSheet string) (*VcChecklistData, error) {
	type cand struct {
		sheetName string
		items     []VcItem
		subs      []SubstituteRule
		hiddenCnt int
		score     int
		isActive  bool
	}
	var cands []cand

	for _, name := range sheetNames {
		rows := sheetRows[name]
		limit := min(len(rows), 15)
		hdrIdx := -1
		var cols vcColumns
		for r := 0; r < limit; r++ {
			if c, ok := findVCColumns(rows, r); ok {
				hdrIdx = r
				cols = c
				break
			}
		}
		if hdrIdx < 0 {
			continue
		}

		hid := hiddenRows[name]
		var items []VcItem
		curGroup := ""
		hiddenCnt := 0
		for i := hdrIdx + 1; i < len(rows); i++ {
			r := rows[i]
			matKey := headerKey(cellAt(r, cols.material))
			descVal := cellAt(r, cols.description)
			posVal := cellAt(r, cols.position)
			if (matKey == "material" || matKey == "") && descVal != "" && posVal == "" {
				if m := reGrpCode.FindString(descVal); m != "" {
					curGroup = m
				}
				continue
			}
			sNum := cellAt(r, cols.material)
			if !reMatCode.MatchString(sNum) || curGroup == "" {
				continue
			}
			if posVal == "" || cellAt(r, cols.qty) == "" {
				continue
			}
			isSel := !hid[i]
			if !isSel {
				hiddenCnt++
			}
			items = append(items, VcItem{
				RowIndex:    i + 1,
				L2Group:     curGroup,
				Position:    posVal,
				SNumber:     sNum,
				Description: descVal,
				Qty:         parseExcelNumber(cellAt(r, cols.qty)),
				Selected:    isSel,
			})
		}
		if len(items) == 0 {
			continue
		}
		subs := parseVCSubstitutes(rows, hdrIdx, cols)
		sc := len(subs)*1000 + len(items)
		if hiddenCnt > 0 {
			sc += 500
		}
		cands = append(cands, cand{
			sheetName: name,
			items:     items,
			subs:      subs,
			hiddenCnt: hiddenCnt,
			score:     sc,
			isActive:  name == activeSheet,
		})
	}
	if len(cands) == 0 {
		return nil, errors.New("未在工作簿中识别到包含 Position / Designation / Quantity 列的 VC 选配表")
	}
	slices.SortFunc(cands, func(a, b cand) int {
		if a.isActive != b.isActive && (len(a.subs) > 0 || len(b.subs) > 0) {
			if a.isActive {
				return -1
			}
			return 1
		}
		return b.score - a.score
	})
	best := cands[0]
	return &VcChecklistData{
		FileName:    fileName,
		FilePath:    filePath,
		SheetName:   best.sheetName,
		Items:       best.items,
		Substitutes: best.subs,
	}, nil
}

func isSubMarker(v string) bool {
	low := strings.ToLower(v)
	return strings.Contains(v, "替换") || strings.Contains(v, "替代") || strings.Contains(v, "互换") ||
		strings.Contains(low, "substitute") || strings.Contains(low, "replacement")
}

func parseVCSubstitutes(rows [][]string, hdrIdx int, cols vcColumns) []SubstituteRule {
	var rules []SubstituteRule
	inside := false
	emptyRun := 0
	for i := hdrIdx + 1; i < len(rows); i++ {
		r := rows[i]
		mat := cellAt(r, cols.material)
		desc := cellAt(r, cols.description)
		explicit := cellAt(r, cols.qty)
		marker := mat
		if marker == "" {
			marker = desc
		}
		if !inside && isSubMarker(marker) {
			inside = true
			emptyRun = 0
			continue
		}
		if !inside {
			continue
		}
		if mat == "" && desc == "" {
			emptyRun++
			if emptyRun >= 3 {
				break
			}
			continue
		}
		emptyRun = 0
		if !reMatCode.MatchString(mat) {
			continue
		}
		target := ""
		for _, tok := range reMatToks.FindAllString(explicit, -1) {
			if tok != mat {
				target = tok
			}
		}
		if target == "" {
			for _, tok := range reMatToks.FindAllString(desc, -1) {
				if tok != mat {
					target = tok
				}
			}
		}
		if target == "" || target == mat {
			continue
		}
		rules = append(rules, SubstituteRule{
			FromMaterial: mat,
			ToMaterial:   target,
			Note:         desc,
			Source:       "vc",
			Enabled:      true,
		})
	}
	return rules
}

// DetectExcelKind inspects an Excel workbook and returns "sap_bom" or "vc_checklist"
// so drag-and-drop can automatically route dropped files without asking the user.
func DetectExcelKind(path string) string {
	sheetNames, sheetRows, _, _, err := readWorkbookSheets(path)
	if err != nil {
		return ""
	}
	for _, name := range sheetNames {
		rows := sheetRows[name]
		limit := min(len(rows), 40)
		for r := 0; r < limit; r++ {
			if _, ok := findSAPColumns(rows[r]); ok {
				return "sap_bom"
			}
		}
	}
	for _, name := range sheetNames {
		rows := sheetRows[name]
		limit := min(len(rows), 15)
		for r := 0; r < limit; r++ {
			if _, ok := findVCColumns(rows, r); ok {
				return "vc_checklist"
			}
		}
	}
	return ""
}

// ExportReportOptions bundles all results to write into a formatted multi-sheet Excel report.
type ExportReportOptions struct {
	Comparison   *ComparisonResult
	Reallocation *ReallocationResult
	Health       *HealthReport
	Suspects     []SuspectPair
	Reviews      map[string]ReviewDecision
	Catalog      CatalogLookup
}

// ExportReportXLSX generates a rich multi-sheet Excel report with frozen headers, auto-filters,
// column widths, review dispositions, VC reallocation tree, shortages/surplus, group matrix & health risks.
func ExportReportXLSX(path string, opt ExportReportOptions) error {
	if opt.Comparison == nil {
		return errors.New("没有可导出的对比结果")
	}
	f := excelize.NewFile()
	defer f.Close()

	hdrStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF", Size: 10.5},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#1E293B"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})

	writeSheet := func(name string, rows [][]any, widths []float64, firstSheet bool) error {
		if firstSheet {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				return err
			}
		} else {
			if _, err := f.NewSheet(name); err != nil {
				return err
			}
		}
		for rIdx, row := range rows {
			cell, _ := excelize.CoordinatesToCellName(1, rIdx+1)
			if err := f.SetSheetRow(name, cell, &row); err != nil {
				return err
			}
		}
		for cIdx, w := range widths {
			colName, _ := excelize.ColumnNumberToName(cIdx + 1)
			_ = f.SetColWidth(name, colName, colName, w)
		}
		if len(rows) > 0 && len(widths) > 0 {
			endCol, _ := excelize.ColumnNumberToName(len(widths))
			_ = f.SetCellStyle(name, "A1", endCol+"1", hdrStyle)
			_ = f.SetRowHeight(name, 1, 22)
			if len(rows) > 1 {
				_ = f.AutoFilter(name, fmt.Sprintf("A1:%s%d", endCol, len(rows)), nil)
				_ = f.SetPanes(name, &excelize.Panes{
					Freeze:      true,
					YSplit:      1,
					TopLeftCell: "A2",
					ActivePane:  "bottomLeft",
				})
			}
		}
		return nil
	}

	comp := opt.Comparison
	// 1. Summary
	sumRows := [][]any{
		{"指标 / 字段", "BOM A", "BOM B"},
		{"文件名", comp.MetaA.FileName, comp.MetaB.FileName},
		{"订单号 / 行号", comp.MetaA.OrderNo + "/" + comp.MetaA.ItemNo, comp.MetaB.OrderNo + "/" + comp.MetaB.ItemNo},
		{"机型识别", MachineDisplayName(comp.MetaA.MachineType), MachineDisplayName(comp.MetaB.MachineType)},
		{"机器描述", comp.MetaA.MachineDesc, comp.MetaB.MachineDesc},
		{"BOM 风格", string(comp.SourceStyleA), string(comp.SourceStyleB)},
		{"对比范围 / 套件策略", string(comp.Options.Scope), string(comp.Options.KitHandling)},
		{"唯一物料数", comp.Summary.TotalUnique, ""},
		{"完全一致 / 跨组一致 / 线缆微差", comp.Summary.MatchCount, fmt.Sprintf("跨组 %d · 线缆微差 %d", comp.Summary.MovedCount, comp.Summary.CableMinorCount)},
		{"数量差异 / 仅 A / 仅 B", comp.Summary.QtyDiffCount, fmt.Sprintf("仅A %d · 仅B %d", comp.Summary.OnlyACount, comp.Summary.OnlyBCount)},
		{"核心器件冲突", comp.Summary.CoreDiffCount, ""},
		{"综合匹配率 (%)", comp.Summary.MatchRate, ""},
	}
	if opt.Reallocation != nil {
		rs := opt.Reallocation.Summary
		sumRows = append(sumRows,
			[]any{"VC 核销率 (%)", rs.FulfillmentRate, fmt.Sprintf("同组 %d · 同位置族 %d · 跨柜 %d", rs.SameGroupFullCount, rs.SameFamilyFullCount, rs.CrossGroupFullCount)},
			[]any{"模板短缺行 / 对侧盈余行", rs.ShortageRowCount, rs.SurplusItemCount},
		)
	}
	if opt.Health != nil && opt.Health.CatalogLoaded {
		sumRows = append(sumRows,
			[]any{"BOM 估算造价 (CNY)", opt.Health.TotalCostA, opt.Health.TotalCostB},
			[]any{"造价差 (B - A, CNY)", opt.Health.CostDelta, fmt.Sprintf("SAP 停产/冻结风险 %d 项", len(opt.Health.RiskyParts))},
		)
	}
	if err := writeSheet("Summary", sumRows, []float64{28, 36, 36}, true); err != nil {
		return err
	}

	// 2. Action Checklist (Diffs + Review status)
	actRows := [][]any{
		{"审阅结论", "审阅备注", "差异状态", "器件分级", "影响分", "物料号", "描述", "品牌", "型号/规格", "SAP 状态", "单价(CNY)", "单位", "数量 A", "数量 B", "差额(B-A)", "造价差(CNY)", "2层级组 A", "2层级组 B", "替代规则"},
	}
	for _, r := range comp.Rows {
		if r.Status == StatusMatch {
			continue
		}
		var cp CatalogPart
		if opt.Catalog != nil {
			cp, _ = opt.Catalog.Lookup(r.Component)
		}
		rev := opt.Reviews[r.Component]
		actRows = append(actRows, []any{
			reviewLabelZh(rev.Status), rev.Note, diffStatusLabelZh(r.Status), categoryLabelZh(r.Category),
			r.ImpactScore, r.Component, r.Description, cp.Manufacturer, firstNonEmpty(cp.Spec, r.Size),
			cp.SAPStatus, zeroBlank(r.UnitPrice), r.UoM, r.QtyA, r.QtyB, r.Delta, zeroBlank(r.CostDelta),
			formatGroupMap(r.GroupsA), formatGroupMap(r.GroupsB), r.SubstituteApplied,
		})
	}
	if err := writeSheet("Action Checklist", actRows, []float64{13, 22, 12, 10, 9, 15, 36, 15, 22, 10, 12, 7, 10, 10, 10, 13, 24, 24, 22}, false); err != nil {
		return err
	}

	// 3. VC Reallocated Tree + Shortages & Surplus
	if opt.Reallocation != nil {
		treeRows := [][]any{
			{"2层级组", "位置", "层级", "物料/S号", "描述", "品牌", "型号", "单位", "基准数量", "核销数量", "差额", "核销状态", "来源追溯", "基准行号"},
		}
		shortRows := [][]any{
			{"类型", "2层级组", "物料号", "描述", "分级", "单位", "基准/原数量", "已核销/盈余", "差额", "来源套件", "行号"},
		}
		var walkTree func(*ReallocatedNode, string, string)
		walkTree = func(n *ReallocatedNode, l2, loc string) {
			isEval := n.ReallocStatus != ReallocGroupParent && n.ReallocStatus != ReallocBundledChild
			var cp CatalogPart
			if opt.Catalog != nil {
				cp, _ = opt.Catalog.Lookup(n.CanonicalComponent)
			}
			provParts := make([]string, 0, len(n.Sources))
			for _, s := range n.Sources {
				tag := ""
				if s.IsSameFamily {
					tag = " 同区"
				} else if s.IsCrossGroup {
					tag = " 跨柜"
				}
				if s.SourceKit != "" {
					tag += " 拆自" + s.SourceKit
				}
				provParts = append(provParts, fmt.Sprintf("%s:R%d(%g%s)", s.SourceL2, s.SourceRowIndex, s.AllocatedQty, tag))
			}
			var allocVal, deltaVal any = "", ""
			if isEval {
				allocVal = n.AllocatedQty
				deltaVal = roundQty(n.AllocatedQty - n.NeedQty)
			}
			treeRows = append(treeRows, []any{
				l2, loc, fmt.Sprintf("%s%d", strings.Repeat(".", min(n.Level, 7)), n.Level),
				n.Component, n.Description, cp.Manufacturer, firstNonEmpty(cp.Spec, n.Size), n.UoM,
				n.Qty, allocVal, deltaVal, reallocStatusLabelZh(n.ReallocStatus), strings.Join(provParts, " + "), n.RowIndex,
			})
			if isEval && (n.ReallocStatus == ReallocMissing || n.ReallocStatus == ReallocPartialShortage) {
				shortRows = append(shortRows, []any{
					"模板短缺", l2, n.Component, n.Description, categoryLabelZh(n.Category), n.UoM,
					n.NeedQty, n.AllocatedQty, -n.ShortageQty, "", n.RowIndex,
				})
			}
			for _, ch := range n.Children {
				walkTree(ch, l2, loc)
			}
		}
		for _, sec := range opt.Reallocation.Sections {
			if sec.TemplateNode != nil {
				walkTree(sec.TemplateNode, sec.L2Code, sec.Location)
			}
			for _, s := range sec.SurplusItems {
				var cp CatalogPart
				if opt.Catalog != nil {
					cp, _ = opt.Catalog.Lookup(s.CanonicalComponent)
				}
				treeRows = append(treeRows, []any{
					sec.L2Code, sec.Location, "+SURPLUS", s.Component, s.Description,
					cp.Manufacturer, firstNonEmpty(cp.Spec, s.Size), s.UoM,
					0, s.SurplusQty, s.SurplusQty, "对侧盈余", fmt.Sprintf("%s:R%d(原%g)", s.L2Group, s.RowIndex, s.OriginalQty), "",
				})
				shortRows = append(shortRows, []any{
					"对侧盈余", sec.L2Code, s.Component, s.Description, categoryLabelZh(s.Category), s.UoM,
					s.OriginalQty, s.SurplusQty, s.SurplusQty, s.SourceKit, s.RowIndex,
				})
			}
		}
		if err := writeSheet("VC Reallocated Tree", treeRows, []float64{14, 12, 9, 16, 36, 15, 22, 7, 11, 11, 10, 16, 36, 10}, false); err != nil {
			return err
		}
		if err := writeSheet("Shortages & Surplus", shortRows, []float64{12, 15, 16, 38, 10, 7, 12, 12, 10, 15, 10}, false); err != nil {
			return err
		}
	}

	// 4. Group Matrix
	grpRows := [][]any{
		{"2层级组", "位置", "位置族", "说明", "A 行数", "B 行数", "A 唯一料", "B 唯一料", "完全一致", "数量差异", "仅 A", "仅 B"},
	}
	for _, g := range comp.GroupSummaries {
		grpRows = append(grpRows, []any{
			g.Code, g.Location, g.LocationFamily, g.LabelZh,
			g.LeafRowsA, g.LeafRowsB, g.UniqueA, g.UniqueB,
			g.ExactMatchCount, g.DiffCount, g.OnlyACount, g.OnlyBCount,
		})
	}
	if err := writeSheet("Group Matrix", grpRows, []float64{16, 14, 20, 20, 10, 10, 10, 10, 10, 10, 10, 10}, false); err != nil {
		return err
	}

	// 5. Health & Suspect Pairs
	healthRows := [][]any{
		{"类别", "料号 / A料号", "对侧料号 / 后继料", "描述", "品牌", "状态 / 置信度", "单价 / 数量", "说明"},
	}
	if opt.Health != nil {
		for _, r := range opt.Health.RiskyParts {
			healthRows = append(healthRows, []any{
				"SAP 风险件", r.Component, r.FollowUp, r.Description, r.Manufacturer, r.StatusLabel,
				fmt.Sprintf("A:%g / B:%g", r.QtyA, r.QtyB), fmt.Sprintf("单价 ¥%.2f", r.UnitPrice),
			})
		}
	}
	for _, sp := range opt.Suspects {
		healthRows = append(healthRows, []any{
			"疑似换号建议", sp.CompA, sp.CompB, sp.DescA + " ↔ " + sp.DescB, sp.Manufacturer,
			fmt.Sprintf("%.0f%%", sp.Score), fmt.Sprintf("A:%g / B:%g %s", sp.QtyA, sp.QtyB, sp.UoM), sp.Reason,
		})
	}
	if err := writeSheet("Health & Suspects", healthRows, []float64{14, 16, 16, 38, 15, 14, 16, 36}, false); err != nil {
		return err
	}

	return f.SaveAs(path)
}

// ExportDiffCSV writes a UTF-8 BOM CSV summary report.
func ExportDiffCSV(path string, comp *ComparisonResult) error {
	if comp == nil {
		return errors.New("没有可导出的对比结果")
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	w := csv.NewWriter(file)
	_ = w.Write([]string{"Status", "Category", "Component", "Description", "UoM", "QtyA", "QtyB", "Delta", "CostDelta", "GroupsA", "GroupsB", "Substitute"})
	for _, r := range comp.Rows {
		_ = w.Write([]string{
			string(r.Status), string(r.Category), r.Component, r.Description, r.UoM,
			strconv.FormatFloat(r.QtyA, 'f', -1, 64),
			strconv.FormatFloat(r.QtyB, 'f', -1, 64),
			strconv.FormatFloat(r.Delta, 'f', -1, 64),
			strconv.FormatFloat(r.CostDelta, 'f', 2, 64),
			formatGroupMap(r.GroupsA), formatGroupMap(r.GroupsB), r.SubstituteApplied,
		})
	}
	w.Flush()
	return w.Error()
}

func formatGroupMap(m map[string]float64) string {
	if len(m) == 0 {
		return ""
	}
	keys := mapKeysSorted(m)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s:%g", k, m[k])
	}
	return strings.Join(parts, " | ")
}

func zeroBlank(v float64) any {
	if math.Abs(v) <= eps {
		return ""
	}
	return v
}

func diffStatusLabelZh(st DiffStatus) string {
	switch st {
	case StatusMatch:
		return "完全一致"
	case StatusMoved:
		return "跨组一致"
	case StatusCableMinor:
		return "线缆微差"
	case StatusQtyDiff:
		return "数量差异"
	case StatusOnlyA:
		return "仅 BOM A"
	case StatusOnlyB:
		return "仅 BOM B"
	default:
		return string(st)
	}
}

func reallocStatusLabelZh(st ReallocStatus) string {
	switch st {
	case ReallocSameGroup:
		return "同组满额"
	case ReallocSameFamily:
		return "同区核销"
	case ReallocCrossGroup:
		return "跨柜核销"
	case ReallocCableMinor:
		return "线缆微差"
	case ReallocPartialShortage:
		return "部分短缺"
	case ReallocMissing:
		return "缺失"
	case ReallocBundledChild:
		return "套件子件"
	default:
		return "父级容器"
	}
}

func categoryLabelZh(c MaterialCategory) string {
	switch c {
	case CatCore:
		return "核心器件"
	case CatTerminal:
		return "端子接插件"
	case CatCable:
		return "线缆线槽"
	case CatConsumable:
		return "辅材标识"
	default:
		return string(c)
	}
}

func reviewLabelZh(st ReviewStatus) string {
	switch st {
	case ReviewConfirmed:
		return "已确认无误"
	case ReviewFixEplan:
		return "需改 EPLAN"
	case ReviewFixSAP:
		return "需改 SAP"
	default:
		return "待审阅"
	}
}
