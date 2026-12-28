package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

type Part struct {
	ID            int64
	BHSNo         string
	DescriptionCN string
	DescriptionEN string
	Spec          string
	Manufacturer  string
	OrderNo       string
	Category      string
	Subcategory   string
	Unit          string
	Dispo         string
	Cert          string
	Machine       string
	ImportFlag    string
	Remark        string
	Datasheet     string
	Price         string
	SpareLevel    string
	ActiveFlag    string
	SLOB          string
	SafetyStock   string
	ProtocolStock string
	Stock         string
	MOQ           string
	Delivery      string
	AlternateNo   string
	RelatedPart   string
	CNPartNo      string
	DonganPartNo  string
	SPartNo       string
	Status        string
	Origin        string
	SearchText    string
	ExtraJSON     string
	SourceFile    string
	SourceSheet   string
	SourceRow     int64
	Discontinued  bool
	CreatedAt     string
	UpdatedAt     string
	Duplicate     int
	Enrich        *PartEnrichment
}

func normalizeAlnum(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r >= 0x80 {
			if r != ' ' && r != '\t' && r != '\n' && r != '\r' && r != '-' && r != '_' && r != '/' && r != '.' && r != ',' {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func (p *Part) prepare() {}

func (p *Part) Name() string {
	if p.DescriptionCN != "" {
		return p.DescriptionCN
	}
	if p.DescriptionEN != "" {
		return p.DescriptionEN
	}
	return "未命名元件"
}

func (p *Part) SecondaryName() string {
	cn, en := strings.TrimSpace(p.DescriptionCN), strings.TrimSpace(p.DescriptionEN)
	if cn == "" || en == "" || strings.EqualFold(cn, en) {
		return ""
	}
	if hasCJK(cn) {
		return en
	}
	return cn
}

func (p *Part) SourceLabel() string {
	if p.SourceFile == "" {
		return "手动维护"
	}
	label := valueOr(p.SourceSheet, valueOr(p.Subcategory, "未记录"))
	if p.Origin == "manual" {
		label += " · 手动"
	}
	return label
}

type SheetInfo struct {
	Name  string
	Count int
}

type WorkbookInfo struct {
	Category, SourceFile string
	Count                int
	Sheets               []SheetInfo
}

type Summary struct {
	Total, BHSCodes, Active, Inactive, Historical, Categories, Manufacturers, Duplicates int
	ImportDate                                                                           string
	Files, Sheets                                                                        int
}

type Store struct {
	db         *sqlite.DB
	lastEnrich map[string]*PartEnrichment
}

func (s *Store) Enrichments() map[string]*PartEnrichment {
	if s == nil {
		return nil
	}
	return s.lastEnrich
}

func (s *Store) TakeEnrichments() map[string]*PartEnrichment {
	if s == nil {
		return nil
	}
	m := s.lastEnrich
	s.lastEnrich = nil
	return m
}

func (s *Store) ShrinkMemory(ctx context.Context) {
	if s != nil && s.db != nil {
		_, _ = s.db.Execute(ctx, "PRAGMA shrink_memory")
	}
}

func OpenStore(ctx context.Context, path string) (*Store, error) {
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL", "PRAGMA synchronous=NORMAL",
		"PRAGMA temp_store=FILE", "PRAGMA cache_size=-512", "PRAGMA mmap_size=0",
	} {
		_, _ = db.Execute(ctx, pragma)
	}
	_ = ensureEnrichmentTable(ctx, db)
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) LoadAll(ctx context.Context) ([]*Part, []WorkbookInfo, Summary, error) {
	intern := newStringInterner(512)
	// Load only enrichments matching Masterlist parts at startup; extended-only EPLAN/SAP
	// records stay in SQLite and load lazily on demand (saves ~12 MB live Go heap at startup).
	enrichMap, _ := s.loadMatchedEnrichmentsInterned(ctx, intern)
	s.lastEnrich = enrichMap

	var parts []*Part
	byBHS := make(map[string]int, 4096)
	type sk struct{ file, sheet string }
	sheetCounts := make(map[sk]int, 64)

	const pageSize = 1000
	var lastID int64 = -1
	for {
		rows, err := s.db.Query(ctx,
			`SELECT id,bhs_no,description_cn,description_en,spec,manufacturer,order_no,category,subcategory,unit,dispo,cert,machine,import_flag,remark,datasheet,price,spare_level,active_flag,slob,safety_stock,protocol_stock,stock,moq,delivery,alternate_no,related_part,cn_part_no,dongan_part_no,s_part_no,status,origin,search_text,extra_json,source_file,source_sheet,source_row,created_at,updated_at FROM parts WHERE id > ? ORDER BY id LIMIT ?`,
			lastID, pageSize)
		if err != nil {
			return nil, nil, Summary{}, err
		}
		if len(rows.Values) == 0 {
			break
		}
		if parts == nil {
			parts = make([]*Part, 0, len(rows.Values))
		}
		for _, v := range rows.Values {
			id := asInt(v, 0)
			lastID = id
			extraJSON := asStr(v, 33)
			p := &Part{
				ID: id, BHSNo: cloneStr(asStr(v, 1)), DescriptionCN: cloneStr(asStr(v, 2)), DescriptionEN: cloneStr(asStr(v, 3)),
				Spec: cloneStr(asStr(v, 4)), Manufacturer: intern.Intern(asStr(v, 5)), OrderNo: cloneStr(asStr(v, 6)),
				Category: intern.Intern(asStr(v, 7)), Subcategory: intern.Intern(asStr(v, 8)), Unit: intern.Intern(asStr(v, 9)),
				Dispo: intern.Intern(asStr(v, 10)), Cert: intern.Intern(asStr(v, 11)), Machine: intern.Intern(asStr(v, 12)),
				ImportFlag: intern.Intern(asStr(v, 13)), Remark: cloneStr(asStr(v, 14)), Datasheet: cloneStr(asStr(v, 15)),
				Price: cloneStr(asStr(v, 16)), SpareLevel: intern.Intern(asStr(v, 17)), ActiveFlag: intern.Intern(asStr(v, 18)),
				SLOB: intern.Intern(asStr(v, 19)), SafetyStock: intern.Intern(asStr(v, 20)), ProtocolStock: intern.Intern(asStr(v, 21)),
				Stock: intern.Intern(asStr(v, 22)), MOQ: intern.Intern(asStr(v, 23)), Delivery: intern.Intern(asStr(v, 24)),
				AlternateNo: cloneStr(asStr(v, 25)), RelatedPart: cloneStr(asStr(v, 26)), CNPartNo: cloneStr(asStr(v, 27)),
				DonganPartNo: cloneStr(asStr(v, 28)), SPartNo: cloneStr(asStr(v, 29)), Status: intern.Intern(asStr(v, 30)),
				Origin: intern.Intern(asStr(v, 31)), SearchText: cloneStr(asStr(v, 32)),
				SourceFile: intern.Intern(asStr(v, 34)), SourceSheet: intern.Intern(asStr(v, 35)),
				SourceRow: asInt(v, 36), CreatedAt: intern.Intern(asStr(v, 37)), UpdatedAt: intern.Intern(asStr(v, 38)),
			}
			p.Discontinued = strings.Contains(extraJSON, `"discontinued":true`)
			if rawMfr := strings.TrimSpace(p.Manufacturer); rawMfr != "" {
				if norm := normalizeBrand(rawMfr); norm != "" && norm != rawMfr {
					if p.SearchText == "" {
						p.SearchText = partSearchText(p)
					} else if !foldContains(p.SearchText, strings.ToLower(rawMfr)) {
						p.SearchText += " " + strings.ToLower(rawMfr)
					}
					p.Manufacturer = intern.Intern(norm)
					if !foldContains(p.SearchText, strings.ToLower(norm)) {
						p.SearchText += " " + strings.ToLower(norm)
					}
				}
			}
			if e := enrichMap[p.BHSNo]; e != nil {
				applyEnrichment(p, e)
				p.Manufacturer = intern.Intern(p.Manufacturer)
				p.SpareLevel = intern.Intern(p.SpareLevel)
			}
			parts = append(parts, p)
			if p.BHSNo != "" {
				byBHS[p.BHSNo]++
			}
			if p.SourceFile != "" {
				sheetCounts[sk{p.SourceFile, p.SourceSheet}]++
			}
		}
		if len(rows.Values) < pageSize {
			break
		}
	}
	for _, p := range parts {
		p.Duplicate = byBHS[p.BHSNo]
	}

	ssRows, err := s.db.Query(ctx, `SELECT category,source_file,source_sheet FROM source_sheets ORDER BY category COLLATE NOCASE,source_sheet COLLATE NOCASE`)
	if err != nil {
		return nil, nil, Summary{}, err
	}
	byFile := make(map[string]*WorkbookInfo, 32)
	order := make([]string, 0, 32)
	for _, v := range ssRows.Values {
		cat, file, sheet := intern.Intern(asStr(v, 0)), intern.Intern(asStr(v, 1)), intern.Intern(asStr(v, 2))
		wb := byFile[file]
		if wb == nil {
			wb = &WorkbookInfo{Category: cat, SourceFile: file}
			byFile[file] = wb
			order = append(order, file)
		}
		cnt := sheetCounts[sk{file, sheet}]
		wb.Count += cnt
		wb.Sheets = append(wb.Sheets, SheetInfo{Name: sheet, Count: cnt})
	}
	workbooks := make([]WorkbookInfo, 0, len(order))
	for _, f := range order {
		workbooks = append(workbooks, *byFile[f])
	}
	slices.SortFunc(workbooks, func(a, b WorkbookInfo) int {
		return compareFold(a.Category, b.Category)
	})

	metaRows, err := s.db.Query(ctx, "SELECT key,value FROM meta")
	if err != nil {
		return nil, nil, Summary{}, err
	}
	meta := make(map[string]string, len(metaRows.Values))
	for _, v := range metaRows.Values {
		meta[asStr(v, 0)] = asStr(v, 1)
	}
	s.ShrinkMemory(ctx)
	return parts, workbooks, summarize(parts, workbooks, meta), nil
}

func summarize(parts []*Part, workbooks []WorkbookInfo, meta map[string]string) Summary {
	codes, cats, mfrs, dups := map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}
	sum := Summary{Total: len(parts), ImportDate: meta["imported_at"], Files: len(workbooks)}
	for _, p := range parts {
		if p.BHSNo != "" {
			codes[p.BHSNo] = struct{}{}
			if p.Duplicate > 1 {
				dups[p.BHSNo] = struct{}{}
			}
		}
		if p.Category != "" {
			cats[p.Category] = struct{}{}
		}
		if p.Manufacturer != "" {
			mfrs[p.Manufacturer] = struct{}{}
		}
		switch p.Status {
		case "active":
			sum.Active++
		case "inactive":
			sum.Inactive++
		default:
			sum.Historical++
		}
	}
	sum.BHSCodes, sum.Categories, sum.Manufacturers, sum.Duplicates = len(codes), len(cats), len(mfrs), len(dups)
	for _, wb := range workbooks {
		sum.Sheets += len(wb.Sheets)
	}
	return sum
}

func (s *Store) SavePart(ctx context.Context, p *Part, isNew bool) (int64, error) {
	now := time.Now().Format(time.RFC3339)
	p.SearchText = partSearchText(p)
	if p.Origin == "" {
		p.Origin = "manual"
	}
	args := []any{
		p.BHSNo, p.DescriptionCN, p.DescriptionEN, p.Spec, p.Manufacturer,
		p.OrderNo, p.Category, p.Subcategory, p.Unit, p.Dispo, p.Cert,
		p.Machine, p.ImportFlag, p.Remark, p.Datasheet, p.Price,
		p.SpareLevel, p.ActiveFlag, p.SLOB, p.SafetyStock,
		p.ProtocolStock, p.Stock, p.MOQ, p.Delivery, p.AlternateNo,
		p.RelatedPart, p.CNPartNo, p.DonganPartNo, p.SPartNo,
		p.Status, p.Origin, p.SearchText, p.ExtraJSON, p.SourceFile,
		p.SourceSheet, now,
	}
	action, title := "update", "修改 "+p.BHSNo
	if isNew {
		p.CreatedAt = now
		res, err := s.db.Execute(ctx, `INSERT INTO parts (bhs_no,description_cn,description_en,spec,manufacturer,order_no,category,subcategory,unit,dispo,cert,machine,import_flag,remark,datasheet,price,spare_level,active_flag,slob,safety_stock,protocol_stock,stock,moq,delivery,alternate_no,related_part,cn_part_no,dongan_part_no,s_part_no,status,origin,search_text,extra_json,source_file,source_sheet,updated_at,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(args, now)...)
		if err != nil {
			return 0, err
		}
		p.ID = res.LastInsertID
		action, title = "create", "新增 "+p.BHSNo
	} else {
		res, err := s.db.Execute(ctx, `UPDATE parts SET bhs_no=?,description_cn=?,description_en=?,spec=?,manufacturer=?,order_no=?,category=?,subcategory=?,unit=?,dispo=?,cert=?,machine=?,import_flag=?,remark=?,datasheet=?,price=?,spare_level=?,active_flag=?,slob=?,safety_stock=?,protocol_stock=?,stock=?,moq=?,delivery=?,alternate_no=?,related_part=?,cn_part_no=?,dongan_part_no=?,s_part_no=?,status=?,origin=?,search_text=?,extra_json=?,source_file=?,source_sheet=?,updated_at=? WHERE id=?`, append(args, p.ID)...)
		if err != nil {
			return 0, err
		}
		if res.Changes == 0 {
			return 0, fmt.Errorf("记录不存在")
		}
	}
	if p.SourceFile != "" {
		_, _ = s.db.Execute(ctx, `DELETE FROM meta WHERE key = ?`, "wb_fp:"+normalizeSourceStem(p.SourceFile))
	}
	_, _ = s.db.Execute(ctx, `INSERT INTO activity (part_id,action,title,detail,operator,created_at) VALUES (?,?,?,?,?,?)`, p.ID, action, title, "MyGo 原生界面操作", "Demo 维护员", now)
	return p.ID, nil
}

func asStr(v []any, i int) string {
	if i >= len(v) || v[i] == nil {
		return ""
	}
	if s, ok := v[i].(string); ok {
		return s
	}
	return fmt.Sprint(v[i])
}

func asInt(v []any, i int) int64 {
	if i >= len(v) || v[i] == nil {
		return 0
	}
	switch x := v[i].(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return 0
}

func partSearchText(p *Part) string {
	return strings.ToLower(strings.Join([]string{
		p.BHSNo, p.DescriptionCN, p.DescriptionEN, p.Spec, p.Manufacturer, p.OrderNo,
		p.Category, p.Subcategory, p.Unit, p.Dispo, p.Cert, p.Machine, p.Remark,
		p.AlternateNo, p.RelatedPart, p.CNPartNo, p.DonganPartNo, p.SPartNo,
	}, " "))
}

func enrichmentSearchText(e *PartEnrichment) string {
	if e == nil {
		return ""
	}
	headingAlt := globalHeadingDict.Counterpart(e.EplanDesc1)
	return strings.ToLower(strings.Join([]string{
		e.EplanGroup, e.EplanMfr, normalizeBrand(e.EplanMfr), e.EplanType, e.EplanOrder,
		e.EplanDesc1, headingAlt, e.EplanDesc2, e.EplanDesc3, e.EplanTech,
		e.SAPDesc, e.SAPOldNo, e.ValidFollowUp(), e.SAPStatus, e.SAPDims, e.SAPMfr, normalizeBrand(e.SAPMfr),
	}, " "))
}
