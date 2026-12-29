package main

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"masterlist-native/bomdiff"
)

// bomTreeRow is one flattened visible line in the virtualized VC Reallocation Tree list.
type bomTreeRow struct {
	Key        string
	Kind       string // "section" | "node" | "surplus_hdr" | "surplus"
	Depth      int
	Expandable bool
	Expanded   bool
	L2Code     string
	Location   string
	LabelZh    string
	Component  string
	Canonical  string
	Desc       string
	UoM        string
	NeedQty    float64
	AllocQty   float64
	RowIndex   int
	Level      int
	Status     bomdiff.ReallocStatus
	Category   bomdiff.MaterialCategory
	SourceHint string
	SubNote    string
	// Section or parent summary counters
	LeafCount     int
	FullCount     int
	FamCount      int
	CrossCount    int
	ShortCount    int
	SurplusCount  int
	ExtraOnly     bool
	IsBundled     bool
	IsIntactKit   bool
	NodeRef       *bomdiff.ReallocatedNode
	SurplusRef    *bomdiff.SurplusItem
}

// bomWorkspace encapsulates all BOM comparison state, decoupled from Masterlist's core catalog.
type bomWorkspace struct {
	// Loaded datasets
	rawA     *bomdiff.RawBomDataset
	rawB     *bomdiff.RawBomDataset
	bomA     *bomdiff.ParsedBom
	bomB     *bomdiff.ParsedBom
	vcList   *bomdiff.VcChecklistData
	demoMode bool

	// Options
	scope          bomdiff.ComparisonScope
	mode           bomdiff.ComparisonMode
	kitHandling    bomdiff.KitHandling
	templateSide   string // "" auto, "A", "B"
	allowCross     bool
	enableCableTol bool
	applySAPAuto   bool
	applySubRules  bool
	onlyUnresolved bool
	hideConfirmed  bool
	statusFilter   string // "diffs" | "all" | "only_a" | "only_b" | "qty_diff" | "cable_minor" | "moved" | "match"
	catFilter      string // "all" | "core" | "terminal" | "cable" | "consumable"
	groupFilter    string // "" = all
	query          string

	// User-managed rules & review decisions
	customSubs       []bomdiff.SubstituteRule
	reviews          map[string]bomdiff.ReviewDecision
	collapsed        map[string]bool
	lastChevronPress time.Time

	// Computed results
	comparison   *bomdiff.ComparisonResult
	reallocation *bomdiff.ReallocationResult
	health       *bomdiff.HealthReport
	vcCheck      *bomdiff.VcCrossCheckSummary
	suspects     []bomdiff.SuspectPair
	sapAutoRules []bomdiff.SubstituteRule
	sapAutoLinks []bomdiff.DetectedSapLink
	diffByComp   map[string]*bomdiff.DiffRow

	// Reactive UI signals
	activeSig       *ui.Signal[bool]
	busySig         *ui.Signal[bool]
	hasDataSig      *ui.Signal[bool]
	subTabSig       *ui.Signal[int] // 0: 核销树, 1: 差异清单, 2: 体检与选配
	optPopOpenSig   *ui.Signal[bool]
	querySig        *ui.Signal[string]
	selectedKeySig  *ui.Signal[string]
	selectedCompSig *ui.Signal[string]
	verSig          *ui.Signal[int]
	treeRowsSig     *ui.Signal[[]bomTreeRow]
	diffRowsSig     *ui.Signal[[]bomdiff.DiffRow]
	searchEl        ui.Element
}

func newBomWorkspace() *bomWorkspace {
	return &bomWorkspace{
		scope:          bomdiff.ScopeElectrical,
		mode:           bomdiff.ModeGlobalLeaf,
		kitHandling:    bomdiff.KitAdaptive,
		allowCross:     true,
		enableCableTol: true,
		applySAPAuto:   true,
		applySubRules:  true,
		statusFilter:   "diffs",
		catFilter:      "all",
		reviews:        make(map[string]bomdiff.ReviewDecision),
		collapsed:      make(map[string]bool),
		diffByComp:     make(map[string]*bomdiff.DiffRow),
		activeSig:      ui.NewSignal(false),
		busySig:        ui.NewSignal(false),
		hasDataSig:     ui.NewSignal(false),
		subTabSig:      ui.NewSignal(0),
		optPopOpenSig:  ui.NewSignal(false),
		querySig:       ui.NewSignal(""),
		selectedKeySig: ui.NewSignal(""),
		selectedCompSig: ui.NewSignal(""),
		verSig:         ui.NewSignal(0),
		treeRowsSig:    ui.NewSignalFunc[[]bomTreeRow](nil, nil),
		diffRowsSig:    ui.NewSignalFunc[[]bomdiff.DiffRow](nil, nil),
	}
}

// masterCatalogAdapter bridges Masterlist's live parts & SQLite EPLAN/SAP enrichments into bomdiff.CatalogLookup.
type masterCatalogAdapter struct {
	partsByNo map[string]*Part
	enrichMap map[string]*PartEnrichment
	store     *Store
	sqlCache  map[string]*PartEnrichment
}

func (a *app) newBomCatalogAdapter() bomdiff.CatalogLookup {
	byNo := make(map[string]*Part, len(a.allParts)+len(a.extParts))
	for _, p := range a.extParts {
		if k := strings.TrimSpace(p.BHSNo); k != "" {
			byNo[k] = p
		}
	}
	// Primary Masterlist parts take precedence over extParts
	for _, p := range a.allParts {
		if k := strings.TrimSpace(p.BHSNo); k != "" {
			byNo[k] = p
		}
	}
	return &masterCatalogAdapter{partsByNo: byNo, enrichMap: a.enrichMap, store: a.store, sqlCache: make(map[string]*PartEnrichment)}
}

func (m *masterCatalogAdapter) Lookup(code string) (bomdiff.CatalogPart, bool) {
	k := strings.TrimSpace(code)
	if k == "" {
		return bomdiff.CatalogPart{}, false
	}
	p := m.partsByNo[k]
	en := m.enrichMap[k]
	if en == nil && p != nil && p.Enrich != nil {
		en = p.Enrich
	}
	if en == nil && m.store != nil {
		if cached, seen := m.sqlCache[k]; seen {
			en = cached
		} else {
			en = m.store.LookupEnrichment(context.Background(), k)
			m.sqlCache[k] = en
		}
	}
	if p == nil && en == nil {
		return bomdiff.CatalogPart{}, false
	}
	out := bomdiff.CatalogPart{PartNo: k}
	if p != nil {
		out.InMasterlist = p.Origin != "eplan_sap"
		out.Name = p.Name()
		out.Manufacturer = normalizeBrand(p.Manufacturer)
		out.Spec = p.Spec
		out.OrderNo = p.OrderNo
		out.Category = p.Category
		if p.Enrich != nil && en == nil {
			en = p.Enrich
		}
	}
	if en != nil {
		if out.Manufacturer == "" {
			out.Manufacturer = normalizeBrand(valueOr(en.EplanMfr, en.SAPMfr))
		}
		if out.Spec == "" {
			out.Spec = valueOr(en.EplanType, en.SAPDims)
		}
		if out.OrderNo == "" {
			out.OrderNo = en.EplanOrder
		}
		out.EplanHeading = en.EplanHeading()
		out.EplanGroup = en.EplanGroup
		out.EplanTech = en.EplanAllTech()
		out.SAPStatus = en.SAPStatus
		out.SAPSpare = sapSpareGrade(en.SAPSpare)
		out.SAPProcType = en.SAPProcType
		out.SAPPrice = en.SAPPrice
		out.SAPOldNo = en.SAPOldNo
		out.SAPFollowUp = en.ValidFollowUp()
	}
	return out, true
}

func (a *app) openBomWorkspace() {
	a.wbPopOpenSig.Set(false)
	a.bom.activeSig.Set(true)
	a.bomRecompute()
}

func (a *app) closeBomWorkspace() {
	if a.bom.activeSig.Peek() {
		a.bom.activeSig.Set(false)
		go trimProcessMemory()
	}
}

func (a *app) bomActiveTemplateSide() string {
	b := a.bom
	if b.templateSide == "A" || b.templateSide == "B" {
		return b.templateSide
	}
	if b.bomB != nil && b.bomA != nil && b.bomB.SourceStyle == bomdiff.StyleVCHierarchy && b.bomA.SourceStyle != bomdiff.StyleVCHierarchy {
		return "B"
	}
	return "A"
}

func (a *app) bomEffectiveSubs() []bomdiff.SubstituteRule {
	b := a.bom
	var merged []bomdiff.SubstituteRule
	if b.applySubRules {
		if b.vcList != nil {
			for _, r := range b.vcList.Substitutes {
				if r.Enabled {
					merged = append(merged, r)
				}
			}
		}
		for _, r := range b.customSubs {
			if r.Enabled {
				merged = append(merged, r)
			}
		}
	}
	if b.applySAPAuto {
		merged = append(merged, b.sapAutoRules...)
	}
	return merged
}

func (a *app) bomRecompute() {
	b := a.bom
	if b.bomA == nil || b.bomB == nil {
		b.comparison = nil
		b.reallocation = nil
		b.health = nil
		b.vcCheck = nil
		b.suspects = nil
		b.sapAutoRules = nil
		b.sapAutoLinks = nil
		b.diffByComp = make(map[string]*bomdiff.DiffRow)
		b.hasDataSig.Set(false)
		b.treeRowsSig.Set(nil)
		b.diffRowsSig.Set(nil)
		b.verSig.Set(b.verSig.Peek() + 1)
		return
	}

	catalog := a.newBomCatalogAdapter()
	b.sapAutoRules, b.sapAutoLinks = bomdiff.BuildSAPAutoSubstitutes(catalog, b.bomA, b.bomB, b.scope)
	effSubs := a.bomEffectiveSubs()

	var selGroups []string
	if b.groupFilter != "" {
		selGroups = []string{b.groupFilter}
	}
	compOpts := bomdiff.ComparisonOptions{
		Scope:             b.scope,
		Mode:              b.mode,
		KitHandling:       b.kitHandling,
		ApplySubstitutes:  len(effSubs) > 0,
		Substitutes:       effSubs,
		SelectedL2Groups:  selGroups,
		EnableCableTol:    b.enableCableTol,
		CableTolerancePct: 5.0,
		CableToleranceAbs: 1.0,
	}
	b.comparison = bomdiff.CompareBoms(b.bomA, b.bomB, compOpts, catalog)

	tplSide := a.bomActiveTemplateSide()
	tplBom, srcBom := b.bomA, b.bomB
	if tplSide == "B" {
		tplBom, srcBom = b.bomB, b.bomA
	}
	reallocOpts := bomdiff.ReallocationOptions{
		Scope:             b.scope,
		KitHandling:       b.kitHandling,
		AllowSameFamily:   true,
		AllowCrossGroup:   b.allowCross,
		ApplySubstitutes:  len(effSubs) > 0,
		Substitutes:       effSubs,
		EnableCableTol:    b.enableCableTol,
		CableTolerancePct: 5.0,
		CableToleranceAbs: 1.0,
	}
	b.reallocation = bomdiff.ReallocateToTemplate(tplBom, srcBom, tplSide, reallocOpts, catalog)
	b.health = bomdiff.BuildHealthReport(b.comparison, b.bomA, b.bomB, catalog, b.scope, nil)
	b.suspects = bomdiff.SuggestSuspectPairs(b.comparison, catalog)
	if b.vcList != nil {
		b.vcCheck = bomdiff.CrossCheckVC(b.vcList, b.bomA, b.bomB)
	} else {
		b.vcCheck = nil
	}

	b.diffByComp = make(map[string]*bomdiff.DiffRow, len(b.comparison.Rows))
	for i := range b.comparison.Rows {
		r := &b.comparison.Rows[i]
		if _, exists := b.diffByComp[r.Component]; !exists {
			b.diffByComp[r.Component] = r
		}
	}

	b.hasDataSig.Set(true)
	a.bomRefreshVisibleLists()
}

func (a *app) bomResetTransientFilters() {
	b := a.bom
	b.groupFilter = ""
	b.onlyUnresolved = false
	b.catFilter = "all"
	b.statusFilter = "diffs"
	b.query = ""
	b.querySig.Set("")
	clear(b.collapsed)
	b.selectedKeySig.Set("")
	b.selectedCompSig.Set("")
}

func (a *app) bomRefreshVisibleLists() {
	b := a.bom
	q := strings.ToLower(strings.TrimSpace(b.query))
	catalog := a.newBomCatalogAdapter()

	// 1. Rebuild filtered diff rows
	var diffOut []bomdiff.DiffRow
	if b.comparison != nil {
		for _, r := range b.comparison.Rows {
			if b.hideConfirmed && b.reviews[r.Component].Status == bomdiff.ReviewConfirmed {
				continue
			}
			switch b.statusFilter {
			case "diffs":
				if r.Status == bomdiff.StatusMatch {
					continue
				}
			case "all", "":
			default:
				if string(r.Status) != b.statusFilter {
					continue
				}
			}
			if b.catFilter != "" && b.catFilter != "all" && string(r.Category) != b.catFilter {
				continue
			}
			if q != "" && !bomRowMatchesQuery(r.Component, r.Description, r.Size, r.GroupKey, catalog, q) {
				continue
			}
			diffOut = append(diffOut, r)
		}
	}
	b.diffRowsSig.Set(diffOut)

	// 2. Rebuild flattened virtualized tree rows for VC Reallocation view
	var treeOut []bomTreeRow
	if b.reallocation != nil {
		for i := range b.reallocation.Sections {
			sec := &b.reallocation.Sections[i]
			if b.groupFilter != "" && sec.L2Code != b.groupFilter {
				continue
			}
			if b.onlyUnresolved && sec.ShortageCount == 0 && sec.SurplusCount == 0 {
				continue
			}
			secKey := "sec:" + sec.Key
			secHasContent := (sec.TemplateNode != nil && len(sec.TemplateNode.Children) > 0) || len(sec.SurplusItems) > 0
			secExpanded := secHasContent && a.bomIsExpanded(secKey, true)

			// Pre-collect child rows when expanded (or when searching, to know if this section has matching descendants)
			var childRows []bomTreeRow
			if secHasContent && (secExpanded || q != "") {
				if sec.TemplateNode != nil {
					for _, ch := range sec.TemplateNode.Children {
						a.appendReallocNodeRows(&childRows, ch, sec.L2Code, sec.Location, 1, q, catalog)
					}
				}
				if len(sec.SurplusItems) > 0 {
					var surRows []bomTreeRow
					for si := range sec.SurplusItems {
						sItem := &sec.SurplusItems[si]
						if b.hideConfirmed && b.reviews[sItem.CanonicalComponent].Status == bomdiff.ReviewConfirmed {
							continue
						}
						if b.catFilter != "" && b.catFilter != "all" && string(sItem.Category) != b.catFilter {
							continue
						}
						if q != "" && !bomRowMatchesQuery(sItem.Component, sItem.Description, sItem.Size, sItem.L2Group, catalog, q) {
							continue
						}
						hint := fmt.Sprintf("源行 #%d", sItem.RowIndex)
						if sItem.SourceKit != "" {
							hint += " · 拆自 " + sItem.SourceKit
						}
						surRows = append(surRows, bomTreeRow{
							Key:        fmt.Sprintf("sur:%s:%s:%d", sec.Key, sItem.Component, sItem.RowIndex),
							Kind:       "surplus",
							Depth:      2,
							L2Code:     sec.L2Code,
							Location:   sec.Location,
							Component:  sItem.Component,
							Canonical:  sItem.CanonicalComponent,
							Desc:       sItem.Description,
							UoM:        sItem.UoM,
							NeedQty:    0,
							AllocQty:   sItem.SurplusQty,
							RowIndex:   sItem.RowIndex,
							Level:      sItem.Level,
							Category:   sItem.Category,
							SourceHint: hint,
							ExtraOnly:  sItem.IsCompletelyExtra,
							SurplusRef: sItem,
						})
					}
					if len(surRows) > 0 {
						surHdrKey := "surhdr:" + sec.Key
						surOpen := a.bomIsExpanded(surHdrKey, true)
						childRows = append(childRows, bomTreeRow{
							Key:          surHdrKey,
							Kind:         "surplus_hdr",
							Depth:        1,
							Expandable:   true,
							Expanded:     surOpen,
							L2Code:       sec.L2Code,
							LabelZh:      fmt.Sprintf("对侧多出 / 盈余池 (%d 项)", len(surRows)),
							SurplusCount: len(surRows),
						})
						if surOpen {
							childRows = append(childRows, surRows...)
						}
					}
				}
			}

			if q != "" && len(childRows) == 0 && !strings.Contains(strings.ToLower(sec.L2Code+" "+sec.LabelZh+" "+sec.Location), q) {
				continue
			}

			treeOut = append(treeOut, bomTreeRow{
				Key:          secKey,
				Kind:         "section",
				Depth:        0,
				Expandable:   secHasContent,
				Expanded:     secExpanded,
				L2Code:       sec.L2Code,
				Location:     sec.Location,
				LabelZh:      sec.LabelZh,
				LeafCount:    sec.LeafCount,
				FullCount:    sec.SameGroupFullCount + sec.SameFamilyFullCount + sec.CrossGroupFullCount,
				FamCount:     sec.SameFamilyFullCount,
				CrossCount:   sec.CrossGroupFullCount,
				ShortCount:   sec.ShortageCount,
				SurplusCount: sec.SurplusCount,
			})
			if secExpanded {
				treeOut = append(treeOut, childRows...)
			}
		}
	}
	b.treeRowsSig.Set(treeOut)
	b.verSig.Set(b.verSig.Peek() + 1)
}

func (a *app) appendReallocNodeRows(out *[]bomTreeRow, n *bomdiff.ReallocatedNode, l2, loc string, depth int, q string, catalog bomdiff.CatalogLookup) bool {
	b := a.bom
	isLeafOrKit := n.IsIntactSNumber || len(n.Children) == 0
	if b.onlyUnresolved {
		if isLeafOrKit && n.ReallocStatus != bomdiff.ReallocMissing && n.ReallocStatus != bomdiff.ReallocPartialShortage {
			return false
		}
		if !isLeafOrKit && n.SubtreeShortageCount == 0 {
			return false
		}
	}
	if b.hideConfirmed && isLeafOrKit && b.reviews[n.CanonicalComponent].Status == bomdiff.ReviewConfirmed {
		return false
	}
	if b.catFilter != "" && b.catFilter != "all" && isLeafOrKit && string(n.Category) != b.catFilter {
		return false
	}

	nodeKey := fmt.Sprintf("node:%s:%d:%s", l2, n.RowIndex, n.Component)
	hasKids := len(n.Children) > 0
	// Collapse bundled children inside intact kits by default so view stays crisp,
	// while always honoring explicit user collapse/expand clicks in b.collapsed.
	expanded := a.bomIsExpanded(nodeKey, !n.IsIntactSNumber)

	selfMatch := q == "" || bomRowMatchesQuery(n.Component, n.Description, n.Size, l2, catalog, q)
	var kidRows []bomTreeRow
	anyKidMatch := false
	if hasKids && (expanded || q != "") {
		for _, ch := range n.Children {
			if a.appendReallocNodeRows(&kidRows, ch, l2, loc, depth+1, q, catalog) {
				anyKidMatch = true
			}
		}
	}
	if q != "" && !selfMatch && !anyKidMatch {
		return false
	}

	var hints []string
	for _, s := range n.Sources {
		tag := s.SourceL2
		if s.IsSameFamily {
			tag += "(同区)"
		} else if s.IsCrossGroup {
			tag += "(跨柜)"
		}
		if s.SourceKit != "" {
			tag += "←" + s.SourceKit
		}
		hints = append(hints, fmt.Sprintf("%s #%d ×%g", tag, s.SourceRowIndex, s.AllocatedQty))
	}

	*out = append(*out, bomTreeRow{
		Key:         nodeKey,
		Kind:        "node",
		Depth:       depth,
		Expandable:  hasKids,
		Expanded:    expanded,
		L2Code:      l2,
		Location:    loc,
		Component:   n.Component,
		Canonical:   n.CanonicalComponent,
		Desc:        n.Description,
		UoM:         n.UoM,
		NeedQty:     n.NeedQty,
		AllocQty:    n.AllocatedQty,
		RowIndex:    n.RowIndex,
		Level:       n.Level,
		Status:      n.ReallocStatus,
		Category:    n.Category,
		SourceHint:  strings.Join(hints, " + "),
		SubNote:     n.SubstituteApplied,
		LeafCount:   n.SubtreeLeafCount,
		FullCount:   n.SubtreeFullMatchCount,
		FamCount:    n.SubtreeSameFamilyCount,
		CrossCount:  n.SubtreeCrossGroupCount,
		ShortCount:  n.SubtreeShortageCount,
		IsBundled:   n.ReallocStatus == bomdiff.ReallocBundledChild,
		IsIntactKit: n.IsIntactSNumber,
		NodeRef:     n,
	})
	if len(kidRows) > 0 && expanded {
		*out = append(*out, kidRows...)
	}
	return true
}

func bomRowMatchesQuery(comp, desc, size, grp string, catalog bomdiff.CatalogLookup, q string) bool {
	if strings.Contains(strings.ToLower(comp), q) ||
		strings.Contains(strings.ToLower(desc), q) ||
		strings.Contains(strings.ToLower(size), q) ||
		strings.Contains(strings.ToLower(grp), q) {
		return true
	}
	if catalog != nil {
		if cp, ok := catalog.Lookup(comp); ok {
			blob := strings.ToLower(cp.Manufacturer + " " + cp.Spec + " " + cp.OrderNo + " " + cp.EplanHeading + " " + cp.Name + " " + cp.SAPOldNo + " " + cp.SAPFollowUp)
			if strings.Contains(blob, q) {
				return true
			}
		}
	}
	return false
}

func (a *app) bomIsExpanded(key string, defaultExpanded bool) bool {
	if col, ok := a.bom.collapsed[key]; ok {
		return !col
	}
	return defaultExpanded
}

func (a *app) bomToggleExpand(key string, currentlyExpanded bool) {
	a.bom.collapsed[key] = currentlyExpanded
	a.bomRefreshVisibleLists()
}

func (a *app) bomSelectComponent(rowKey, comp string) {
	b := a.bom
	b.selectedKeySig.Set(rowKey)
	comp = strings.TrimSpace(comp)
	b.selectedCompSig.Set(comp)
	if comp != "" {
		a.inspectorOpen = true
		a.inspectorSig.Set(true)
		a.detailScroll.ScrollTo(0, 0)
	}
}

// bomSelectedPart resolves the currently selected BOM component to a real Masterlist *Part
// (preserving PDF datasheets, original Excel actions, SAP/EPLAN cards), or builds a clean
// transient *Part from enrichment + BOM row data so the detail panel always works seamlessly.
func (a *app) bomSelectedPart() *Part {
	comp := strings.TrimSpace(a.bom.selectedCompSig.Peek())
	if comp == "" {
		return nil
	}
	for _, p := range a.allParts {
		if strings.EqualFold(strings.TrimSpace(p.BHSNo), comp) {
			return p
		}
	}
	for _, p := range a.extParts {
		if strings.EqualFold(strings.TrimSpace(p.BHSNo), comp) {
			return p
		}
	}
	en := a.enrichMap[comp]
	if en == nil && a.store != nil {
		en = a.store.LookupEnrichment(context.Background(), comp)
	}
	p := &Part{
		BHSNo:  comp,
		Status: "active",
		Origin: "bom_transient",
		Enrich: en,
	}
	if dr := a.bom.diffByComp[comp]; dr != nil {
		p.DescriptionEN = dr.Description
		p.Spec = dr.Size
		p.Unit = dr.UoM
	}
	if p.Enrich != nil {
		if p.Manufacturer == "" {
			p.Manufacturer = normalizeBrand(valueOr(p.Enrich.EplanMfr, p.Enrich.SAPMfr))
		}
		if p.Spec == "" {
			p.Spec = valueOr(p.Enrich.EplanType, p.Enrich.SAPDims)
		}
		if p.OrderNo == "" {
			p.OrderNo = p.Enrich.EplanOrder
		}
		if p.DescriptionEN == "" {
			p.DescriptionEN = valueOr(p.Enrich.EplanHeading(), p.Enrich.SAPDesc)
		}
	}
	return p
}

func (a *app) bomSetReview(comp string, st bomdiff.ReviewStatus) {
	comp = strings.TrimSpace(comp)
	if comp == "" {
		return
	}
	cur := a.bom.reviews[comp]
	if cur.Status == st {
		cur.Status = bomdiff.ReviewNone
	} else {
		cur.Status = st
	}
	if cur.Status == bomdiff.ReviewNone && cur.Note == "" {
		delete(a.bom.reviews, comp)
	} else {
		a.bom.reviews[comp] = cur
	}
	a.bomRefreshVisibleLists()
}

func (a *app) bomAdoptSuspectPair(pair bomdiff.SuspectPair) {
	b := a.bom
	for _, r := range b.customSubs {
		if r.FromMaterial == pair.CompA && r.ToMaterial == pair.CompB {
			return
		}
	}
	b.customSubs = append(b.customSubs, bomdiff.SubstituteRule{
		FromMaterial: pair.CompA,
		ToMaterial:   pair.CompB,
		Note:         "智能配对 · " + pair.Reason,
		Source:       "fuzzy",
		Enabled:      true,
	})
	b.applySubRules = true
	a.bomRecompute()
	a.toast(fmt.Sprintf("已采纳 1:1 替换：%s → %s", pair.CompA, pair.CompB))
}

func (a *app) bomRemoveCustomSub(idx int) {
	b := a.bom
	if idx < 0 || idx >= len(b.customSubs) {
		return
	}
	b.customSubs = slices.Delete(b.customSubs, idx, idx+1)
	a.bomRecompute()
}

func (a *app) bomSwap() {
	b := a.bom
	b.rawA, b.rawB = b.rawB, b.rawA
	b.bomA, b.bomB = b.bomB, b.bomA
	b.templateSide = ""
	a.bomRecompute()
	a.toast("已交换 BOM A 与 BOM B")
}

func (a *app) bomPickFile(slot string) {
	title := "选择 SAP BOM Excel 文件"
	if slot == "VC" {
		title = "选择 VC 选配清单 Excel 文件"
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  title,
			Filters: []mygo.FileFilter{
				{Name: "Excel 工作簿 (*.xlsx; *.xlsm; *.xls)", Extensions: []string{"xlsx", "xlsm", "xls"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.bomLoadFileAsync(slot, paths[0])
	}()
}

func (a *app) bomLoadFileAsync(slot, path string) {
	a.publish(func() { a.bom.busySig.Set(true) })
	go func() {
		if slot == "AUTO" {
			kind := bomdiff.DetectExcelKind(path)
			if kind == "vc_checklist" {
				slot = "VC"
			} else {
				slot = "A"
				if a.bom.bomA != nil && a.bom.bomB == nil {
					slot = "B"
				}
			}
		}

		if slot == "VC" {
			vc, err := bomdiff.ParseVCChecklistFile(path)
			a.publish(func() {
				a.bom.busySig.Set(false)
				if err != nil {
					a.toast("解析 VC 表失败：" + err.Error())
					return
				}
				a.bom.vcList = vc
				a.bom.demoMode = false
				a.bomRecompute()
				a.toast(fmt.Sprintf("已加载 VC 清单：%s（%d 项，%d 条替换规则）", vc.FileName, len(vc.Items), len(vc.Substitutes)))
			})
			return
		}

		raw, err := bomdiff.ParseSAPBomFile(path)
		if err != nil {
			a.publish(func() {
				a.bom.busySig.Set(false)
				a.toast("解析 BOM 失败：" + err.Error())
			})
			return
		}
		parsed := bomdiff.ParseBomDataset(raw, nil)
		a.publish(func() {
			a.bom.busySig.Set(false)
			a.bom.demoMode = false
			if slot == "A" {
				a.bom.rawA = &raw
				a.bom.bomA = parsed
			} else {
				a.bom.rawB = &raw
				a.bom.bomB = parsed
			}
			a.bom.templateSide = ""
			a.bomResetTransientFilters()
			a.bomRecompute()
			a.toast(fmt.Sprintf("已加载 BOM %s：%s（%s · %d 行）", slot, raw.Meta.FileName, bomdiff.MachineDisplayName(parsed.Meta.MachineType), len(raw.Rows)))
		})
	}()
}

// handleWindowFileDrop accepts dragged Excel files from Windows Explorer and routes them
// straight into BOM A / BOM B / VC Checklist (auto-switching to BOM Diff view).
func (a *app) handleWindowFileDrop(e *mygo.FileDropEvent) {
	if e == nil || len(e.Paths) == 0 {
		return
	}
	var excels []string
	for _, p := range e.Paths {
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".xlsx" || ext == ".xlsm" || ext == ".xls" {
			excels = append(excels, p)
		}
	}
	if len(excels) == 0 {
		return
	}
	a.publish(func() {
		a.openBomWorkspace()
		a.bom.busySig.Set(true)
	})
	go func() {
		var bomPaths, vcPaths []string
		for _, p := range excels {
			if bomdiff.DetectExcelKind(p) == "vc_checklist" {
				vcPaths = append(vcPaths, p)
			} else {
				bomPaths = append(bomPaths, p)
			}
		}
		var errMsgs []string
		var newA, newB *bomdiff.ParsedBom
		var rawA, rawB *bomdiff.RawBomDataset
		var newVC *bomdiff.VcChecklistData

		if len(bomPaths) >= 2 {
			if r, err := bomdiff.ParseSAPBomFile(bomPaths[0]); err == nil {
				rc := r
				rawA, newA = &rc, bomdiff.ParseBomDataset(r, nil)
			} else {
				errMsgs = append(errMsgs, filepath.Base(bomPaths[0])+": "+err.Error())
			}
			if r, err := bomdiff.ParseSAPBomFile(bomPaths[1]); err == nil {
				rc := r
				rawB, newB = &rc, bomdiff.ParseBomDataset(r, nil)
			} else {
				errMsgs = append(errMsgs, filepath.Base(bomPaths[1])+": "+err.Error())
			}
		} else if len(bomPaths) == 1 {
			if r, err := bomdiff.ParseSAPBomFile(bomPaths[0]); err == nil {
				rc := r
				if a.bom.bomA == nil || a.bom.demoMode {
					rawA, newA = &rc, bomdiff.ParseBomDataset(r, nil)
				} else {
					rawB, newB = &rc, bomdiff.ParseBomDataset(r, nil)
				}
			} else {
				errMsgs = append(errMsgs, filepath.Base(bomPaths[0])+": "+err.Error())
			}
		}
		if len(vcPaths) > 0 {
			if vc, err := bomdiff.ParseVCChecklistFile(vcPaths[0]); err == nil {
				newVC = vc
			} else {
				errMsgs = append(errMsgs, filepath.Base(vcPaths[0])+": "+err.Error())
			}
		}

		a.publish(func() {
			a.bom.busySig.Set(false)
			if newA != nil {
				a.bom.rawA, a.bom.bomA = rawA, newA
				a.bom.demoMode = false
			}
			if newB != nil {
				a.bom.rawB, a.bom.bomB = rawB, newB
				a.bom.demoMode = false
			}
			if newVC != nil {
				a.bom.vcList = newVC
				a.bom.demoMode = false
			}
			a.bom.templateSide = ""
			if newA != nil || newB != nil {
				a.bomResetTransientFilters()
			}
			a.bomRecompute()
			if len(errMsgs) > 0 {
				a.toast("部分文件解析失败：" + strings.Join(errMsgs, "；"))
			} else {
				a.toast(fmt.Sprintf("已拖入加载 %d 个 Excel 文件", len(excels)))
			}
		})
	}()
}

func (a *app) bomExportExcel() {
	b := a.bom
	if b.comparison == nil {
		a.toast("请先加载 BOM A 和 BOM B")
		return
	}
	orderA := valueOr(b.comparison.MetaA.OrderNo, "A")
	orderB := valueOr(b.comparison.MetaB.OrderNo, "B")
	defName := fmt.Sprintf("BOM_Diff_%s_vs_%s.xlsx", orderA, orderB)
	opt := bomdiff.ExportReportOptions{
		Comparison:   b.comparison,
		Reallocation: b.reallocation,
		Health:       b.health,
		Suspects:     b.suspects,
		Reviews:      b.reviews,
		Catalog:      a.newBomCatalogAdapter(),
	}
	go func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出 BOM 对比报告 (Excel)",
			DefaultPath: defName,
			Filters: []mygo.FileFilter{
				{Name: "Excel 工作簿 (*.xlsx)", Extensions: []string{"xlsx"}},
				{Name: "CSV 表格 (*.csv)", Extensions: []string{"csv"}},
			},
		})
		if err != nil || savePath == "" {
			return
		}
		var expErr error
		if strings.EqualFold(filepath.Ext(savePath), ".csv") {
			expErr = bomdiff.ExportDiffCSV(savePath, opt.Comparison)
		} else {
			if !strings.EqualFold(filepath.Ext(savePath), ".xlsx") {
				savePath += ".xlsx"
			}
			expErr = bomdiff.ExportReportXLSX(savePath, opt)
		}
		a.publish(func() {
			if expErr != nil {
				a.toast("导出报告失败：" + expErr.Error())
				return
			}
			a.toast("已导出报告：" + filepath.Base(savePath))
		})
	}()
}

// bomLoadDemoData loads the real RS-I C4 two-BOM + VC checklist reference sample
// from purecores/elec-bom-diff (20557599 2001.xlsx vs 20577407 2001.xlsx + VC list).
func (a *app) bomLoadDemoData() {
	bundle, err := bomdiff.LoadRSSampleBundle()
	if err != nil {
		a.toast("加载 RS 示例数据失败：" + err.Error())
		return
	}
	rawA := bundle.BomA
	rawB := bundle.BomB
	vc := bundle.VcList

	a.bom.rawA = &rawA
	a.bom.rawB = &rawB
	a.bom.bomA = bomdiff.ParseBomDataset(rawA, nil)
	a.bom.bomB = bomdiff.ParseBomDataset(rawB, nil)
	a.bom.vcList = &vc
	a.bom.demoMode = true
	a.bom.templateSide = ""
	a.bomResetTransientFilters()
	a.bomRecompute()
	a.toast("已加载原纸架 (RS-I C4) 示例 BOM（含 VC 选配清单）")
}

func formatCNY(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "¥0"
	}
	sign := ""
	if v < -1e-6 {
		sign = "-"
	}
	abs := math.Abs(v)
	if abs >= 1000 {
		return fmt.Sprintf("%s¥%s", sign, formatFloatComma(abs))
	}
	s := fmt.Sprintf("%.2f", abs)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return sign + "¥" + s
}

func formatFloatComma(v float64) string {
	whole := int64(v)
	frac := math.Round((v - float64(whole)) * 100)
	if frac >= 100 {
		whole++
		frac = 0
	}
	s := formatInt(int(whole))
	if frac > 0 {
		return fmt.Sprintf("%s.%02d", s, int(frac))
	}
	return s
}

func formatQtyCompact(v float64) string {
	if math.Abs(v-math.Round(v)) <= 1e-4 {
		return fmt.Sprintf("%d", int64(math.Round(v)))
	}
	s := fmt.Sprintf("%.2f", v)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}
