package bomdiff

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

const eps = 1e-6

var statusPriority = map[DiffStatus]int{
	StatusOnlyA:      0,
	StatusOnlyB:      1,
	StatusQtyDiff:    2,
	StatusCableMinor: 3,
	StatusMoved:      4,
	StatusMatch:      5,
}

// DefaultComparisonOptions returns sensible universal defaults for corrugated-line BOM comparison.
func DefaultComparisonOptions() ComparisonOptions {
	return ComparisonOptions{
		Scope:             ScopeElectrical,
		Mode:              ModeGlobalLeaf,
		KitHandling:       KitAdaptive,
		ApplySubstitutes:  false,
		EnableCableTol:    true,
		CableTolerancePct: 5.0,
		CableToleranceAbs: 1.0,
	}
}

// DefaultReallocationOptions returns sensible defaults for 3-pass location-aware reallocation.
func DefaultReallocationOptions() ReallocationOptions {
	return ReallocationOptions{
		Scope:             ScopeElectrical,
		KitHandling:       KitAdaptive,
		AllowSameFamily:   true,
		AllowCrossGroup:   true,
		ApplySubstitutes:  false,
		EnableCableTol:    true,
		CableTolerancePct: 5.0,
		CableToleranceAbs: 1.0,
	}
}

var (
	coreKeywords = []string{
		"CONTROL PANEL", "OPERATING BOX", "SWITCH BOX", "FREQUENCY CONTROLLER",
		"POWER-SUPPLY", "POWER SUPPLY", "MODULE ", "PLC", "BECKHOFF",
		"RELAY", "CONTACTOR", "CIRCUIT BREAKER", "BREAKER", "SENSOR",
		"PROXIMITY", "ENCODER", "PUSH BUTTON", "SELECTOR", "SWITCH",
		"LIGHT EMITTING DIODE", "LED", "LAMP", "BUZZER", "TRANSFORMER",
		"FILTER", "INVERTER", "DRIVE", "HMI", "TOUCH", "INTERFACE",
		"FAN", "MOTOR", "VALVE", "UPS", "CPU", "SAFETY", "SERVO",
		"断路器", "继电器", "接触器", "传感器", "变频器", "伺服", "开关电源", "触摸屏", "编码器", "电机",
	}
	cableKeywords = []string{
		"CABLE ", "WIRE ", "PROFINET", "INSULATING PLASTIC TUBE",
		"PLASTIC SPIRAL", "CABLE DUCT", "HOSE", "CONDUIT", "BUS CABLE",
		"电缆", "导线", "线缆", "波纹管", "线槽",
	}
	consumableKeywords = []string{
		"DUMMY", "END SLEEVE", "FERRULE", "SCREWED JOINT", "SCREWED HOSE",
		"REDUCTION ", "LABEL", "SIGN", "CABLE TIE", "SCREW", "DISK",
		"NUT", "WASHER", "PROTECTION", "COVERING PLATE", "UNMACHINED",
		"SEALING PLATE", "SPACER PLATE", "DIN RAIL", "MOUNTING RAIL",
		"GLAND", "LOCKNUT", "GASKET", "MARKER", "HEAT SHRINK", "TAPE",
		"冷压端头", "线耳", "扎带", "标牌", "标签", "格兰头", "导轨", "螺钉", "垫片",
	}
	terminalKeywords = []string{
		"TERMINAL", "DIODE CLAMP", "COVER PLATE", "DESIGNATION PLATE",
		"ENDWINKEL", "INSERTION MARKER", "PLUG", "SOCKET", "CONNECTOR",
		"RJ45", "CANOPEN", "JUMPER", "BRIDGE", "HARTING", "端子", "接插件", "插头", "插座",
	}
)

// ClassifyMaterial classifies a BOM component using Masterlist master-data first
// (category, EPLAN heading, SAP spare grade & price), falling back to refined keywords.
// Solves Pain Point 3: unknown low-value consumables no longer blindly default to "core".
func ClassifyMaterial(code, description, uom string, catalog CatalogLookup) MaterialCategory {
	unit := strings.ToUpper(strings.TrimSpace(uom))
	upper := strings.ToUpper(description)

	// 1. Authoritative Masterlist + EPLAN + SAP signals
	if catalog != nil {
		if part, ok := catalog.Lookup(code); ok {
			cat := strings.ToUpper(strings.TrimSpace(part.Category + " " + part.EplanHeading))
			switch {
			case hasAny(cat, "CABLE", "WIRE", "DUCT", "HOSE", "CONDUIT", "电缆", "导线", "线槽"):
				return CatCable
			case hasAny(cat, "TERMINAL", "CONNECTOR", "SOCKET", "PLUG", "端子", "重载", "插座", "连接器"):
				return CatTerminal
			case hasAny(cat, "ACCESSOR", "LABEL", "MARKER", "SIGN", "FERRULE", "SLEEVE", "GLAND", "RAIL", "DUCT", "PLATE", "BRACKET", "附件", "导轨", "标识", "标牌"):
				if part.SAPPrice < 200 && part.SAPSpare != "A" && part.SAPSpare != "B" {
					return CatConsumable
				}
			case hasAny(cat, "PLC", "BREAKER", "RELAY", "CONTACTOR", "POWER", "SENSOR", "ENCODER", "MOTOR", "DRIVE", "INVERTER", "TOUCH", "HMI", "CONTROLLER", "SWITCH", "BUTTON", "TRANSFORMER", "UPS", "VALVE", "FAN", "AIR CONDITION", "EMERGENCY", "SAFETY", "NETWORK", "FUSE", "断路器", "继电器", "电源", "传感器", "变频", "电机", "触摸屏", "开关"):
				return CatCore
			}
			// High-value or critical spare part is always core
			if part.SAPPrice >= 350 || part.SAPSpare == "A" || part.SAPSpare == "B" {
				if unit == "M" {
					return CatCable
				}
				return CatCore
			}
			if part.SAPPrice > 0 && part.SAPPrice < 15 && unit != "M" {
				if hasAny(upper, terminalKeywords...) {
					return CatTerminal
				}
				return CatConsumable
			}
		}
	}

	// 2. Refined keyword + UoM classification
	if unit == "M" || unit == "CM" || unit == "MM" || hasAny(upper, cableKeywords...) {
		return CatCable
	}
	if hasAny(upper, coreKeywords...) {
		return CatCore
	}
	if hasAny(upper, consumableKeywords...) {
		return CatConsumable
	}
	if hasAny(upper, terminalKeywords...) {
		return CatTerminal
	}
	// Unknown items default conservatively: small hardware / unclassified misc goes to consumable
	// unless price/catalog signals elevate it to core above.
	if unit == "KG" || unit == "G" || unit == "L" || unit == "ML" || unit == "PAC" || unit == "SET" {
		return CatConsumable
	}
	return CatCore
}

func hasAny(haystack string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

func roundQty(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}

// ParseBomDataset constructs the SAP explosion hierarchy tree, detects machine type & BOM style,
// and summarizes all Level-2 groups across any corrugated-line machine.
func ParseBomDataset(raw RawBomDataset, customGroups map[string]L2GroupInfo) *ParsedBom {
	var roots []*BomTreeNode
	var stack []*BomTreeNode
	pureElecBom := IsPureElectricalBomMeta(raw.Meta)

	for _, row := range raw.Rows {
		for len(stack) > 0 && stack[len(stack)-1].Level >= row.Level {
			stack = stack[:len(stack)-1]
		}

		ancestorPath := make([]string, len(stack))
		var l1Group, l1Desc, l2Group, l2Desc string
		for i, anc := range stack {
			ancestorPath[i] = anc.Component
			if anc.Level == 1 {
				l1Group = anc.Component
				l1Desc = anc.Description
			}
			if anc.Level == 2 {
				l2Group = anc.Component
				l2Desc = anc.Description
			}
		}
		if row.Level == 1 {
			l1Group = row.Component
			l1Desc = row.Description
		}
		if row.Level == 2 {
			l2Group = row.Component
			l2Desc = row.Description
		}
		isElec := false
		if l2Group != "" {
			isElec = IsElectricalL2Code(l2Group, l2Desc) || pureElecBom || IsElectricalL1Code(l1Group, l1Desc)
		} else if row.Level == 1 {
			isElec = pureElecBom || IsElectricalL1Code(l1Group, l1Desc)
		}

		node := &BomTreeNode{
			RawBomRow:    row,
			ID:           fmt.Sprintf("r%d", row.RowIndex),
			L1Group:      l1Group,
			L2Group:      l2Group,
			IsElectrical: isElec,
			AncestorPath: ancestorPath,
		}

		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, node)
		}
		stack = append(stack, node)
	}

	// Support 2-level flat electrical/cable BOMs (e.g. E-Stop Beckhoff 5602.xlsx or 7001.xlsx SHG cable BOM)
	// where an electrical L1 node holds direct leaf components at Level 2 instead of L2 sub-groups.
	var syntheticL1Groups []*BomTreeNode
	l1DescByCode := make(map[string]string, len(roots))
	for _, r := range roots {
		if r.Level == 1 {
			l1DescByCode[r.Component] = r.Description
		}
		if r.Level == 1 && r.IsElectrical && len(r.Children) > 0 {
			hasSubGroups := false
			directLeafCount := 0
			for _, ch := range r.Children {
				if len(ch.Children) > 0 || IsElectricalL2Code(ch.Component, "") {
					hasSubGroups = true
				} else {
					directLeafCount++
				}
			}
			// Promote direct L2 leaf rows under this L1 container when the L1 acts directly as the group
			if directLeafCount > 0 && (!hasSubGroups || directLeafCount >= len(r.Children)/2) {
				r.L2Group = r.Component
				syntheticL1Groups = append(syntheticL1Groups, r)
				for _, ch := range r.Children {
					if len(ch.Children) == 0 && !IsElectricalL2Code(ch.Component, "") {
						ch.L2Group = r.Component
						ch.IsElectrical = true
					}
				}
			}
		}
	}

	var elecRows, mechRows, elecL3Total, elecL3WithChildren int
	var l2Nodes []*BomTreeNode
	var l2Codes []string

	var finalize func(*BomTreeNode)
	finalize = func(n *BomTreeNode) {
		n.IsSNumber = len(n.Children) > 0
		if n.Level >= 2 {
			if n.IsElectrical {
				elecRows++
			} else {
				mechRows++
			}
		}
		if n.Level == 2 && n.L2Group != n.L1Group {
			l2Nodes = append(l2Nodes, n)
			l2Codes = append(l2Codes, n.Component)
		}
		if n.Level == 3 && n.IsElectrical {
			elecL3Total++
			if len(n.Children) > 0 {
				elecL3WithChildren++
			}
		}
		for _, ch := range n.Children {
			finalize(ch)
		}
	}
	for _, r := range roots {
		finalize(r)
	}
	for _, sL1 := range syntheticL1Groups {
		l2Nodes = append(l2Nodes, sL1)
		l2Codes = append(l2Codes, sL1.Component)
	}

	style := StyleHybrid
	if elecL3Total > 0 {
		ratio := float64(elecL3WithChildren) / float64(elecL3Total)
		if ratio >= 0.4 {
			style = StyleVCHierarchy
		} else if ratio < 0.2 {
			style = StyleEplanFlat
		}
	}

	l2Groups := make([]L2GroupSummary, 0, len(l2Nodes))
	for _, node := range l2Nodes {
		leafRowCount, sNumberCount := 0, 0
		uniqueLeaves := make(map[string]struct{})
		isSynthL1 := node.Level == 1 && node.L2Group == node.Component
		var walkDesc func(*BomTreeNode)
		walkDesc = func(n *BomTreeNode) {
			if n.Level >= 3 || (isSynthL1 && n.Level == 2 && n.L2Group == node.Component) {
				if len(n.Children) == 0 {
					leafRowCount++
					uniqueLeaves[n.Component] = struct{}{}
				} else {
					sNumberCount++
				}
			}
			for _, ch := range n.Children {
				walkDesc(ch)
			}
		}
		walkDesc(node)

		effDesc := node.Description
		if !isMeaningfulUnitDesc(effDesc) && node.L1Group != "" {
			if ld := l1DescByCode[node.L1Group]; isMeaningfulUnitDesc(ld) {
				effDesc = ld
			}
		}
		info := ResolveL2GroupInfo(node.Component, effDesc, customGroups)
		l2Groups = append(l2Groups, L2GroupSummary{
			Code:            node.Component,
			Description:     effDesc,
			L1Group:         node.L1Group,
			IsElectrical:    node.IsElectrical,
			Location:        info.Location,
			LocationFamily:  info.LocationFamily,
			LabelZh:         info.LabelZh,
			DirectL3Count:   len(node.Children),
			LeafRowCount:    leafRowCount,
			UniqueLeafCount: len(uniqueLeaves),
			SNumberCount:    sNumberCount,
		})
	}
	slices.SortFunc(l2Groups, func(a, b L2GroupSummary) int {
		return compareL2Order(a.Code, a.Description, a.IsElectrical, b.Code, b.Description, b.IsElectrical, customGroups)
	})

	meta := raw.Meta
	if meta.MachineType == "" {
		meta.MachineType = DetectMachineType(meta, l2Codes)
	}

	return &ParsedBom{
		Meta:               meta,
		Rows:               raw.Rows,
		Tree:               roots,
		SourceStyle:        style,
		ElectricalRowCount: elecRows,
		MechanicalRowCount: mechRows,
		L2Groups:           l2Groups,
	}
}

func compareL2Order(codeA, descA string, elecA bool, codeB, descB string, elecB bool, custom map[string]L2GroupInfo) int {
	if elecA != elecB {
		if elecA {
			return -1
		}
		return 1
	}
	ia := ResolveL2GroupInfo(codeA, descA, custom)
	ib := ResolveL2GroupInfo(codeB, descB, custom)
	if ia.OrderWeight != ib.OrderWeight {
		return ia.OrderWeight - ib.OrderWeight
	}
	return strings.Compare(codeA, codeB)
}

// subResolver resolves multi-hop substitution chains (A -> B -> C => A & B both resolve to C)
// with cycle protection (Pain Point 2 fix).
type subResolver struct {
	direct map[string]string
	notes  map[string]string
}

func buildSubResolver(rules []SubstituteRule, enabled bool) *subResolver {
	r := &subResolver{
		direct: make(map[string]string),
		notes:  make(map[string]string),
	}
	if !enabled {
		return r
	}
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		from := strings.TrimSpace(rule.FromMaterial)
		to := strings.TrimSpace(rule.ToMaterial)
		if from == "" || to == "" || from == to {
			continue
		}
		r.direct[from] = to
		if rule.Note != "" {
			r.notes[from] = rule.Note
		}
	}
	return r
}

func (r *subResolver) resolve(code string) (canonical string, note string) {
	if r == nil || len(r.direct) == 0 {
		return code, ""
	}
	cur := strings.TrimSpace(code)
	visited := map[string]bool{cur: true}
	var chain []string
	chain = append(chain, cur)
	for {
		next, ok := r.direct[cur]
		if !ok || visited[next] {
			break
		}
		visited[next] = true
		cur = next
		chain = append(chain, cur)
	}
	if len(chain) == 1 {
		return code, ""
	}
	return cur, strings.Join(chain, " → ")
}

func scopeMatchesNode(node *BomTreeNode, scope ComparisonScope, selectedL2 []string) bool {
	if node.L2Group == "" {
		return false
	}
	if scope == ScopeElectrical && !node.IsElectrical {
		return false
	}
	if scope == ScopeMechanical && node.IsElectrical {
		return false
	}
	if len(selectedL2) > 0 && !slices.Contains(selectedL2, node.L2Group) {
		return false
	}
	return true
}

func isEvalContentNode(n *BomTreeNode) bool {
	return n.Level >= 3 || (n.Level == 2 && n.L2Group != "" && n.L2Group == n.L1Group && len(n.Children) == 0)
}

func collectParentAssemblies(roots []*BomTreeNode, scope ComparisonScope, selectedL2 []string) map[string]bool {
	out := make(map[string]bool)
	var walk func(*BomTreeNode)
	walk = func(n *BomTreeNode) {
		if n.Level >= 3 && len(n.Children) > 0 && scopeMatchesNode(n, scope, selectedL2) {
			out[n.Component] = true
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

// collectParentLeafBags builds the canonical leaf-quantity bag per parent S-number occurrence
// so KitAdaptive can verify whether a shared S-number has identical children on both sides.
func collectParentLeafBags(roots []*BomTreeNode, scope ComparisonScope, selectedL2 []string, subs *subResolver) map[string][]map[string]float64 {
	out := make(map[string][]map[string]float64)
	var gatherLeaves func(*BomTreeNode, map[string]float64)
	gatherLeaves = func(n *BomTreeNode, bag map[string]float64) {
		if len(n.Children) == 0 {
			c, _ := subs.resolve(n.Component)
			bag[c] = roundQty(bag[c] + n.Qty)
			return
		}
		for _, ch := range n.Children {
			gatherLeaves(ch, bag)
		}
	}
	var walk func(*BomTreeNode)
	walk = func(n *BomTreeNode) {
		if n.Level >= 3 && len(n.Children) > 0 && scopeMatchesNode(n, scope, selectedL2) {
			bag := make(map[string]float64)
			gatherLeaves(n, bag)
			out[n.Component] = append(out[n.Component], bag)
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

// buildAdaptiveIntactKits returns the set of shared S-numbers that are safe to keep intact
// in KitAdaptive mode:
//   - Only active when at least one side is StyleEplanFlat (EPLAN vs VC) or forceKitAware is true;
//     when comparing two VC BOMs (VC vs VC), L3 S-numbers are functional containers whose internal
//     components may differ across machine orders, so they must always expand to leaves.
//   - Even in EPLAN vs VC, if a shared S-number has different leaf multisets between A and B,
//     it auto-explodes so internal differences are never silently masked.
func buildAdaptiveIntactKits(bomA, bomB *ParsedBom, scope ComparisonScope, selectedL2 []string, subs *subResolver, forceKitAware bool) map[string]bool {
	out := make(map[string]bool)
	if bomA == nil || bomB == nil {
		return out
	}
	hasEplan := bomA.SourceStyle == StyleEplanFlat || bomB.SourceStyle == StyleEplanFlat
	if !hasEplan && !forceKitAware {
		return out
	}
	bagsA := collectParentLeafBags(bomA.Tree, scope, selectedL2, subs)
	bagsB := collectParentLeafBags(bomB.Tree, scope, selectedL2, subs)
	for code, listA := range bagsA {
		listB, ok := bagsB[code]
		if !ok {
			continue
		}
		// Keep intact only if all occurrences of this kit across A and B have matching leaf bags.
		ref := listA[0]
		identical := true
		for _, b := range listA[1:] {
			if !groupMapsEqual(ref, b) {
				identical = false
				break
			}
		}
		if identical {
			for _, b := range listB {
				if !groupMapsEqual(ref, b) {
					identical = false
					break
				}
			}
		}
		if identical {
			out[code] = true
		}
	}
	return out
}

func collectEplanL3SNumbers(bom *ParsedBom, scope ComparisonScope, selectedL2 []string) map[string]bool {
	out := make(map[string]bool)
	if bom == nil || bom.SourceStyle != StyleEplanFlat {
		return out
	}
	var walk func(*BomTreeNode)
	walk = func(n *BomTreeNode) {
		if n.Level == 3 && len(n.Children) > 0 && scopeMatchesNode(n, scope, selectedL2) {
			out[n.Component] = true
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	for _, r := range bom.Tree {
		walk(r)
	}
	return out
}

type extractedItem struct {
	component         string
	originalComponent string
	description       string
	size              string
	uom               string
	qty               float64
	isKit             bool
	substituteApplied string
	occurrence        DiffOccurrence
}

func extractItems(
	bom *ParsedBom,
	opts ComparisonOptions,
	sharedKits map[string]bool,
	counterpartEplanSNumbers map[string]bool,
	subs *subResolver,
) []extractedItem {
	var out []extractedItem
	kitMode := opts.KitHandling
	if kitMode == "" {
		kitMode = KitAdaptive
	}
	selfIsEplan := bom.SourceStyle == StyleEplanFlat

	emit := func(n *BomTreeNode, isKit bool, sourceKit string) {
		canonical, note := subs.resolve(n.Component)
		parentS := ""
		if len(n.AncestorPath) > 0 {
			parentS = n.AncestorPath[len(n.AncestorPath)-1]
		}
		out = append(out, extractedItem{
			component:         canonical,
			originalComponent: n.Component,
			description:       n.Description,
			size:              n.Size,
			uom:               n.UoM,
			qty:               n.Qty,
			isKit:             isKit,
			substituteApplied: note,
			occurrence: DiffOccurrence{
				RowIndex:          n.RowIndex,
				Level:             n.Level,
				L1Group:           n.L1Group,
				L2Group:           n.L2Group,
				Qty:               n.Qty,
				UoM:               n.UoM,
				ParentSNumber:     parentS,
				SourceKit:         sourceKit,
				AncestorPath:      slices.Clone(n.AncestorPath),
				OriginalComponent: n.Component,
			},
		})
	}

	var walk func(*BomTreeNode, string)
	walk = func(n *BomTreeNode, activeSourceKit string) {
		if isEvalContentNode(n) && scopeMatchesNode(n, opts.Scope, opts.SelectedL2Groups) {
			switch kitMode {
			case KitPreserveEplanL3:
				// Legacy mode: never split EPLAN L3 S-numbers
				if selfIsEplan && n.Level == 3 {
					emit(n, len(n.Children) > 0, "")
					return
				}
				if len(n.Children) > 0 && counterpartEplanSNumbers[n.Component] {
					emit(n, true, "")
					return
				}
			case KitAdaptive:
				// Smart adaptive mode (Pain Point 1 fix):
				// Keep S-numbers intact ONLY when verified identical on both sides in EPLAN-vs-VC
				// (or kit-aware mode); VC-vs-VC and unmatched/modified kits auto-explode to leaves!
				if len(n.Children) > 0 && sharedKits[n.Component] && (selfIsEplan || counterpartEplanSNumbers[n.Component] || opts.Mode == ModeKitAware) {
					emit(n, true, "")
					return
				}
			}

			if opts.Mode == ModeKitAware && len(n.Children) > 0 && sharedKits[n.Component] {
				emit(n, true, "")
				return
			}
			if len(n.Children) == 0 {
				emit(n, false, activeSourceKit)
				return
			}
			// Auto-exploding an unmatched S-number kit: record top exploded kit as provenance
			if activeSourceKit == "" && n.Level == 3 && len(n.Children) > 0 {
				activeSourceKit = n.Component
			}
		}
		for _, ch := range n.Children {
			walk(ch, activeSourceKit)
		}
	}

	for _, r := range bom.Tree {
		walk(r, "")
	}
	return out
}

func withinCableTolerance(uom string, qtyA, qtyB float64, enabled bool, pct, absTol float64) bool {
	if !enabled {
		return false
	}
	u := strings.ToUpper(strings.TrimSpace(uom))
	if u != "M" && u != "CM" {
		return false
	}
	if qtyA <= eps || qtyB <= eps {
		return false
	}
	diff := math.Abs(qtyB - qtyA)
	if absTol > 0 && diff <= absTol+eps {
		return true
	}
	base := math.Max(qtyA, qtyB)
	if pct > 0 && base > eps && (diff/base)*100.0 <= pct+eps {
		return true
	}
	return false
}

func groupMapsEqual(a, b map[string]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || math.Abs(va-vb) > eps {
			return false
		}
	}
	return true
}

// CompareBoms compares BOM A and BOM B using the configured scope, granularity,
// adaptive kit handling, multi-hop substitutes, Masterlist categorization, and cable tolerance.
func CompareBoms(bomA, bomB *ParsedBom, opts ComparisonOptions, catalog CatalogLookup) *ComparisonResult {
	if bomA == nil || bomB == nil {
		return nil
	}
	if opts.Scope == "" {
		opts.Scope = ScopeElectrical
	}
	if opts.Mode == "" {
		opts.Mode = ModeGlobalLeaf
	}
	if opts.KitHandling == "" {
		opts.KitHandling = KitAdaptive
	}

	subs := buildSubResolver(opts.Substitutes, opts.ApplySubstitutes)
	sharedKitSet := buildAdaptiveIntactKits(bomA, bomB, opts.Scope, opts.SelectedL2Groups, subs, opts.Mode == ModeKitAware)
	sharedKitList := make([]string, 0, len(sharedKitSet))
	for code := range sharedKitSet {
		sharedKitList = append(sharedKitList, code)
	}
	slices.Sort(sharedKitList)

	eplanA := collectEplanL3SNumbers(bomA, opts.Scope, opts.SelectedL2Groups)
	eplanB := collectEplanL3SNumbers(bomB, opts.Scope, opts.SelectedL2Groups)

	itemsA := extractItems(bomA, opts, sharedKitSet, eplanB, subs)
	itemsB := extractItems(bomB, opts, sharedKitSet, eplanA, subs)

	type bucket struct {
		key               string
		component         string
		description       string
		size              string
		uom               string
		isKit             bool
		groupKey          string
		qtyA, qtyB        float64
		groupsA, groupsB  map[string]float64
		occA, occB        []DiffOccurrence
		substituteApplied string
	}

	buckets := make(map[string]*bucket)
	ingest := func(items []extractedItem, side byte) {
		for _, it := range items {
			key := it.component
			gk := ""
			if opts.Mode == ModeGroupLeaf {
				key = it.occurrence.L2Group + "::" + it.component
				gk = it.occurrence.L2Group
			}
			b := buckets[key]
			if b == nil {
				b = &bucket{
					key:               key,
					component:         it.component,
					description:       it.description,
					size:              it.size,
					uom:               it.uom,
					isKit:             it.isKit,
					groupKey:          gk,
					groupsA:           make(map[string]float64),
					groupsB:           make(map[string]float64),
					substituteApplied: it.substituteApplied,
				}
				buckets[key] = b
			} else {
				if b.description == "" && it.description != "" {
					b.description = it.description
				}
				if b.size == "" && it.size != "" {
					b.size = it.size
				}
				if b.uom == "" && it.uom != "" {
					b.uom = it.uom
				}
				if it.isKit {
					b.isKit = true
				}
				if b.substituteApplied == "" && it.substituteApplied != "" {
					b.substituteApplied = it.substituteApplied
				}
			}
			if side == 'A' {
				b.qtyA = roundQty(b.qtyA + it.qty)
				b.groupsA[it.occurrence.L2Group] = roundQty(b.groupsA[it.occurrence.L2Group] + it.qty)
				b.occA = append(b.occA, it.occurrence)
			} else {
				b.qtyB = roundQty(b.qtyB + it.qty)
				b.groupsB[it.occurrence.L2Group] = roundQty(b.groupsB[it.occurrence.L2Group] + it.qty)
				b.occB = append(b.occB, it.occurrence)
			}
		}
	}
	ingest(itemsA, 'A')
	ingest(itemsB, 'B')

	rows := make([]DiffRow, 0, len(buckets))
	for _, b := range buckets {
		cat := ClassifyMaterial(b.component, b.description, b.uom, catalog)
		var st DiffStatus
		switch {
		case len(b.occB) == 0:
			st = StatusOnlyA
		case len(b.occA) == 0:
			st = StatusOnlyB
		case math.Abs(b.qtyA-b.qtyB) > eps:
			if cat == CatCable && withinCableTolerance(b.uom, b.qtyA, b.qtyB, opts.EnableCableTol, opts.CableTolerancePct, opts.CableToleranceAbs) {
				st = StatusCableMinor
			} else {
				st = StatusQtyDiff
			}
		case opts.Mode != ModeGroupLeaf && !groupMapsEqual(b.groupsA, b.groupsB):
			st = StatusMoved
		default:
			st = StatusMatch
		}

		gk := b.groupKey
		if opts.Mode != ModeGroupLeaf {
			seen := make(map[string]struct{}, len(b.groupsA)+len(b.groupsB))
			var gs []string
			for g := range b.groupsA {
				seen[g] = struct{}{}
				gs = append(gs, g)
			}
			for g := range b.groupsB {
				if _, ok := seen[g]; !ok {
					gs = append(gs, g)
				}
			}
			slices.Sort(gs)
			gk = strings.Join(gs, ", ")
		}

		var unitPrice float64
		var isRisk bool
		if catalog != nil {
			if cp, ok := catalog.Lookup(b.component); ok {
				unitPrice = cp.SAPPrice
				isRisk = IsRiskySAPStatus(cp.SAPStatus)
			}
		}
		delta := roundQty(b.qtyB - b.qtyA)
		costDelta := roundMoney(delta * unitPrice)

		// Impact score prioritizes high-value core hardware & SAP risks over low-cost consumables
		impact := 0.0
		if st == StatusOnlyA || st == StatusOnlyB || st == StatusQtyDiff {
			switch cat {
			case CatCore:
				impact += 100
			case CatTerminal:
				impact += 40
			case CatCable:
				impact += 30
			case CatConsumable:
				impact += 10
			}
			if isRisk {
				impact += 50
			}
			impact += math.Min(math.Abs(costDelta)/50.0, 200)
		}

		rows = append(rows, DiffRow{
			Key:               b.key,
			Component:         b.component,
			Description:       b.description,
			Size:              b.size,
			UoM:               b.uom,
			Category:          cat,
			IsKit:             b.isKit,
			Status:            st,
			QtyA:              b.qtyA,
			QtyB:              b.qtyB,
			Delta:             delta,
			UnitPrice:         unitPrice,
			CostDelta:         costDelta,
			ImpactScore:       roundMoney(impact),
			GroupKey:          gk,
			GroupsA:           b.groupsA,
			GroupsB:           b.groupsB,
			OccurrencesA:      b.occA,
			OccurrencesB:      b.occB,
			SubstituteApplied: b.substituteApplied,
		})
	}

	slices.SortFunc(rows, func(a, b DiffRow) int {
		if pa, pb := statusPriority[a.Status], statusPriority[b.Status]; pa != pb {
			return pa - pb
		}
		if math.Abs(a.ImpactScore-b.ImpactScore) > eps {
			if a.ImpactScore > b.ImpactScore {
				return -1
			}
			return 1
		}
		if d := math.Abs(b.Delta) - math.Abs(a.Delta); math.Abs(d) > eps {
			if d > 0 {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Component, b.Component)
	})

	// Per-L2 group matrix across full scope (unfiltered by SelectedL2Groups)
	grpOpts := opts
	grpOpts.SelectedL2Groups = nil
	allShared := buildAdaptiveIntactKits(bomA, bomB, grpOpts.Scope, nil, subs, grpOpts.Mode == ModeKitAware)
	allEplanA := collectEplanL3SNumbers(bomA, grpOpts.Scope, nil)
	allEplanB := collectEplanL3SNumbers(bomB, grpOpts.Scope, nil)
	allItemsA := extractItems(bomA, grpOpts, allShared, allEplanB, subs)
	allItemsB := extractItems(bomB, grpOpts, allShared, allEplanA, subs)

	type l2Meta struct {
		isElec bool
		desc   string
	}
	l2Metas := make(map[string]l2Meta)
	grpSumA := make(map[string]L2GroupSummary)
	grpSumB := make(map[string]L2GroupSummary)
	for _, g := range bomA.L2Groups {
		grpSumA[g.Code] = g
		if opts.Scope == ScopeElectrical && !g.IsElectrical {
			continue
		}
		if opts.Scope == ScopeMechanical && g.IsElectrical {
			continue
		}
		l2Metas[g.Code] = l2Meta{isElec: g.IsElectrical, desc: g.Description}
	}
	for _, g := range bomB.L2Groups {
		grpSumB[g.Code] = g
		if opts.Scope == ScopeElectrical && !g.IsElectrical {
			continue
		}
		if opts.Scope == ScopeMechanical && g.IsElectrical {
			continue
		}
		if _, exists := l2Metas[g.Code]; !exists {
			l2Metas[g.Code] = l2Meta{isElec: g.IsElectrical, desc: g.Description}
		}
	}

	codes := make([]string, 0, len(l2Metas))
	for c := range l2Metas {
		codes = append(codes, c)
	}
	slices.SortFunc(codes, func(a, b string) int {
		ma, mb := l2Metas[a], l2Metas[b]
		return compareL2Order(a, ma.desc, ma.isElec, b, mb.desc, mb.isElec, opts.CustomGroupMapping)
	})

	groupSummaries := make([]GroupComparisonSummary, 0, len(codes))
	for _, code := range codes {
		meta := l2Metas[code]
		info := ResolveL2GroupInfo(code, meta.desc, opts.CustomGroupMapping)
		mA := make(map[string]float64)
		mB := make(map[string]float64)
		leafA, leafB := 0, 0
		for _, it := range allItemsA {
			if it.occurrence.L2Group == code {
				leafA++
				mA[it.component] = roundQty(mA[it.component] + it.qty)
			}
		}
		for _, it := range allItemsB {
			if it.occurrence.L2Group == code {
				leafB++
				mB[it.component] = roundQty(mB[it.component] + it.qty)
			}
		}
		allC := make(map[string]struct{}, len(mA)+len(mB))
		for c := range mA {
			allC[c] = struct{}{}
		}
		for c := range mB {
			allC[c] = struct{}{}
		}
		exact, diff, onlyA, onlyB := 0, 0, 0, 0
		for c := range allC {
			qa, hasA := mA[c]
			qb, hasB := mB[c]
			switch {
			case hasA && !hasB:
				onlyA++
			case !hasA && hasB:
				onlyB++
			case math.Abs(qa-qb) <= eps:
				exact++
			default:
				diff++
			}
		}
		groupSummaries = append(groupSummaries, GroupComparisonSummary{
			Code:            code,
			Location:        info.Location,
			LocationFamily:  info.LocationFamily,
			LabelZh:         info.LabelZh,
			LeafRowsA:       leafA,
			LeafRowsB:       leafB,
			UniqueA:         len(mA),
			UniqueB:         len(mB),
			SNumbersA:       grpSumA[code].SNumberCount,
			SNumbersB:       grpSumB[code].SNumberCount,
			ExactMatchCount: exact,
			DiffCount:       diff,
			OnlyACount:      onlyA,
			OnlyBCount:      onlyB,
		})
	}

	var stats DiffSummaryStats
	stats.TotalUnique = len(rows)
	stats.LeafRowsA = len(itemsA)
	stats.LeafRowsB = len(itemsB)
	for _, r := range rows {
		switch r.Status {
		case StatusMatch:
			stats.MatchCount++
		case StatusMoved:
			stats.MovedCount++
		case StatusCableMinor:
			stats.CableMinorCount++
		case StatusQtyDiff:
			stats.QtyDiffCount++
		case StatusOnlyA:
			stats.OnlyACount++
		case StatusOnlyB:
			stats.OnlyBCount++
		}
		if r.Category == CatCore && (r.Status == StatusQtyDiff || r.Status == StatusOnlyA || r.Status == StatusOnlyB) {
			stats.CoreDiffCount++
		}
	}
	if stats.TotalUnique > 0 {
		stats.MatchRate = math.Round(float64(stats.MatchCount+stats.MovedCount+stats.CableMinorCount)/float64(stats.TotalUnique)*1000) / 10
	} else {
		stats.MatchRate = 100
	}

	return &ComparisonResult{
		Options:           opts,
		MetaA:             bomA.Meta,
		MetaB:             bomB.Meta,
		SourceStyleA:      bomA.SourceStyle,
		SourceStyleB:      bomB.SourceStyle,
		Summary:           stats,
		GroupSummaries:    groupSummaries,
		Rows:              rows,
		SharedKitSNumbers: sharedKitList,
	}
}

// ReallocateToTemplate reallocates Source BOM items onto Template BOM's hierarchy using
// a 3-pass location-aware algorithm:
//   - Pass 1: Strict same L2 group
//   - Pass 1.5: Same Location Family (e.g. I031* <-> E031*, E_0472X <-> E_0471X)
//   - Pass 2: Cross-cabinet whole-machine pool
// And with KitAdaptive (default), single-sided unmatched S-numbers auto-explode with provenance.
func ReallocateToTemplate(
	templateBom, sourceBom *ParsedBom,
	templateSide string,
	opts ReallocationOptions,
	catalog CatalogLookup,
) *ReallocationResult {
	if templateBom == nil || sourceBom == nil {
		return nil
	}
	if opts.Scope == "" {
		opts.Scope = ScopeElectrical
	}
	if opts.KitHandling == "" {
		opts.KitHandling = KitAdaptive
	}

	subs := buildSubResolver(opts.Substitutes, opts.ApplySubstitutes)
	scopeOK := func(isElec bool) bool {
		if opts.Scope == ScopeElectrical {
			return isElec
		}
		if opts.Scope == ScopeMechanical {
			return !isElec
		}
		return true
	}

	// Collect verified identical shared kits for KitAdaptive (ONLY active when at least one side
	// is StyleEplanFlat; in VC-vs-VC comparisons, L3 S-numbers expand to leaves so internal diffs
	// inside shared S-numbers are never masked).
	sharedParents := buildAdaptiveIntactKits(templateBom, sourceBom, opts.Scope, nil, subs, false)

	sourceIsEplan := sourceBom.SourceStyle == StyleEplanFlat
	templateIsEplan := templateBom.SourceStyle == StyleEplanFlat
	eplanTplSNumbers := collectEplanL3SNumbers(templateBom, opts.Scope, nil)

	// Map each L2 group code to its enriched description (inheriting L1 unit description when L2 is generic)
	l2DescMap := make(map[string]string, len(templateBom.L2Groups)+len(sourceBom.L2Groups))
	for _, g := range sourceBom.L2Groups {
		if g.Description != "" {
			l2DescMap[g.Code] = g.Description
		}
	}
	for _, g := range templateBom.L2Groups {
		if g.Description != "" {
			l2DescMap[g.Code] = g.Description
		}
	}

	type poolEntry struct {
		id                 string
		l2Group            string
		l2Family           string
		l1Group            string
		isElectrical       bool
		rowIndex           int
		level              int
		component          string
		canonicalComponent string
		description        string
		size               string
		uom                string
		originalQty        float64
		remainingQty       float64
		usedQty            float64
		sourceKit          string
		children           []*BomTreeNode
	}

	poolByCanonical := make(map[string][]*poolEntry)
	type l2MetaInfo struct {
		l1Group      string
		desc         string
		isElectrical bool
		rowIndex     int
	}
	sourceL2Meta := make(map[string]l2MetaInfo)
	sourceIntactKits := make(map[string]bool)

	isGroupSectionNode := func(n *BomTreeNode) bool {
		if n.Level == 1 && n.L2Group == n.Component {
			return true
		}
		if n.Level == 2 && n.L2Group != n.L1Group {
			return true
		}
		return false
	}

	var collectSource func(*BomTreeNode, string)
	collectSource = func(n *BomTreeNode, activeKit string) {
		if isGroupSectionNode(n) && scopeOK(n.IsElectrical) {
			if _, exists := sourceL2Meta[n.Component]; !exists {
				sourceL2Meta[n.Component] = l2MetaInfo{
					l1Group:      n.L1Group,
					desc:         firstNonEmpty(l2DescMap[n.Component], n.Description),
					isElectrical: n.IsElectrical,
					rowIndex:     n.RowIndex,
				}
			}
		}

		isIntactUnit := false
		if n.Level >= 3 && n.L2Group != "" && scopeOK(n.IsElectrical) {
			switch opts.KitHandling {
			case KitPreserveEplanL3:
				isIntactUnit = sourceIsEplan && n.Level == 3
			case KitAdaptive:
				// Only keep S-numbers intact when EPLAN-vs-VC AND verified identical on both sides
				isIntactUnit = len(n.Children) > 0 && sharedParents[n.Component] && (sourceIsEplan || eplanTplSNumbers[n.Component])
			case KitFullExplode:
				isIntactUnit = false
			}
		}
		isLeaf := isEvalContentNode(n) && len(n.Children) == 0 && n.L2Group != "" && scopeOK(n.IsElectrical)

		if isIntactUnit || isLeaf {
			if isIntactUnit && len(n.Children) > 0 {
				sourceIntactKits[n.Component] = true
			}
			canonical, _ := subs.resolve(n.Component)
			info := ResolveL2GroupInfo(n.L2Group, firstNonEmpty(l2DescMap[n.L2Group], sourceL2Meta[n.L2Group].desc), opts.CustomGroupMapping)
			var kids []*BomTreeNode
			if isIntactUnit {
				kids = n.Children
			}
			entry := &poolEntry{
				id:                 fmt.Sprintf("src-%d", n.RowIndex),
				l2Group:            n.L2Group,
				l2Family:           info.LocationFamily,
				l1Group:            n.L1Group,
				isElectrical:       n.IsElectrical,
				rowIndex:           n.RowIndex,
				level:              n.Level,
				component:          n.Component,
				canonicalComponent: canonical,
				description:        n.Description,
				size:               n.Size,
				uom:                n.UoM,
				originalQty:        n.Qty,
				remainingQty:       n.Qty,
				sourceKit:          activeKit,
				children:           kids,
			}
			poolByCanonical[canonical] = append(poolByCanonical[canonical], entry)
			if isIntactUnit {
				return
			}
		}
		nextKit := activeKit
		if nextKit == "" && n.Level == 3 && len(n.Children) > 0 {
			nextKit = n.Component
		}
		for _, ch := range n.Children {
			collectSource(ch, nextKit)
		}
	}
	for _, r := range sourceBom.Tree {
		collectSource(r, "")
	}

	templateL2Map := make(map[string]*ReallocatedNode)
	var templateLeaves []*ReallocatedNode

	var cloneNode func(*BomTreeNode, bool) *ReallocatedNode
	cloneNode = func(n *BomTreeNode, insideBundled bool) *ReallocatedNode {
		canonical, note := subs.resolve(n.Component)
		isIntact := false
		if !insideBundled && len(n.Children) > 0 {
			switch opts.KitHandling {
			case KitPreserveEplanL3:
				isIntact = (templateIsEplan && n.Level == 3) || (!templateIsEplan && n.Level >= 3 && sourceIntactKits[n.Component])
			case KitAdaptive:
				isIntact = n.Level >= 3 && sourceIntactKits[n.Component]
			}
		}

		kids := make([]*ReallocatedNode, len(n.Children))
		for i, ch := range n.Children {
			kids[i] = cloneNode(ch, insideBundled || isIntact)
		}

		isEval := !insideBundled && (isIntact || (isEvalContentNode(n) && len(kids) == 0))
		status := ReallocGroupParent
		need := 0.0
		shortage := 0.0
		leafCnt := 0
		if insideBundled {
			status = ReallocBundledChild
			need = n.Qty
		} else if isEval {
			status = ReallocMissing
			need = n.Qty
			shortage = n.Qty
			leafCnt = 1
		}

		cloned := &ReallocatedNode{
			BomTreeNode:        *n,
			CanonicalComponent: canonical,
			ReallocStatus:      status,
			IsIntactSNumber:    isIntact,
			Category:           ClassifyMaterial(canonical, n.Description, n.UoM, catalog),
			NeedQty:            need,
			ShortageQty:        shortage,
			SubstituteApplied:  note,
			SubtreeLeafCount:   leafCnt,
			Children:           kids,
		}
		if isEval {
			templateLeaves = append(templateLeaves, cloned)
		}
		return cloned
	}

	var collectTemplateL2 func(*BomTreeNode)
	collectTemplateL2 = func(n *BomTreeNode) {
		if isGroupSectionNode(n) && scopeOK(n.IsElectrical) {
			key := n.Component
			if _, exists := templateL2Map[key]; exists {
				key = fmt.Sprintf("%s#%d", n.Component, n.RowIndex)
			}
			if n.Level == 1 && n.L2Group == n.Component {
				// Synthetic L1 group: only clone direct leaves belonging to this L1;
				// any real L2 sub-groups underneath are visited separately below.
				synth := *n
				var directOrig []*BomTreeNode
				for _, ch := range n.Children {
					if ch.L2Group == n.Component {
						directOrig = append(directOrig, ch)
					}
				}
				synth.Children = directOrig
				templateL2Map[key] = cloneNode(&synth, false)
			} else {
				templateL2Map[key] = cloneNode(n, false)
				return
			}
		}
		for _, ch := range n.Children {
			collectTemplateL2(ch)
		}
	}
	for _, r := range templateBom.Tree {
		collectTemplateL2(r)
	}

	// Cache location families for template L2 groups
	tplFamilies := make(map[string]string, len(templateL2Map))
	for _, n := range templateL2Map {
		info := ResolveL2GroupInfo(n.Component, n.Description, opts.CustomGroupMapping)
		tplFamilies[n.Component] = info.LocationFamily
	}

	type allocPass int
	const (
		passSameSNumber allocPass = iota
		passSameGroup
		passSameFamily
		passCrossGroup
	)

	leafTopKit := func(leaf *ReallocatedNode) string {
		if len(leaf.AncestorPath) >= 3 {
			return leaf.AncestorPath[2]
		}
		return ""
	}

	allocateFromPool := func(leaf *ReallocatedNode, pass allocPass) {
		remNeed := roundQty(leaf.NeedQty - leaf.AllocatedQty)
		if remNeed <= eps {
			return
		}
		candidates := poolByCanonical[leaf.CanonicalComponent]
		if len(candidates) == 0 {
			return
		}
		leafFam := tplFamilies[leaf.L2Group]
		if leafFam == "" {
			leafFam = ResolveL2GroupInfo(leaf.L2Group, "", opts.CustomGroupMapping).LocationFamily
		}
		topKit := ""
		if pass == passSameSNumber {
			topKit = leafTopKit(leaf)
			if topKit == "" {
				return
			}
		}
		for _, entry := range candidates {
			if entry.remainingQty <= eps {
				continue
			}
			sameGroup := entry.l2Group == leaf.L2Group
			sameFamily := !sameGroup && leafFam != "" && entry.l2Family == leafFam
			switch pass {
			case passSameSNumber:
				if !sameGroup || entry.sourceKit != topKit {
					continue
				}
			case passSameGroup:
				if !sameGroup {
					continue
				}
			case passSameFamily:
				if !sameFamily {
					continue
				}
			case passCrossGroup:
				// Any remaining candidate
			}

			take := roundQty(math.Min(remNeed, entry.remainingQty))
			if take <= eps {
				continue
			}
			entry.remainingQty = roundQty(entry.remainingQty - take)
			entry.usedQty = roundQty(entry.usedQty + take)
			leaf.AllocatedQty = roundQty(leaf.AllocatedQty + take)
			remNeed = roundQty(remNeed - take)
			leaf.Sources = append(leaf.Sources, ReallocSourceRef{
				SourceL2:          entry.l2Group,
				SourceRowIndex:    entry.rowIndex,
				AllocatedQty:      take,
				IsSameFamily:      sameFamily,
				IsCrossGroup:      !sameGroup && !sameFamily,
				OriginalComponent: entry.component,
				SourceKit:         entry.sourceKit,
			})
			if remNeed <= eps {
				break
			}
		}
	}

	// Pass 0: Exact same L2 group + same parent S-number (pinpoints the exact culprit S-number in VC-vs-VC diffs)
	for _, leaf := range templateLeaves {
		allocateFromPool(leaf, passSameSNumber)
	}
	// Pass 1: Strict same L2 group
	for _, leaf := range templateLeaves {
		allocateFromPool(leaf, passSameGroup)
	}
	// Pass 1.5: Same Location Family (e.g. I031* <-> E031*, E_0472X <-> E_0471X)
	if opts.AllowSameFamily || opts.AllowCrossGroup {
		for _, leaf := range templateLeaves {
			allocateFromPool(leaf, passSameFamily)
		}
	}
	// Pass 2: Cross-cabinet whole-machine reallocation
	if opts.AllowCrossGroup {
		for _, leaf := range templateLeaves {
			allocateFromPool(leaf, passCrossGroup)
		}
	}

	var sum ReallocationSummary
	sum.TotalTemplateLeaves = len(templateLeaves)
	for _, leaf := range templateLeaves {
		leaf.ShortageQty = roundQty(math.Max(0, leaf.NeedQty-leaf.AllocatedQty))
		if leaf.ShortageQty <= eps {
			hasCross, hasFam := false, false
			for _, src := range leaf.Sources {
				if src.IsCrossGroup {
					hasCross = true
				} else if src.IsSameFamily {
					hasFam = true
				}
			}
			switch {
			case hasCross:
				leaf.ReallocStatus = ReallocCrossGroup
				sum.CrossGroupFullCount++
			case hasFam:
				leaf.ReallocStatus = ReallocSameFamily
				sum.SameFamilyFullCount++
			default:
				leaf.ReallocStatus = ReallocSameGroup
				sum.SameGroupFullCount++
			}
		} else if leaf.AllocatedQty > eps {
			if leaf.Category == CatCable && withinCableTolerance(leaf.UoM, leaf.NeedQty, leaf.AllocatedQty, opts.EnableCableTol, opts.CableTolerancePct, opts.CableToleranceAbs) {
				leaf.ReallocStatus = ReallocCableMinor
				sum.CableMinorCount++
			} else {
				leaf.ReallocStatus = ReallocPartialShortage
				sum.ShortageRowCount++
			}
		} else {
			leaf.ReallocStatus = ReallocMissing
			sum.ShortageRowCount++
			sum.MissingRowCount++
		}
	}

	// Bottom-up rollup for parent S-numbers and L2 groups
	var rollup func(*ReallocatedNode)
	rollup = func(n *ReallocatedNode) {
		if n.ReallocStatus == ReallocBundledChild {
			n.SubtreeLeafCount = 0
			n.SubtreeFullMatchCount = 0
			n.SubtreeSameFamilyCount = 0
			n.SubtreeCrossGroupCount = 0
			n.SubtreeShortageCount = 0
			for _, ch := range n.Children {
				rollup(ch)
			}
			return
		}
		if n.IsIntactSNumber || (isEvalContentNode(&n.BomTreeNode) && len(n.Children) == 0) {
			n.SubtreeLeafCount = 1
			n.SubtreeFullMatchCount = 0
			n.SubtreeSameFamilyCount = 0
			n.SubtreeCrossGroupCount = 0
			n.SubtreeShortageCount = 0
			switch n.ReallocStatus {
			case ReallocSameGroup, ReallocCableMinor:
				n.SubtreeFullMatchCount = 1
			case ReallocSameFamily:
				n.SubtreeFullMatchCount = 1
				n.SubtreeSameFamilyCount = 1
			case ReallocCrossGroup:
				n.SubtreeFullMatchCount = 1
				n.SubtreeCrossGroupCount = 1
			case ReallocPartialShortage, ReallocMissing:
				n.SubtreeShortageCount = 1
			}
			for _, ch := range n.Children {
				rollup(ch)
			}
			return
		}
		leaves, full, fam, cross, short := 0, 0, 0, 0, 0
		for _, ch := range n.Children {
			rollup(ch)
			leaves += ch.SubtreeLeafCount
			full += ch.SubtreeFullMatchCount
			fam += ch.SubtreeSameFamilyCount
			cross += ch.SubtreeCrossGroupCount
			short += ch.SubtreeShortageCount
		}
		n.SubtreeLeafCount = leaves
		n.SubtreeFullMatchCount = full
		n.SubtreeSameFamilyCount = fam
		n.SubtreeCrossGroupCount = cross
		n.SubtreeShortageCount = short
	}
	for _, l2 := range templateL2Map {
		rollup(l2)
	}

	// Group leftover surplus pool items by original Source L2 group
	surplusByL2 := make(map[string][]SurplusItem)
	for _, entries := range poolByCanonical {
		for _, e := range entries {
			if e.remainingQty <= eps {
				continue
			}
			sum.SurplusItemCount++
			item := SurplusItem{
				ID:                 e.id,
				L2Group:            e.l2Group,
				RowIndex:           e.rowIndex,
				Level:              e.level,
				Component:          e.component,
				CanonicalComponent: e.canonicalComponent,
				Description:        e.description,
				Size:               e.size,
				UoM:                e.uom,
				OriginalQty:        e.originalQty,
				SurplusQty:         e.remainingQty,
				IsCompletelyExtra:  e.usedQty <= eps,
				Category:           ClassifyMaterial(e.canonicalComponent, e.description, e.uom, catalog),
				SourceKit:          e.sourceKit,
				Children:           e.children,
			}
			surplusByL2[e.l2Group] = append(surplusByL2[e.l2Group], item)
		}
	}
	for l2 := range surplusByL2 {
		list := surplusByL2[l2]
		slices.SortFunc(list, func(a, b SurplusItem) int {
			if a.IsCompletelyExtra != b.IsCompletelyExtra {
				if a.IsCompletelyExtra {
					return -1
				}
				return 1
			}
			ca, cb := 1, 1
			if a.Category == CatCore {
				ca = 0
			}
			if b.Category == CatCore {
				cb = 0
			}
			if ca != cb {
				return ca - cb
			}
			return a.RowIndex - b.RowIndex
		})
		surplusByL2[l2] = list
	}

	keySet := make(map[string]struct{}, len(templateL2Map)+len(sourceL2Meta))
	var allKeys []string
	for k := range templateL2Map {
		keySet[k] = struct{}{}
		allKeys = append(allKeys, k)
	}
	for k := range sourceL2Meta {
		if _, ok := keySet[k]; !ok {
			allKeys = append(allKeys, k)
		}
	}
	slices.SortFunc(allKeys, func(ka, kb string) int {
		ta, tb := templateL2Map[ka], templateL2Map[kb]
		sa, hasSA := sourceL2Meta[ka]
		sb, hasSB := sourceL2Meta[kb]
		codeA, descA, elecA := ka, "", IsElectricalL2Code(ka, "")
		if ta != nil {
			codeA, descA, elecA = ta.Component, ta.Description, ta.IsElectrical
		} else if hasSA {
			descA, elecA = sa.desc, sa.isElectrical
		}
		codeB, descB, elecB := kb, "", IsElectricalL2Code(kb, "")
		if tb != nil {
			codeB, descB, elecB = tb.Component, tb.Description, tb.IsElectrical
		} else if hasSB {
			descB, elecB = sb.desc, sb.isElectrical
		}
		return compareL2Order(codeA, descA, elecA, codeB, descB, elecB, opts.CustomGroupMapping)
	})

	sections := make([]ReallocatedL2Section, 0, len(allKeys))
	for _, key := range allKeys {
		tNode := templateL2Map[key]
		sMeta := sourceL2Meta[key]
		l2Code := key
		l1Group := sMeta.l1Group
		desc := sMeta.desc
		isElec := sMeta.isElectrical
		if tNode != nil {
			l2Code = tNode.Component
			l1Group = tNode.L1Group
			desc = firstNonEmpty(l2DescMap[l2Code], tNode.Description)
			isElec = tNode.IsElectrical
		} else {
			desc = firstNonEmpty(l2DescMap[l2Code], desc)
		}
		info := ResolveL2GroupInfo(l2Code, desc, opts.CustomGroupMapping)
		surplus := surplusByL2[l2Code]
		leafCnt, fullCnt, famCnt, crossCnt, shortCnt := 0, 0, 0, 0, 0
		if tNode != nil {
			leafCnt = tNode.SubtreeLeafCount
			fullCnt = tNode.SubtreeFullMatchCount
			famCnt = tNode.SubtreeSameFamilyCount
			crossCnt = tNode.SubtreeCrossGroupCount
			shortCnt = tNode.SubtreeShortageCount
		}
		sameCnt := max(fullCnt-famCnt-crossCnt, 0)
		sections = append(sections, ReallocatedL2Section{
			Key:                 key,
			L1Group:             l1Group,
			L2Code:              l2Code,
			LabelZh:             info.LabelZh,
			Location:            info.Location,
			LocationFamily:      info.LocationFamily,
			IsElectrical:        isElec,
			TemplateNode:        tNode,
			SurplusItems:        surplus,
			LeafCount:           leafCnt,
			SameGroupFullCount:  sameCnt,
			SameFamilyFullCount: famCnt,
			CrossGroupFullCount: crossCnt,
			ShortageCount:       shortCnt,
			SurplusCount:        len(surplus),
		})
	}

	if sum.TotalTemplateLeaves > 0 {
		fulfilled := sum.SameGroupFullCount + sum.SameFamilyFullCount + sum.CrossGroupFullCount + sum.CableMinorCount
		sum.FulfillmentRate = math.Round(float64(fulfilled)/float64(sum.TotalTemplateLeaves)*1000) / 10
	} else {
		sum.FulfillmentRate = 100
	}

	return &ReallocationResult{
		TemplateSide: templateSide,
		TemplateMeta: templateBom.Meta,
		SourceMeta:   sourceBom.Meta,
		Sections:     sections,
		Summary:      sum,
	}
}

var reRealMaterial = regexp.MustCompile(`^\d{5,}(\.\d+)?$`)

// IsRealMaterialNumber checks strict material numbers (pure digits >= 5 or legacy dotted digits).
func IsRealMaterialNumber(v string) bool {
	return reRealMaterial.MatchString(strings.TrimSpace(v))
}

// IsRiskySAPStatus reports whether an SAP plant status indicates discontinued, frozen, or blocked.
func IsRiskySAPStatus(code string) bool {
	switch strings.TrimSpace(code) {
	case "97", "98", "99", "01":
		return true
	default:
		return false
	}
}

// SAPStatusLabel returns a concise human label for an SAP material status code.
func SAPStatusLabel(code string) (label string, severity string) {
	switch strings.TrimSpace(code) {
	case "50":
		return "50 在用", "ok"
	case "95":
		return "95 文档", "info"
	case "01":
		return "01 未释放", "warn"
	case "97":
		return "97 冻结", "warn"
	case "98":
		return "98 停产待换", "danger"
	case "99":
		return "99 已停用", "danger"
	default:
		if strings.TrimSpace(code) == "" {
			return "", ""
		}
		return "状态 " + strings.TrimSpace(code), "warn"
	}
}

// BuildSAPAutoSubstitutes discovers SAP Old-Material and Follow-Up substitution chains
// connecting materials present across BOM A and BOM B (supports multi-hop chains via CatalogLookup).
func BuildSAPAutoSubstitutes(catalog CatalogLookup, bomA, bomB *ParsedBom, scope ComparisonScope) ([]SubstituteRule, []DetectedSapLink) {
	if catalog == nil || bomA == nil || bomB == nil {
		return nil, nil
	}
	collect := func(b *ParsedBom) map[string]bool {
		set := make(map[string]bool)
		var walk func(*BomTreeNode)
		walk = func(n *BomTreeNode) {
			if isEvalContentNode(n) && scopeMatchesNode(n, scope, nil) {
				set[n.Component] = true
			}
			for _, ch := range n.Children {
				walk(ch)
			}
		}
		for _, r := range b.Tree {
			walk(r)
		}
		return set
	}
	codesA := collect(bomA)
	codesB := collect(bomB)
	all := make(map[string]bool, len(codesA)+len(codesB))
	for c := range codesA {
		all[c] = true
	}
	for c := range codesB {
		all[c] = true
	}

	seen := make(map[string]bool)
	var rules []SubstituteRule
	var links []DetectedSapLink

	register := func(from, to, rel string) {
		if from == "" || to == "" || from == to {
			return
		}
		if !IsRealMaterialNumber(from) || !IsRealMaterialNumber(to) {
			return
		}
		cross := (codesA[from] && codesB[to]) || (codesB[from] && codesA[to])
		if !cross {
			return
		}
		key := from + "->" + to
		if seen[key] {
			return
		}
		seen[key] = true
		pFrom, _ := catalog.Lookup(from)
		pTo, _ := catalog.Lookup(to)
		lblFrom := firstNonEmpty(pFrom.Spec, from)
		lblTo := firstNonEmpty(pTo.Spec, to)
		note := fmt.Sprintf("SAP 后继替代 (%s → %s)", lblFrom, lblTo)
		if rel == "old_to_new" {
			note = fmt.Sprintf("SAP 旧料号映射 (%s → %s)", lblFrom, lblTo)
		}
		links = append(links, DetectedSapLink{
			FromMaterial: from,
			ToMaterial:   to,
			Relation:     rel,
			InSideA:      codesA[from] || codesA[to],
			InSideB:      codesB[from] || codesB[to],
			Note:         note,
		})
		rules = append(rules, SubstituteRule{
			FromMaterial: from,
			ToMaterial:   to,
			Note:         note,
			Source:       "sap",
			Enabled:      true,
		})
	}

	// Support 1-hop AND 2-hop chains through catalog (A -> mid -> B where mid is only in SAP catalog)
	for code := range all {
		part, ok := catalog.Lookup(code)
		if !ok {
			continue
		}
		if old := strings.TrimSpace(part.SAPOldNo); old != "" {
			if all[old] {
				register(old, code, "old_to_new")
			} else if IsRealMaterialNumber(old) {
				if mid, ok2 := catalog.Lookup(old); ok2 && mid.SAPOldNo != "" && all[strings.TrimSpace(mid.SAPOldNo)] {
					register(strings.TrimSpace(mid.SAPOldNo), code, "old_to_new")
				}
			}
		}
		if fu := strings.TrimSpace(part.SAPFollowUp); IsRealMaterialNumber(fu) {
			if all[fu] {
				register(code, fu, "follow_up")
			} else if mid, ok2 := catalog.Lookup(fu); ok2 && IsRealMaterialNumber(mid.SAPFollowUp) && all[strings.TrimSpace(mid.SAPFollowUp)] {
				register(code, strings.TrimSpace(mid.SAPFollowUp), "follow_up")
			}
		}
	}

	slices.SortFunc(links, func(a, b DetectedSapLink) int { return strings.Compare(a.FromMaterial, b.FromMaterial) })
	slices.SortFunc(rules, func(a, b SubstituteRule) int { return strings.Compare(a.FromMaterial, b.FromMaterial) })
	return rules, links
}

var reTokenSplit = regexp.MustCompile(`[^a-z0-9]+`)

func normalizedTokens(s string) map[string]bool {
	out := make(map[string]bool)
	for _, tok := range reTokenSplit.Split(strings.ToLower(s), -1) {
		if len(tok) >= 2 {
			out[tok] = true
		}
	}
	return out
}

func tokenJaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func cleanSpecCode(s string) string {
	return reTokenSplit.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
}

// SuggestSuspectPairs inspects remaining Only-A and Only-B rows and uses Masterlist's
// normalized Manufacturer, Spec/OrderNo, EPLAN Heading, and Description tokens to suggest
// probable part-number replacements (Pain Point 4 killer feature).
func SuggestSuspectPairs(result *ComparisonResult, catalog CatalogLookup) []SuspectPair {
	if result == nil {
		return nil
	}
	var onlyA, onlyB []DiffRow
	for _, r := range result.Rows {
		if r.Status == StatusOnlyA {
			onlyA = append(onlyA, r)
		} else if r.Status == StatusOnlyB {
			onlyB = append(onlyB, r)
		}
	}
	if len(onlyA) == 0 || len(onlyB) == 0 {
		return nil
	}

	type enrichedRow struct {
		row       DiffRow
		part      CatalogPart
		hasPart   bool
		mfrLow    string
		specClean string
		ordClean  string
		headLow   string
		tokens    map[string]bool
	}
	enrich := func(rows []DiffRow) []enrichedRow {
		out := make([]enrichedRow, len(rows))
		for i, r := range rows {
			var cp CatalogPart
			var ok bool
			if catalog != nil {
				cp, ok = catalog.Lookup(r.Component)
			}
			tokSrc := r.Description + " " + r.Size + " " + cp.Spec + " " + cp.EplanHeading + " " + cp.EplanTech
			out[i] = enrichedRow{
				row:       r,
				part:      cp,
				hasPart:   ok,
				mfrLow:    strings.ToLower(strings.TrimSpace(cp.Manufacturer)),
				specClean: cleanSpecCode(cp.Spec),
				ordClean:  cleanSpecCode(cp.OrderNo),
				headLow:   strings.ToLower(strings.TrimSpace(cp.EplanHeading)),
				tokens:    normalizedTokens(tokSrc),
			}
		}
		return out
	}

	eA := enrich(onlyA)
	eB := enrich(onlyB)

	type cand struct {
		ia, ib int
		pair   SuspectPair
	}
	var cands []cand
	for ia, a := range eA {
		for ib, b := range eB {
			// Require compatible UoM when both present
			if a.row.UoM != "" && b.row.UoM != "" && !strings.EqualFold(a.row.UoM, b.row.UoM) {
				continue
			}
			// Require compatible category
			if a.row.Category != b.row.Category {
				continue
			}

			score := 0.0
			var reasons []string

			// 1. Exact spec/model or order number match across different internal part numbers!
			if a.specClean != "" && len(a.specClean) >= 4 && a.specClean == b.specClean {
				score += 55
				reasons = append(reasons, "型号一致 "+a.part.Spec)
			} else if a.ordClean != "" && len(a.ordClean) >= 4 && a.ordClean == b.ordClean {
				score += 55
				reasons = append(reasons, "订货号一致 "+a.part.OrderNo)
			} else if a.specClean != "" && b.specClean != "" && len(a.specClean) >= 5 && len(b.specClean) >= 5 {
				// Prefix match on model family (e.g. 3RT20161BB41 vs 3RT20162BB41)
				minL := min(len(a.specClean), len(b.specClean))
				pref := 0
				for pref < minL && a.specClean[pref] == b.specClean[pref] {
					pref++
				}
				if pref >= 5 && float64(pref)/float64(max(len(a.specClean), len(b.specClean))) >= 0.65 {
					score += 36
					reasons = append(reasons, "同系列型号")
				}
			}

			// 2. Normalized brand match
			mfrDisp := ""
			if a.mfrLow != "" && a.mfrLow == b.mfrLow && a.mfrLow != "unknown" && a.mfrLow != "s号" {
				score += 20
				mfrDisp = a.part.Manufacturer
				reasons = append(reasons, "同品牌 "+a.part.Manufacturer)
			} else if a.mfrLow != "" && b.mfrLow != "" && a.mfrLow != b.mfrLow {
				// Different known brands: penalize unless exact model/spec matched
				score -= 10
			}

			// 3. EPLAN heading match
			if a.headLow != "" && a.headLow == b.headLow {
				score += 15
				reasons = append(reasons, "同类 "+a.part.EplanHeading)
			}

			// 4. Token Jaccard similarity on description + size + tech params
			jac := tokenJaccard(a.tokens, b.tokens)
			if jac >= 0.35 {
				score += jac * 35
				if len(reasons) == 0 || jac >= 0.55 {
					reasons = append(reasons, fmt.Sprintf("参数相似度 %.0f%%", jac*100))
				}
			}

			// 5. Same quantity bonus
			if math.Abs(a.row.QtyA-b.row.QtyB) <= eps {
				score += 12
				reasons = append(reasons, fmt.Sprintf("数量相同(%g)", a.row.QtyA))
			}

			if score < 58 {
				continue
			}
			if score > 99 {
				score = 99
			}
			cands = append(cands, cand{
				ia: ia, ib: ib,
				pair: SuspectPair{
					CompA:        a.row.Component,
					DescA:        firstNonEmpty(a.part.Spec, a.row.Description),
					QtyA:         a.row.QtyA,
					CompB:        b.row.Component,
					DescB:        firstNonEmpty(b.part.Spec, b.row.Description),
					QtyB:         b.row.QtyB,
					UoM:          firstNonEmpty(a.row.UoM, b.row.UoM),
					Manufacturer: mfrDisp,
					Score:        math.Round(score),
					Reason:       strings.Join(reasons, " · "),
				},
			})
		}
	}

	// Greedy 1-to-1 best pairing sorted by score descending
	slices.SortFunc(cands, func(x, y cand) int {
		if x.pair.Score != y.pair.Score {
			if x.pair.Score > y.pair.Score {
				return -1
			}
			return 1
		}
		return strings.Compare(x.pair.CompA, y.pair.CompA)
	})
	usedA := make(map[int]bool)
	usedB := make(map[int]bool)
	var pairs []SuspectPair
	for _, c := range cands {
		if usedA[c.ia] || usedB[c.ib] {
			continue
		}
		usedA[c.ia] = true
		usedB[c.ib] = true
		pairs = append(pairs, c.pair)
		if len(pairs) >= 30 {
			break
		}
	}
	return pairs
}

// BuildHealthReport calculates BOM cost deltas, risky SAP parts (97/98/99/01),
// uncommon EPLAN parts, and auto-discovered SAP replacement links.
func BuildHealthReport(
	comp *ComparisonResult,
	bomA, bomB *ParsedBom,
	catalog CatalogLookup,
	scope ComparisonScope,
	customGroups map[string]L2GroupInfo,
) *HealthReport {
	rep := &HealthReport{CatalogLoaded: catalog != nil}
	if comp == nil || catalog == nil {
		return rep
	}
	rep.BomTotalUnique = len(comp.Rows)

	type grpCost struct{ a, b float64 }
	grpCosts := make(map[string]*grpCost)
	riskyMap := make(map[string]*RiskyPartEntry)
	var uncommon []RiskyPartEntry

	for _, row := range comp.Rows {
		cp, ok := catalog.Lookup(row.Component)
		if ok {
			rep.BomCoverageCount++
		}
		if cp.SAPPrice > 0 {
			rep.PricedCount++
			cA := row.QtyA * cp.SAPPrice
			cB := row.QtyB * cp.SAPPrice
			rep.TotalCostA += cA
			rep.TotalCostB += cB
			for g, q := range row.GroupsA {
				gc := grpCosts[g]
				if gc == nil {
					gc = &grpCost{}
					grpCosts[g] = gc
				}
				gc.a += q * cp.SAPPrice
			}
			for g, q := range row.GroupsB {
				gc := grpCosts[g]
				if gc == nil {
					gc = &grpCost{}
					grpCosts[g] = gc
				}
				gc.b += q * cp.SAPPrice
			}
			if math.Abs(row.Delta) > eps {
				rep.TopCostDiffs = append(rep.TopCostDiffs, TopCostDiffItem{
					Component:    row.Component,
					Description:  row.Description,
					Manufacturer: cp.Manufacturer,
					TypeNumber:   firstNonEmpty(cp.Spec, cp.OrderNo),
					UoM:          row.UoM,
					UnitPrice:    cp.SAPPrice,
					QtyA:         row.QtyA,
					QtyB:         row.QtyB,
					DeltaQty:     row.Delta,
					CostA:        roundMoney(cA),
					CostB:        roundMoney(cB),
					CostDelta:    roundMoney(cB - cA),
				})
			}
		}

		if ok && IsRiskySAPStatus(cp.SAPStatus) {
			lbl, sev := SAPStatusLabel(cp.SAPStatus)
			gA := mapKeysSorted(row.GroupsA)
			gB := mapKeysSorted(row.GroupsB)
			riskyMap[row.Component] = &RiskyPartEntry{
				Component:    row.Component,
				Description:  row.Description,
				Manufacturer: cp.Manufacturer,
				TypeNumber:   firstNonEmpty(cp.Spec, cp.OrderNo),
				SAPStatus:    cp.SAPStatus,
				StatusLabel:  lbl,
				Severity:     sev,
				FollowUp:     cp.SAPFollowUp,
				UnitPrice:    cp.SAPPrice,
				QtyA:         row.QtyA,
				QtyB:         row.QtyB,
				UoM:          row.UoM,
				GroupsA:      gA,
				GroupsB:      gB,
			}
		}

		if ok && strings.EqualFold(cp.EplanGroup, "Uncommon") && cp.SAPProcType != "E" {
			uncommon = append(uncommon, RiskyPartEntry{
				Component:    row.Component,
				Description:  row.Description,
				Manufacturer: cp.Manufacturer,
				TypeNumber:   firstNonEmpty(cp.Spec, cp.OrderNo),
				SAPStatus:    cp.SAPStatus,
				UnitPrice:    cp.SAPPrice,
				QtyA:         row.QtyA,
				QtyB:         row.QtyB,
				UoM:          row.UoM,
				GroupsA:      mapKeysSorted(row.GroupsA),
				GroupsB:      mapKeysSorted(row.GroupsB),
			})
		}
	}

	// Also scan parent S-numbers for discontinued SAP statuses
	scanParents := func(b *ParsedBom, side byte) {
		if b == nil {
			return
		}
		var walk func(*BomTreeNode)
		walk = func(n *BomTreeNode) {
			if n.Level >= 3 && len(n.Children) > 0 && scopeMatchesNode(n, scope, nil) {
				if cp, ok := catalog.Lookup(n.Component); ok && IsRiskySAPStatus(cp.SAPStatus) {
					entry := riskyMap[n.Component]
					if entry == nil {
						lbl, sev := SAPStatusLabel(cp.SAPStatus)
						entry = &RiskyPartEntry{
							Component:    n.Component,
							Description:  n.Description,
							Manufacturer: cp.Manufacturer,
							TypeNumber:   firstNonEmpty(cp.Spec, cp.OrderNo),
							SAPStatus:    cp.SAPStatus,
							StatusLabel:  lbl,
							Severity:     sev,
							FollowUp:     cp.SAPFollowUp,
							UnitPrice:    cp.SAPPrice,
							UoM:          n.UoM,
							IsParentKit:  true,
						}
						riskyMap[n.Component] = entry
					}
					if side == 'A' {
						entry.QtyA = roundQty(entry.QtyA + n.Qty)
						if !slices.Contains(entry.GroupsA, n.L2Group) {
							entry.GroupsA = append(entry.GroupsA, n.L2Group)
						}
					} else {
						entry.QtyB = roundQty(entry.QtyB + n.Qty)
						if !slices.Contains(entry.GroupsB, n.L2Group) {
							entry.GroupsB = append(entry.GroupsB, n.L2Group)
						}
					}
				}
			}
			for _, ch := range n.Children {
				walk(ch)
			}
		}
		for _, r := range b.Tree {
			walk(r)
		}
	}
	scanParents(bomA, 'A')
	scanParents(bomB, 'B')

	rep.TotalCostA = roundMoney(rep.TotalCostA)
	rep.TotalCostB = roundMoney(rep.TotalCostB)
	rep.CostDelta = roundMoney(rep.TotalCostB - rep.TotalCostA)

	for code, gc := range grpCosts {
		info := ResolveL2GroupInfo(code, "", customGroups)
		rep.GroupCosts = append(rep.GroupCosts, GroupCostRow{
			L2Code:  code,
			LabelZh: info.LabelZh,
			CostA:   roundMoney(gc.a),
			CostB:   roundMoney(gc.b),
			Delta:   roundMoney(gc.b - gc.a),
		})
	}
	slices.SortFunc(rep.GroupCosts, func(a, b GroupCostRow) int {
		return compareL2Order(a.L2Code, a.LabelZh, IsElectricalL2Code(a.L2Code, a.LabelZh), b.L2Code, b.LabelZh, IsElectricalL2Code(b.L2Code, b.LabelZh), customGroups)
	})

	slices.SortFunc(rep.TopCostDiffs, func(a, b TopCostDiffItem) int {
		da, db := math.Abs(a.CostDelta), math.Abs(b.CostDelta)
		if da != db {
			if da > db {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Component, b.Component)
	})

	for _, e := range riskyMap {
		rep.RiskyParts = append(rep.RiskyParts, *e)
	}
	slices.SortFunc(rep.RiskyParts, func(a, b RiskyPartEntry) int {
		if a.Severity != b.Severity {
			if a.Severity == "danger" {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Component, b.Component)
	})
	rep.UncommonParts = uncommon
	_, rep.SAPLinks = BuildSAPAutoSubstitutes(catalog, bomA, bomB, scope)
	return rep
}

func mapKeysSorted(m map[string]float64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// CrossCheckVC verifies selected/unselected Level-3 S-numbers from a VC checklist against BOM A & BOM B.
func CrossCheckVC(vc *VcChecklistData, bomA, bomB *ParsedBom) *VcCrossCheckSummary {
	if vc == nil {
		return nil
	}
	collectL3 := func(b *ParsedBom) map[string]float64 {
		m := make(map[string]float64)
		if b == nil {
			return m
		}
		var walk func(*BomTreeNode)
		walk = func(n *BomTreeNode) {
			if n.Level == 3 && n.IsElectrical {
				m[n.Component] = roundQty(m[n.Component] + n.Qty)
			}
			for _, ch := range n.Children {
				walk(ch)
			}
		}
		for _, r := range b.Tree {
			walk(r)
		}
		return m
	}

	mA := collectL3(bomA)
	mB := collectL3(bomB)
	out := &VcCrossCheckSummary{
		TotalVcItems: len(vc.Items),
		Rows:         make([]VcCrossCheckRow, 0, len(vc.Items)),
	}
	for _, it := range vc.Items {
		qA, inA := mA[it.SNumber]
		qB, inB := mB[it.SNumber]
		st := "unselected"
		if it.Selected {
			out.SelectedCount++
			if inA {
				out.MatchedInBomA++
				st = "ok"
			} else {
				out.MissingInBomA++
				st = "missing_in_a"
			}
		} else if inA {
			out.ExtraUnselectedInBomA++
			st = "extra_unselected_in_a"
		}
		out.Rows = append(out.Rows, VcCrossCheckRow{
			VcItem: it,
			InBomA: inA,
			InBomB: inB,
			QtyA:   qA,
			QtyB:   qB,
			Status: st,
		})
	}
	return out
}
