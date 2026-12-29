package bomdiff

import (
	"fmt"
	"regexp"
	"strings"
)

// L2GroupInfo describes one Level-2 functional group in a corrugated production line BOM.
type L2GroupInfo struct {
	Code           string
	Location       string
	LocationFamily string // Co-located physical zone for Pass 1.5 reallocation affinity
	LabelZh        string
	Role           string
	OrderWeight    int
	Optional       bool
}

// CorrugatorMachineInfo identifies one BHS corrugated production line machine model/station.
type CorrugatorMachineInfo struct {
	Code      string
	StationZh string
	NameZh    string
	Keywords  []string // Fallback full English / Chinese station keywords
}

// CorrugatorMachines covers all BHS corrugated board production line machine codes (BHS 博凯瓦线全机型).
// 1. 原纸架: RS
// 2. 接纸机: SP
// 3. 单面机: SF, QF, CF
// 4. 烘缸:   PH
// 5. 天桥:   BB
// 6. 涂胶机: GU
// 7. 双面机: DF
// 8. 纵切:   SR
// 9. 横切:   HQ, SQ
// 10. 堆码机: AS, US
// 11. 产线主控: CCC, CCD
var CorrugatorMachines = []CorrugatorMachineInfo{
	{Code: "RS", StationZh: "原纸架", NameZh: "原纸架 (RS)", Keywords: []string{"REEL STAND", "ROLL STAND", "原纸架"}},
	{Code: "SP", StationZh: "接纸机", NameZh: "接纸机 (SP)", Keywords: []string{"SPLICER", "WEB SPLICER", "接纸机"}},
	{Code: "SF", StationZh: "单面机", NameZh: "单面机 (SF)", Keywords: []string{"SINGLE FACER", "MODULAR FACER", "单面机"}},
	{Code: "QF", StationZh: "单面机", NameZh: "单面机 (QF)", Keywords: nil},
	{Code: "CF", StationZh: "单面机", NameZh: "单面机 (CF)", Keywords: nil},
	{Code: "PH", StationZh: "烘缸", NameZh: "烘缸 (PH)", Keywords: []string{"PREHEATER", "PRE-HEATER", "CONDITIONER", "烘缸", "预热缸"}},
	{Code: "BB", StationZh: "天桥", NameZh: "天桥 (BB)", Keywords: []string{"BRIDGE", "WEB GUIDE", "天桥"}},
	{Code: "GU", StationZh: "涂胶机", NameZh: "涂胶机 (GU)", Keywords: []string{"GLUE UNIT", "GLUING", "GLUE MACHINE", "涂胶机"}},
	{Code: "DF", StationZh: "双面机", NameZh: "双面机 (DF)", Keywords: []string{"DOUBLE FACER", "HOT PLATE", "双面机"}},
	{Code: "SR", StationZh: "纵切", NameZh: "纵切 (SR)", Keywords: []string{"SLITTER", "SCORER", "SLITTER SCORER", "纵切"}},
	{Code: "HQ", StationZh: "横切", NameZh: "横切 (HQ)", Keywords: []string{"CUT-OFF", "CUTOFF", "CUT OFF", "CROSS CUTTER", "横切"}},
	{Code: "SQ", StationZh: "横切", NameZh: "横切 (SQ)", Keywords: nil},
	{Code: "US", StationZh: "堆码机", NameZh: "堆码机 (US)", Keywords: []string{"UPSTACKER", "UP-STACKER", "上堆码"}},
	{Code: "AS", StationZh: "堆码机", NameZh: "堆码机 (AS)", Keywords: []string{"DOWNSTACKER", "STACKER", "堆码机"}},
	{Code: "CCC", StationZh: "产线主控", NameZh: "产线主控 (CCC)", Keywords: []string{"LINE CONTROL", "MAIN CONTROL", "MASTER CONTROL", "CORRUGATOR CONTROL", "产线主控"}},
	{Code: "CCD", StationZh: "产线主控", NameZh: "产线主控 (CCD)", Keywords: []string{"DRY END CONTROL", "干端控制"}},
}

var (
	// Known BHS machine codes sorted longest-first (CCC/CCD before 2-letter codes).
	reBhsCodeHyphen = regexp.MustCompile(`(?:^|[^A-Z0-9])(CCC|CCD|RS|SP|SF|QF|CF|PH|BB|GU|DF|SR|HQ|SQ|AS|US)[-_/]`)
	reBhsCodeLeading = regexp.MustCompile(`^(CCC|CCD|RS|SP|SF|QF|CF|PH|BB|GU|DF|SR|HQ|SQ|AS|US)(?:[^A-Z0-9]|$)`)
	reBhsCode3Word   = regexp.MustCompile(`(?:^|[^A-Z0-9])(CCC|CCD)(?:[^A-Z0-9]|$)`)
	// Unambiguous 2-letter BHS codes safe to match as standalone tokens anywhere (excluding common English words AS/US).
	reBhsCodeSafeWord = regexp.MustCompile(`(?:^|[^A-Z0-9])(RS|SP|SF|QF|CF|PH|BB|GU|DF|SR|HQ|SQ)(?:[^A-Z0-9]|$)`)
	// SAP L2 / L1 frame & module codes like E031RS0001, I031SF0001, E031CCC0001, E031AS0001, SH31RSI001.
	reL2BhsMach = regexp.MustCompile(`^[EI]\d{3}(CCC|CCD|RS|SP|SF|QF|CF|PH|BB|GU|DF|SR|HQ|SQ|AS|US)[A-Z0-9]*$`)
)

func containsWordOrPrefix(text, kw string) bool {
	// CJK keywords can be matched directly without ASCII boundary checks.
	for _, r := range kw {
		if r > 127 {
			return strings.Contains(text, kw)
		}
	}
	idx := strings.Index(text, kw)
	for idx >= 0 {
		leftOK := idx == 0 || !isAlphaNum(text[idx-1])
		rightEnd := idx + len(kw)
		rightOK := rightEnd == len(text) || strings.HasSuffix(kw, "-") || !isAlphaNum(text[rightEnd])
		if leftOK && rightOK {
			return true
		}
		next := strings.Index(text[idx+1:], kw)
		if next < 0 {
			break
		}
		idx += 1 + next
	}
	return false
}

func isAlphaNum(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

// DetectMachineType identifies the BHS corrugated production line machine model code from BOM metadata and L2 codes.
func DetectMachineType(meta BomMeta, l2Codes []string) string {
	upperDesc := strings.ToUpper(strings.TrimSpace(meta.MachineDesc))
	upperFile := strings.ToUpper(strings.TrimSpace(meta.FileName))
	combined := strings.TrimSpace(upperDesc + " " + upperFile)

	// 1. Explicit BHS model code at start of MachineDesc (e.g. "RS-I C4 CONTROL", "AS-E STACKER", "CCC LINE CONTROL")
	if m := reBhsCodeLeading.FindStringSubmatch(upperDesc); len(m) == 2 {
		return m[1]
	}
	// 2. Explicit hyphen/underscore/slash model token anywhere in MachineDesc or FileName (e.g. "REEL STAND RS-A", "US-M", "QF-E")
	if m := reBhsCodeHyphen.FindStringSubmatch(combined); len(m) == 2 {
		return m[1]
	}
	// 3. 3-letter control codes (CCC, CCD) anywhere as standalone words
	if m := reBhsCode3Word.FindStringSubmatch(combined); len(m) == 2 {
		return m[1]
	}
	// 4. SAP L2 codes like E031RS0001, I031SP0001, E031QF0001, E031AS0001, E031CCC0001
	for _, c := range l2Codes {
		if m := reL2BhsMach.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(c))); len(m) == 2 {
			return m[1]
		}
	}
	// 5. Unambiguous 2-letter BHS codes as standalone words (excludes English words AS/US unless matched above)
	if m := reBhsCodeSafeWord.FindStringSubmatch(combined); len(m) == 2 {
		return m[1]
	}
	// 6. Full English / Chinese station description fallback
	for _, m := range CorrugatorMachines {
		for _, kw := range m.Keywords {
			if containsWordOrPrefix(combined, kw) {
				return m.Code
			}
		}
	}
	return "LINE"
}

// MachineDisplayName returns a friendly Chinese + BHS code label for a machine code.
func MachineDisplayName(code string) string {
	for _, m := range CorrugatorMachines {
		if m.Code == code {
			return m.NameZh
		}
	}
	if code == "" || code == "LINE" {
		return "BHS 瓦线通用机型"
	}
	return code + " 机型"
}

var (
	reLoc4X      = regexp.MustCompile(`(?i)(\d{4}X)`)
	reLoc5       = regexp.MustCompile(`(?i)^([EI])_?(\d{2})(\d)(\d{2}[A-Z]?)(?:_[A-Z0-9]+)?$`)
	reMod6       = regexp.MustCompile(`(?i)^([EI])(\d{6})(?:_([A-Z0-9]+))?$`)
	reLocPlus    = regexp.MustCompile(`(?i)\+([A-Z0-9_-]{2,8})`)
	reFrameCode  = regexp.MustCompile(`(?i)^([EI])(\d{3})([A-Z]{2,4})(\d{3,4}|\d{2}LP|LP)$`)
	reCabinetNum = regexp.MustCompile(`(?i)^[EI]_?(\d{2})(\d{2})X?$`)
	reL1ElecCode = regexp.MustCompile(`(?i)^(E\d{2}[A-Z0-9_]*|SH\d{2}[A-Z0-9]{2,4}\d{2}(CC|LP)|WH\d{2}[A-Z0-9]{2,4}\d{2}(CC|LP|CA))$`)
)

// IsElectricalL1Code reports whether a Level-1 assembly is an electrical/control/cable group
// (e.g. E030CCE, E16CC_05, E16LP_05, SH33SF00CC, WH42CO00CA, or CABLE __EX_*).
func IsElectricalL1Code(code, desc string) bool {
	c := strings.ToUpper(strings.TrimSpace(code))
	d := strings.ToUpper(strings.TrimSpace(desc))
	if reL1ElecCode.MatchString(c) {
		return true
	}
	if strings.HasPrefix(d, "CABLE ") || strings.Contains(d, "CABLE _EX_") || strings.Contains(d, "CABLE EX_") ||
		strings.Contains(d, "LOOSE ELECTRICAL") || strings.Contains(d, "CONTROL CCC") || strings.Contains(d, "INSTALLATION CABLES") {
		return true
	}
	return false
}

// IsPureElectricalBomMeta reports whether the BOM header itself indicates a pure electrical/cable BOM
// (such as external installation cables 7001.xlsx or E-Stop Beckhoff 5602.xlsx).
func IsPureElectricalBomMeta(meta BomMeta) bool {
	d := strings.ToUpper(strings.TrimSpace(meta.MachineDesc))
	for _, kw := range []string{
		"INSTALLATION CABLES", "CABLES WH", "CABLES SH", "E-STOP", "INSTALLATION MATERIAL (SHG)",
	} {
		if strings.Contains(d, kw) {
			return true
		}
	}
	return false
}

// IsElectricalL2Code determines whether a Level-2 group belongs to electrical scope across
// ALL corrugated production line machines (not limited to RS).
func IsElectricalL2Code(code, desc string) bool {
	c := strings.ToUpper(strings.TrimSpace(code))
	if c == "" {
		return false
	}
	// Standard SAP corrugated-line electrical L2 conventions:
	// E* (Electrical assemblies/cabinets/boxes), I* (Installation electrical accessories/cables)
	if strings.HasPrefix(c, "E") || strings.HasPrefix(c, "I") {
		// Guard against non-electrical words if somehow a non-standard code starts with E/I
		if len(c) >= 2 && (c[1] == '_' || (c[1] >= '0' && c[1] <= '9')) {
			return true
		}
		if strings.HasPrefix(c, "EL") || strings.HasPrefix(c, "E-") || strings.HasPrefix(c, "I-") {
			return true
		}
	}
	// Explicit EPLAN location prefixes (+0451X, +E1, etc.)
	if strings.HasPrefix(c, "+") || reLoc4X.MatchString(c) {
		return true
	}
	// Fallback on description keywords when SAP uses numeric/custom L2 codes
	d := strings.ToUpper(strings.TrimSpace(desc))
	// External cable bundles (e.g. "CABLE EX_SP1_C4", "CABLE _EX_SF1_C4"), excluding mechanical cable ducts/chains
	if (strings.HasPrefix(d, "CABLE ") || strings.HasPrefix(d, "CABLE_")) &&
		!strings.HasPrefix(d, "CABLE DUCT") && !strings.HasPrefix(d, "CABLE GUID") && !strings.HasPrefix(d, "CABLE FIX") {
		return true
	}
	for _, kw := range []string{
		"ELECTRICAL", "ELECTRIC ", "ELEKTR", "CONTROL CABINET", "SWITCH CABINET",
		"OPERATING BOX", "CONTROL PANEL", "OPERATOR BOX", "TERMINAL BOX",
		"WIRING", "DRIVE CABINET", "PLC", "CABINET", "电气", "电柜", "控制柜", "操作箱",
	} {
		if strings.Contains(d, kw) {
			return true
		}
	}
	return false
}

// ResolveL2GroupInfo resolves display label, EPLAN location, location family, and sort order
// generically for ANY BHS corrugated production line machine (RS, SP, SF/QF/CF, PH, BB, GU, DF, SR, HQ/SQ, AS/US, CCC/CCD).
func ResolveL2GroupInfo(code, fallbackDesc string, custom map[string]L2GroupInfo) L2GroupInfo {
	key := strings.TrimSpace(code)
	upper := strings.ToUpper(key)
	desc := strings.TrimSpace(fallbackDesc)
	upperDesc := strings.ToUpper(desc)

	if custom != nil {
		if ov, ok := custom[key]; ok {
			if ov.LocationFamily == "" {
				ov.LocationFamily = ov.Location
			}
			return ov
		}
		if ov, ok := custom[upper]; ok {
			if ov.LocationFamily == "" {
				ov.LocationFamily = ov.Location
			}
			return ov
		}
	}

	// 1. Frame / Site pattern: E031RS0001, I031RS0001, E033SF0011, I033SF0017, E036PHC001, E038DF01LP, E021AS0010, etc.
	if m := reFrameCode.FindStringSubmatch(upper); len(m) == 5 {
		prefix, series, mach, suffix := m[1], m[2], m[3], m[4]
		if strings.HasSuffix(suffix, "LP") {
			return L2GroupInfo{
				Code:           key,
				Location:       "Site",
				LocationFamily: fmt.Sprintf("site:%s", mach),
				LabelZh:        "现场散件",
				Role:           "未装配发运的现场安装电气件",
				OrderWeight:    180,
				Optional:       true,
			}
		}
		fam := fmt.Sprintf("frame:%s:%s:%s", series, mach, suffix)
		// Parse numeric suffix (e.g. "0001" -> 1, "0017" -> 17) so E and I of the same unit sort together.
		sufNum := 0
		for _, ch := range suffix {
			if ch >= '0' && ch <= '9' {
				sufNum = sufNum*10 + int(ch-'0')
			}
		}
		baseW := 10 + min(sufNum, 40)*2
		// Only RS uses the classic +0400X frame location; other stations show generic "机架" unless overridden.
		loc := "机架"
		if mach == "RS" {
			loc = "+0400X"
		}
		if prefix == "I" {
			lbl := "机架电气辅材"
			if mach != "RS" && isMeaningfulUnitDesc(desc) {
				lbl = "机架辅材 · " + desc
			}
			return L2GroupInfo{
				Code:           key,
				Location:       loc + " (辅材)",
				LocationFamily: fam,
				LabelZh:        lbl,
				Role:           "机架线缆、格兰头、线耳等安装辅材",
				OrderWeight:    baseW + 1,
				Optional:       true,
			}
		}
		lbl := "机架电气件"
		if mach != "RS" && isMeaningfulUnitDesc(desc) {
			lbl = "机架电气 · " + desc
		}
		return L2GroupInfo{
			Code:           key,
			Location:       loc,
			LocationFamily: fam,
			LabelZh:        lbl,
			Role:           "机架传感器、按钮、接线盒等电气组件",
			OrderWeight:    baseW,
		}
	}

	// 1b. 6-digit BHS module groups (e.g. E120020_09 / I120020_09, E150010_01 / I150010_01, E100001_01 / I100001_01)
	if m := reMod6.FindStringSubmatch(upper); len(m) == 4 {
		prefix, digits := m[1], m[2]
		fam := "mod:" + digits
		lbl := firstNonEmpty(desc, key)
		if prefix == "I" {
			return L2GroupInfo{
				Code:           key,
				Location:       "机架 (辅材)",
				LocationFamily: fam,
				LabelZh:        lbl + " (辅材)",
				OrderWeight:    96,
				Optional:       true,
			}
		}
		return L2GroupInfo{
			Code:           key,
			Location:       "机架",
			LocationFamily: fam,
			LabelZh:        lbl,
			OrderWeight:    95,
		}
	}

	// 2. Location-coded cabinet / operator box / interface groups across all corrugated machines:
	// e.g. E_0451X, E_0452X, E_0441X, E_0471X, E_0472X, E_0473X, E_0151X, E_0251X, E_0551X, E_0671X, etc.
	if locMatch := reLoc4X.FindStringSubmatch(upper); len(locMatch) == 2 {
		locCode := strings.ToUpper(locMatch[1]) // e.g. "0451X", "0472X", "0651X"
		loc := "+" + locCode
		zonePrefix := locCode[:2] // station zone (01..09)
		subDigit := locCode[2]    // functional digit: 0=frame, 4=interface, 5=main cabinet, 6=drive/aux cabinet, 7=operator box, 8=remote box
		subNum := locCode[3]
		isInstall := strings.HasPrefix(upper, "I")

		switch subDigit {
		case '0':
			lbl := "机架电气件"
			w := 10
			if isInstall {
				lbl = "机架电气辅材"
				w = 15
			}
			return L2GroupInfo{
				Code:           key,
				Location:       loc,
				LocationFamily: "zone:" + zonePrefix + ":frame",
				LabelZh:        labelWithFallback(lbl, desc, subNum),
				OrderWeight:    w,
			}
		case '5':
			lbl := "主电气柜"
			if subNum > '1' {
				lbl = fmt.Sprintf("电气柜 %s", locCode)
			}
			if isInstall {
				lbl += " 辅材"
			}
			return L2GroupInfo{
				Code:           key,
				Location:       loc,
				LocationFamily: "zone:" + zonePrefix + ":cabinet",
				LabelZh:        lbl,
				OrderWeight:    110 + int(subNum-'0'),
			}
		case '6':
			lbl := fmt.Sprintf("传动/扩展柜 %s", locCode)
			if isInstall {
				lbl += " 辅材"
			}
			return L2GroupInfo{
				Code:           key,
				Location:       loc,
				LocationFamily: "zone:" + zonePrefix + ":cabinet",
				LabelZh:        lbl,
				OrderWeight:    120 + int(subNum-'0'),
			}
		case '4':
			return L2GroupInfo{
				Code:           key,
				Location:       loc,
				LocationFamily: "zone:" + zonePrefix + ":interface",
				LabelZh:        "接口与特殊配置",
				OrderWeight:    130 + int(subNum-'0'),
				Optional:       true,
			}
		case '7':
			lbl := "操作箱"
			w := 140 + int(subNum-'0')
			opt := false
			if subNum == '2' {
				lbl = fmt.Sprintf("操作箱辅组 %s", locCode)
				opt = true
			} else if subNum >= '3' {
				lbl = fmt.Sprintf("操作箱安装辅材 %s", locCode)
				opt = true
			}
			return L2GroupInfo{
				Code:           key,
				Location:       loc,
				LocationFamily: "zone:" + zonePrefix + ":opbox",
				LabelZh:        lbl,
				OrderWeight:    w,
				Optional:       opt,
			}
		default:
			return L2GroupInfo{
				Code:           key,
				Location:       loc,
				LocationFamily: "zone:" + zonePrefix + ":" + string(subDigit),
				LabelZh:        firstNonEmpty(desc, fmt.Sprintf("电气组 %s", locCode)),
				OrderWeight:    150 + int(subNum-'0'),
			}
		}
	}

	// 2b. 5-digit BHS cabinet / operator panel / terminal box codes:
	// e.g. E_02511, E_03514, E_13505, E_15511, E_15730A, E_18619, E12501_09, E15744A_01, E15945_01
	if m := reLoc5.FindStringSubmatch(upper); len(m) == 5 {
		prefix, zone, subDigit, tail := m[1], m[2], m[3][0], m[4]
		locCode := zone + string(subDigit) + tail
		loc := "+" + locCode
		isInstall := prefix == "I"
		customLbl := ""
		if isMeaningfulUnitDesc(desc) && !strings.EqualFold(desc, key) {
			customLbl = desc
		}
		switch subDigit {
		case '5':
			lbl := firstNonEmpty(customLbl, fmt.Sprintf("主电气柜 %s", locCode))
			if isInstall {
				lbl += " 辅材"
			}
			return L2GroupInfo{Code: key, Location: loc, LocationFamily: "zone:" + zone + ":cabinet", LabelZh: lbl, OrderWeight: 112}
		case '6':
			lbl := firstNonEmpty(customLbl, fmt.Sprintf("控制/扩展柜 %s", locCode))
			return L2GroupInfo{Code: key, Location: loc, LocationFamily: "zone:" + zone + ":cabinet", LabelZh: lbl, OrderWeight: 122}
		case '7':
			lbl := firstNonEmpty(customLbl, fmt.Sprintf("操作箱 %s", locCode))
			return L2GroupInfo{Code: key, Location: loc, LocationFamily: "zone:" + zone + ":opbox", LabelZh: lbl, OrderWeight: 142}
		case '8':
			lbl := firstNonEmpty(customLbl, fmt.Sprintf("现场箱 %s", locCode))
			return L2GroupInfo{Code: key, Location: loc, LocationFamily: "zone:" + zone + ":box", LabelZh: lbl, OrderWeight: 152}
		case '9':
			lbl := firstNonEmpty(customLbl, fmt.Sprintf("接线盒 %s", locCode))
			return L2GroupInfo{Code: key, Location: loc, LocationFamily: "zone:" + zone + ":tbox", LabelZh: lbl, OrderWeight: 162}
		}
	}

	// 3. Generic fallback by description / explicit +location / electrical prefix
	isElec := IsElectricalL2Code(key, desc)
	loc := "Mechanical"
	fam := "mech:" + upper
	w := 200
	if isElec {
		loc = "Electrical"
		fam = "elec:general"
		w = 70
		if pm := reLocPlus.FindStringSubmatch(upper + " " + upperDesc); len(pm) == 2 {
			loc = "+" + pm[1]
			fam = "loc:" + pm[1]
		} else if strings.Contains(upperDesc, "CABINET") || strings.Contains(upperDesc, "电柜") || strings.Contains(upperDesc, "控制柜") {
			fam = "elec:cabinet"
			w = 25
		} else if strings.Contains(upperDesc, "OPERAT") || strings.Contains(upperDesc, "PANEL") || strings.Contains(upperDesc, "操作") {
			fam = "elec:opbox"
			w = 45
		} else if strings.Contains(upperDesc, "SITE") || strings.Contains(upperDesc, "LOOSE") || strings.Contains(upperDesc, "现场") {
			loc = "Site"
			fam = "elec:site"
			w = 80
		} else if strings.Contains(upperDesc, "INSTALL") || strings.Contains(upperDesc, "CABLE") || strings.HasPrefix(upper, "I") {
			fam = "elec:frame"
			w = 18
		}
	}

	return L2GroupInfo{
		Code:           key,
		Location:       loc,
		LocationFamily: fam,
		LabelZh:        firstNonEmpty(desc, key),
		OrderWeight:    w,
	}
}

func labelWithFallback(base, desc string, subNum byte) string {
	if subNum > '1' {
		return fmt.Sprintf("%s %c", base, subNum)
	}
	if desc != "" && len(desc) <= 24 && !strings.EqualFold(desc, base) {
		return base
	}
	return base
}

func isMeaningfulUnitDesc(desc string) bool {
	u := strings.ToUpper(strings.TrimSpace(desc))
	switch u {
	case "", "ELECTRICAL COMPONENTS", "INSTALLATION MATERIAL", "ELECTRIC PARTS", "FRAME ELECTRICAL", "FRAME INSTALL", "SITE MATERIAL":
		return false
	}
	return true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
