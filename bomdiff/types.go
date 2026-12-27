package bomdiff

// BomMeta holds SAP CS12 header metadata extracted from an exported BOM workbook.
type BomMeta struct {
	FileName     string `json:"fileName"`
	FilePath     string `json:"filePath,omitempty"`
	OrderItemRaw string `json:"orderItemRaw"`
	OrderNo      string `json:"orderNo"`
	ItemNo       string `json:"itemNo"`
	PlantInfo    string `json:"plantInfo"`
	MachineDesc  string `json:"machineDesc"`
	MachineType  string `json:"machineType,omitempty"` // Detected BHS corrugated-line machine code (RS, SP, SF/QF/CF, PH, BB, GU, DF, SR, HQ/SQ, AS/US, CCC/CCD)
	BaseQty      string `json:"baseQty"`
}

// RawBomRow is one exploded SAP BOM row parsed from Excel.
type RawBomRow struct {
	RowIndex     int     `json:"rowIndex"`
	Level        int     `json:"level"`
	Component    string  `json:"component"`
	Description  string  `json:"description"`
	ItemCategory string  `json:"itemCategory"`
	Size         string  `json:"size"`
	Qty          float64 `json:"qty"`
	UoM          string  `json:"uom"`
	SAPItemNo    string  `json:"sapItemNo"`
}

// RawBomDataset is the raw parsed Excel BOM prior to tree construction.
type RawBomDataset struct {
	Meta BomMeta     `json:"meta"`
	Rows []RawBomRow `json:"rows"`
}

// BomTreeNode is a hierarchical node constructed from SAP CS12 explosion levels.
type BomTreeNode struct {
	RawBomRow
	ID           string         `json:"id"`
	L1Group      string         `json:"l1Group"`
	L2Group      string         `json:"l2Group"`
	IsElectrical bool           `json:"isElectrical"`
	IsSNumber    bool           `json:"isSNumber"`
	AncestorPath []string       `json:"ancestorPath"`
	Children     []*BomTreeNode `json:"children"`
}

// BomSourceStyle classifies how the BOM was built in SAP.
type BomSourceStyle string

const (
	StyleVCHierarchy BomSourceStyle = "vc-hierarchy"
	StyleEplanFlat   BomSourceStyle = "eplan-flat"
	StyleHybrid      BomSourceStyle = "hybrid"
)

// L2GroupSummary summarizes one Level-2 functional group (cabinet, rack, operator box, etc.).
type L2GroupSummary struct {
	Code            string `json:"code"`
	Description     string `json:"description"`
	L1Group         string `json:"l1Group"`
	IsElectrical    bool   `json:"isElectrical"`
	Location        string `json:"location"`
	LocationFamily  string `json:"locationFamily"`
	LabelZh         string `json:"labelZh"`
	DirectL3Count   int    `json:"directL3Count"`
	LeafRowCount    int    `json:"leafRowCount"`
	UniqueLeafCount int    `json:"uniqueLeafCount"`
	SNumberCount    int    `json:"sNumberCount"`
}

// ParsedBom is a structured BOM tree ready for comparison & reallocation.
type ParsedBom struct {
	Meta               BomMeta          `json:"meta"`
	Rows               []RawBomRow      `json:"rows"`
	Tree               []*BomTreeNode   `json:"tree"`
	SourceStyle        BomSourceStyle   `json:"sourceStyle"`
	ElectricalRowCount int              `json:"electricalRowCount"`
	MechanicalRowCount int              `json:"mechanicalRowCount"`
	L2Groups           []L2GroupSummary `json:"l2Groups"`
}

// VcItem represents one Level-3 S-number row inside a VC checklist worksheet.
type VcItem struct {
	RowIndex    int     `json:"rowIndex"`
	L2Group     string  `json:"l2Group"`
	Position    string  `json:"position"`
	SNumber     string  `json:"sNumber"`
	Description string  `json:"description"`
	Qty         float64 `json:"qty"`
	Selected    bool    `json:"selected"`
}

// SubstituteRule maps one material number to its canonical equivalent.
type SubstituteRule struct {
	FromMaterial string `json:"fromMaterial"`
	ToMaterial   string `json:"toMaterial"`
	Note         string `json:"note"`
	Source       string `json:"source,omitempty"` // "vc" | "sap" | "fuzzy" | "custom"
	Enabled      bool   `json:"enabled"`
}

// VcChecklistData holds parsed VC checklist items and bottom 1:1 substitute rules.
type VcChecklistData struct {
	FileName    string           `json:"fileName"`
	FilePath    string           `json:"filePath,omitempty"`
	SheetName   string           `json:"sheetName"`
	Items       []VcItem         `json:"items"`
	Substitutes []SubstituteRule `json:"substitutes"`
}

// CatalogPart is the decoupled master-data snapshot supplied by Masterlist (or tests).
// Keeping this decoupled via CatalogLookup avoids any dependency on SQLite or UI code.
type CatalogPart struct {
	PartNo       string
	Name         string
	Manufacturer string // Already normalized (e.g. "Siemens", "Phoenix Contact")
	Spec         string // Model / Type number
	OrderNo      string
	Category     string // Masterlist category (e.g. "PLC", "Circuit Breaker", "Terminal Block")
	EplanHeading string // EPLAN Designation 1 (e.g. "Circuit breaker")
	EplanGroup   string // "Common" / "Uncommon"
	EplanTech    string
	SAPStatus    string // "50", "97", "98", "99", "01", "95"
	SAPSpare     string // "A", "B", "C", "V", "X"
	SAPProcType  string // "F", "E"
	SAPPrice     float64
	SAPOldNo     string
	SAPFollowUp  string
	InMasterlist bool
}

// CatalogLookup decouples the BOM diff engine from Masterlist's SQLite/enrichment storage.
type CatalogLookup interface {
	Lookup(code string) (CatalogPart, bool)
}

// MaterialCategory classifies parts by engineering criticality.
type MaterialCategory string

const (
	CatCore       MaterialCategory = "core"
	CatTerminal   MaterialCategory = "terminal"
	CatCable      MaterialCategory = "cable"
	CatConsumable MaterialCategory = "consumable"
)

// DiffStatus classifies the comparison result of one material bucket.
type DiffStatus string

const (
	StatusMatch      DiffStatus = "match"
	StatusMoved      DiffStatus = "moved"
	StatusCableMinor DiffStatus = "cable_minor"
	StatusQtyDiff    DiffStatus = "qty_diff"
	StatusOnlyA      DiffStatus = "only_a"
	StatusOnlyB      DiffStatus = "only_b"
)

// ComparisonScope filters electrical vs mechanical L2 groups.
type ComparisonScope string

const (
	ScopeElectrical ComparisonScope = "electrical"
	ScopeAll        ComparisonScope = "all"
	ScopeMechanical ComparisonScope = "mechanical"
)

// ComparisonMode selects aggregation granularity.
type ComparisonMode string

const (
	ModeGlobalLeaf ComparisonMode = "global-leaf"
	ModeGroupLeaf  ComparisonMode = "group-leaf"
	ModeKitAware   ComparisonMode = "kit-aware"
)

// KitHandling controls how nested S-number assemblies are expanded during comparison.
type KitHandling string

const (
	// KitAdaptive (default, solves Pain Point 1): keeps shared S-numbers intact on both sides,
	// while automatically exploding single-sided EPLAN/VC S-numbers to leaves so unmatched
	// accessory kits do not create false shortages + false surpluses.
	KitAdaptive KitHandling = "adaptive"
	// KitPreserveEplanL3 keeps all EPLAN Level-3 S-numbers unsplit (legacy behavior).
	KitPreserveEplanL3 KitHandling = "preserve-eplan-l3"
	// KitFullExplode expands every assembly down to leaf purchase parts.
	KitFullExplode KitHandling = "full-explode"
)

// ComparisonOptions configures CompareBoms and BuildAlignedHierarchy.
type ComparisonOptions struct {
	Scope              ComparisonScope
	Mode               ComparisonMode
	KitHandling        KitHandling
	ApplySubstitutes   bool
	Substitutes        []SubstituteRule
	SelectedL2Groups   []string
	CableTolerancePct  float64 // e.g. 5.0 means +/-5% on M-unit cables counts as cable_minor
	CableToleranceAbs  float64 // e.g. 1.0 means +/-1m on M-unit cables counts as cable_minor
	EnableCableTol     bool
	CustomGroupMapping map[string]L2GroupInfo
}

// DiffOccurrence records one raw BOM occurrence for provenance tracing.
type DiffOccurrence struct {
	RowIndex          int      `json:"rowIndex"`
	Level             int      `json:"level"`
	L1Group           string   `json:"l1Group"`
	L2Group           string   `json:"l2Group"`
	Qty               float64  `json:"qty"`
	UoM               string   `json:"uom"`
	ParentSNumber     string   `json:"parentSNumber"`
	SourceKit         string   `json:"sourceKit,omitempty"` // Populated when auto-exploded from an unmatched S-number kit
	AncestorPath      []string `json:"ancestorPath"`
	OriginalComponent string   `json:"originalComponent"`
}

// DiffRow is one aggregated comparison line.
type DiffRow struct {
	Key               string             `json:"key"`
	Component         string             `json:"component"`
	Description       string             `json:"description"`
	Size              string             `json:"size"`
	UoM               string             `json:"uom"`
	Category          MaterialCategory   `json:"category"`
	IsKit             bool               `json:"isKit"`
	Status            DiffStatus         `json:"status"`
	QtyA              float64            `json:"qtyA"`
	QtyB              float64            `json:"qtyB"`
	Delta             float64            `json:"delta"`
	UnitPrice         float64            `json:"unitPrice"`
	CostDelta         float64            `json:"costDelta"`
	ImpactScore       float64            `json:"impactScore"`
	GroupKey          string             `json:"groupKey"`
	GroupsA           map[string]float64 `json:"groupsA"`
	GroupsB           map[string]float64 `json:"groupsB"`
	OccurrencesA      []DiffOccurrence   `json:"occurrencesA"`
	OccurrencesB      []DiffOccurrence   `json:"occurrencesB"`
	SubstituteApplied string             `json:"substituteApplied,omitempty"`
}

// GroupComparisonSummary aggregates diff counts per L2 group.
type GroupComparisonSummary struct {
	Code            string `json:"code"`
	Location        string `json:"location"`
	LocationFamily  string `json:"locationFamily"`
	LabelZh         string `json:"labelZh"`
	LeafRowsA       int    `json:"leafRowsA"`
	LeafRowsB       int    `json:"leafRowsB"`
	UniqueA         int    `json:"uniqueA"`
	UniqueB         int    `json:"uniqueB"`
	SNumbersA       int    `json:"sNumbersA"`
	SNumbersB       int    `json:"sNumbersB"`
	ExactMatchCount int    `json:"exactMatchCount"`
	DiffCount       int    `json:"diffCount"`
	OnlyACount      int    `json:"onlyACount"`
	OnlyBCount      int    `json:"onlyBCount"`
}

// DiffSummaryStats contains top-level comparison metrics.
type DiffSummaryStats struct {
	TotalUnique     int     `json:"totalUnique"`
	MatchCount      int     `json:"matchCount"`
	MovedCount      int     `json:"movedCount"`
	CableMinorCount int     `json:"cableMinorCount"`
	QtyDiffCount    int     `json:"qtyDiffCount"`
	OnlyACount      int     `json:"onlyACount"`
	OnlyBCount      int     `json:"onlyBCount"`
	CoreDiffCount   int     `json:"coreDiffCount"`
	MatchRate       float64 `json:"matchRate"`
	LeafRowsA       int     `json:"leafRowsA"`
	LeafRowsB       int     `json:"leafRowsB"`
}

// ComparisonResult is the full output of CompareBoms.
type ComparisonResult struct {
	Options           ComparisonOptions
	MetaA             BomMeta
	MetaB             BomMeta
	SourceStyleA      BomSourceStyle
	SourceStyleB      BomSourceStyle
	Summary           DiffSummaryStats
	GroupSummaries    []GroupComparisonSummary
	Rows              []DiffRow
	SharedKitSNumbers []string
}

// ReallocStatus describes the allocation state of a node in the template BOM tree.
type ReallocStatus string

const (
	ReallocSameGroup       ReallocStatus = "exact_same_group"
	ReallocSameFamily      ReallocStatus = "exact_same_family" // Pass 1.5: same physical location family (e.g. I031* <-> E031*, 0472X <-> 0471X)
	ReallocCrossGroup      ReallocStatus = "exact_cross_group" // Pass 2: cross-cabinet reallocation
	ReallocCableMinor      ReallocStatus = "cable_minor"       // Within cable tolerance
	ReallocPartialShortage ReallocStatus = "partial_shortage"
	ReallocMissing         ReallocStatus = "missing"
	ReallocGroupParent     ReallocStatus = "group_parent"
	ReallocBundledChild    ReallocStatus = "bundled_child"
)

// ReallocSourceRef links an allocated template demand back to its source BOM row.
type ReallocSourceRef struct {
	SourceL2          string  `json:"sourceL2"`
	SourceRowIndex    int     `json:"sourceRowIndex"`
	AllocatedQty      float64 `json:"allocatedQty"`
	IsSameFamily      bool    `json:"isSameFamily"`
	IsCrossGroup      bool    `json:"isCrossGroup"`
	OriginalComponent string  `json:"originalComponent"`
	SourceKit         string  `json:"sourceKit,omitempty"`
}

// ReallocatedNode is one node in the template BOM tree after 3-pass reallocation.
type ReallocatedNode struct {
	BomTreeNode
	CanonicalComponent     string
	ReallocStatus          ReallocStatus
	IsIntactSNumber        bool
	Category               MaterialCategory
	NeedQty                float64
	AllocatedQty           float64
	ShortageQty            float64
	Sources                []ReallocSourceRef
	SubstituteApplied      string
	SubtreeLeafCount       int
	SubtreeFullMatchCount  int
	SubtreeSameFamilyCount int
	SubtreeCrossGroupCount int
	SubtreeShortageCount   int
	Children               []*ReallocatedNode
}

// SurplusItem is leftover quantity from the source BOM after satisfying template demand.
type SurplusItem struct {
	ID                 string
	L2Group            string
	RowIndex           int
	Level              int
	Component          string
	CanonicalComponent string
	Description        string
	Size               string
	UoM                string
	OriginalQty        float64
	SurplusQty         float64
	IsCompletelyExtra  bool
	Category           MaterialCategory
	SourceKit          string
	Children           []*BomTreeNode
}

// ReallocatedL2Section groups a template L2 subtree and source surplus items for one L2 code.
type ReallocatedL2Section struct {
	Key                 string
	L1Group             string
	L2Code              string
	LabelZh             string
	Location            string
	LocationFamily      string
	IsElectrical        bool
	TemplateNode        *ReallocatedNode
	SurplusItems        []SurplusItem
	LeafCount           int
	SameGroupFullCount  int
	SameFamilyFullCount int
	CrossGroupFullCount int
	ShortageCount       int
	SurplusCount        int
}

// ReallocationOptions configures ReallocateToTemplate.
type ReallocationOptions struct {
	Scope              ComparisonScope
	KitHandling        KitHandling
	AllowSameFamily    bool // Default true: Pass 1.5 same-location-family preference
	AllowCrossGroup    bool // Default true: Pass 2 cross-cabinet reallocation
	ApplySubstitutes   bool
	Substitutes        []SubstituteRule
	EnableCableTol     bool
	CableTolerancePct  float64
	CableToleranceAbs  float64
	CustomGroupMapping map[string]L2GroupInfo
}

// ReallocationSummary holds top-level reallocation KPIs.
type ReallocationSummary struct {
	TotalTemplateLeaves int
	SameGroupFullCount  int
	SameFamilyFullCount int
	CrossGroupFullCount int
	CableMinorCount     int
	ShortageRowCount    int
	MissingRowCount     int
	SurplusItemCount    int
	FulfillmentRate     float64
}

// ReallocationResult is the complete output of ReallocateToTemplate.
type ReallocationResult struct {
	TemplateSide string // "A" or "B"
	TemplateMeta BomMeta
	SourceMeta   BomMeta
	Sections     []ReallocatedL2Section
	Summary      ReallocationSummary
}

// DetectedSapLink represents an auto-discovered SAP old-material / follow-up link across BOM A and B.
type DetectedSapLink struct {
	FromMaterial string
	ToMaterial   string
	Relation     string // "old_to_new" | "follow_up"
	InSideA      bool
	InSideB      bool
	Note         string
}

// SuspectPair represents a fuzzy-matched probable replacement between an Only-A and Only-B part
// discovered via Masterlist's normalized brand, spec/order number, and EPLAN heading.
type SuspectPair struct {
	CompA        string
	DescA        string
	QtyA         float64
	CompB        string
	DescB        string
	QtyB         float64
	UoM          string
	Manufacturer string
	Score        float64 // 0..100 confidence score
	Reason       string
	Adopted      bool
}

// ReviewStatus tracks an engineer's disposition for one diff component.
type ReviewStatus string

const (
	ReviewNone      ReviewStatus = ""
	ReviewConfirmed ReviewStatus = "confirmed"
	ReviewFixEplan  ReviewStatus = "fix_eplan"
	ReviewFixSAP    ReviewStatus = "fix_sap"
)

// ReviewDecision stores per-component review state and note.
type ReviewDecision struct {
	Status ReviewStatus `json:"status"`
	Note   string       `json:"note,omitempty"`
}

// RiskyPartEntry flags a part in either BOM whose SAP status is discontinued/frozen/blocked.
type RiskyPartEntry struct {
	Component    string
	Description  string
	Manufacturer string
	TypeNumber   string
	SAPStatus    string
	StatusLabel  string
	Severity     string // "warn" | "danger"
	FollowUp     string
	UnitPrice    float64
	QtyA         float64
	QtyB         float64
	UoM          string
	GroupsA      []string
	GroupsB      []string
	IsParentKit  bool
}

// GroupCostRow tracks estimated BOM cost per L2 group.
type GroupCostRow struct {
	L2Code  string
	LabelZh string
	CostA   float64
	CostB   float64
	Delta   float64
}

// TopCostDiffItem ranks single materials by absolute cost impact.
type TopCostDiffItem struct {
	Component    string
	Description  string
	Manufacturer string
	TypeNumber   string
	UoM          string
	UnitPrice    float64
	QtyA         float64
	QtyB         float64
	DeltaQty     float64
	CostA        float64
	CostB        float64
	CostDelta    float64
}

// HealthReport summarizes master-data coverage, cost deltas, SAP risks, and SAP auto-links.
type HealthReport struct {
	CatalogLoaded     bool
	BomCoverageCount  int
	BomTotalUnique    int
	PricedCount       int
	TotalCostA        float64
	TotalCostB        float64
	CostDelta         float64
	GroupCosts        []GroupCostRow
	TopCostDiffs      []TopCostDiffItem
	RiskyParts        []RiskyPartEntry
	UncommonParts     []RiskyPartEntry
	SAPLinks          []DetectedSapLink
}

// VcCrossCheckRow compares one VC checklist S-number against BOM A and BOM B.
type VcCrossCheckRow struct {
	VcItem VcItem
	InBomA bool
	InBomB bool
	QtyA   float64
	QtyB   float64
	Status string // "ok" | "missing_in_a" | "extra_unselected_in_a" | "unselected"
}

// VcCrossCheckSummary aggregates VC checklist cross-check results.
type VcCrossCheckSummary struct {
	TotalVcItems         int
	SelectedCount        int
	MatchedInBomA        int
	MissingInBomA        int
	ExtraUnselectedInBomA int
	Rows                 []VcCrossCheckRow
}
