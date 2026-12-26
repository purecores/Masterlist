package main

import (
	"regexp"
	"strings"
	"unicode"
)

// isValidMaterialNo reports whether token is a genuine numeric material/part number:
// either pure ASCII digits (>= 5 digits, e.g. "851216124", "179138") or a legacy
// dotted material number (digits + "." + digits, e.g. "179138.01", "170162.01").
// Pure-English or alphabetic placeholders such as "REPLACEMENT_PC", "UPGRADE_PC",
// "NONEED_PC", "GREMIUM_PC", "REPLACEMENT_M" are strictly rejected.
func isValidMaterialNo(token string) bool {
	token = strings.TrimSpace(token)
	if len(token) < 5 {
		return false
	}
	dotIdx := -1
	for i := 0; i < len(token); i++ {
		c := token[i]
		if c >= '0' && c <= '9' {
			continue
		}
		if c == '.' && dotIdx < 0 && i >= 5 && i < len(token)-1 {
			dotIdx = i
			continue
		}
		return false
	}
	return true
}

// canonicalBrandMap maps verified brand aliases, casing inconsistencies, SAP legal
// suffixes, and confirmed typos to a single canonical display name. Only 100%-certain
// equivalences are listed here so no brand is ever mis-attributed.
var canonicalBrandMap = map[string]string{
	// Major automation & electrical brands (casing + SAP legal-entity suffixes)
	"siemens":                        "Siemens",
	"siemens ag":                     "Siemens",
	"siemens ag, zn regensburg":      "Siemens",
	"lenze":                          "Lenze",
	"lenze vertrieb gmbh":            "Lenze",
	"helu":                           "Helu",
	"helukabel":                      "Helu",
	"helukabel gmbh":                 "Helu",
	"dongan":                         "DongAn",
	"dong an":                        "DongAn",
	"riqi":                           "RiQi",
	"abb":                            "ABB",
	"abb stotz-kontakt gmbh":         "ABB",
	"moeller":                        "Moeller",
	"murr":                           "Murr",
	"murrelektronik":                 "Murr",
	"murrelektronik gmbh":            "Murr",
	"murrplastik":                    "Murrplastik",
	"murrplastik gmbh":               "Murrplastik",
	"beckhoff":                       "Beckhoff",
	"beckhoff automation gmbh&co.kg": "Beckhoff",
	"woehner":                        "Woehner",
	"zhetian":                        "ZheTian",
	"rittal":                         "Rittal",
	"phoenix":                        "Phoenix",
	"phoenix contact":                "Phoenix",
	"phoenix contact gmbh":           "Phoenix",
	"heqing":                         "HeQing",
	"heqin":                          "HeQing",
	"pfannenberg":                    "Pfannenberg",
	"pfannenberg europe gmbh":        "Pfannenberg",
	"pfa":                            "Pfannenberg",
	"leuze":                          "Leuze",
	"nord":                           "Nord",
	"physis":                         "Physis",
	"schneider":                      "Schneider",
	"schneider electric":             "Schneider",
	"schnieider":                     "Schneider",
	"schenider":                      "Schneider",
	"weyer":                          "Weyer",
	"wago":                           "WAGO",
	"wago kontakttechnik gmbh":       "WAGO",
	"tkd":                            "TKD",
	"bussmann":                       "Bussmann",
	"bussmana":                       "Bussmann",
	"finder":                         "Finder",
	"sick":                           "SICK",
	"inovance":                       "Inovance",
	"yanhai":                         "YanHai",
	"yaojing":                        "YaoJing",
	"yao jing":                       "YaoJing",
	"duometric":                      "Duometric",
	"duo metric":                     "Duometric",
	"schmersal":                      "Schmersal",
	"molex":                          "Molex",
	"meanwell":                       "MeanWell",
	"mean well":                      "MeanWell",
	"dold":                           "Dold",
	"e. dold & soehne kg":            "Dold",
	"eaton":                          "Eaton",
	"elau":                           "Elau",
	"danfoss":                        "Danfoss",
	"grl":                            "GRL",
	"tr":                             "TR",
	"sew":                            "SEW",
	"xinlan":                         "XinLan",
	"dell":                           "Dell",
	"innomotics":                     "Innomotics",
	"leipold":                        "Leipold",
	"turck":                          "Turck",
	"ifm":                            "IFM",
	"kss":                            "KSS",
	"nanyang":                        "NanYang",
	"vipa":                           "VIPA",
	"baumueller":                     "Baumueller",
	"baumüller":                      "Baumueller",
	"baumüller reparaturwerk gmbh&c": "Baumueller",
	"wenglor":                        "Wenglor",
	"balluff":                        "Balluff",
	"festo":                          "Festo",
	"harting":                        "Harting",
	"littelfuse":                     "Littelfuse",
	"littlelfuse":                    "Littelfuse",
	"d-link":                         "D-Link",
	"di-soric":                       "Di-Soric",
	"di-sosic":                       "Di-Soric",
	"gongzhan":                       "GongZhan",
	"guoxuan":                        "GuoXuan",
	"eagtop":                         "Eagtop",
	"haewa":                          "Haewa",
	"häwa":                           "Haewa",
	"lohmeier":                       "Lohmeier",
	"lohmeier schaltschrank-systeme": "Lohmeier",
	"koch":                           "Koch",
	"kock":                           "Koch",
	"michael koch gmbh":              "Koch",
	"keyence":                        "Keyence",
	"nodka":                          "Nodka",
	"siron":                          "SiRON",
	"lapp":                           "LAPP",
	"rexroth":                        "Rexroth",
	"bosch rexroth":                  "Rexroth",
	"bosch-rexroth":                  "Rexroth",
	"cembre":                         "Cembre",
	"wuerth":                         "Wuerth",
	"würth industrie service gmbh":   "Wuerth",
	"mersen":                         "Mersen",
	"omron":                          "Omron",
	"bhs":                            "BHS",
	"smc":                            "SMC",
	"hbm":                            "HBM",
	"tdk":                            "TDK",
	"szgrt":                          "SZGRT",
	"howcore":                        "HOWCORE",
	"headis":                         "Headis",
	"leizig":                         "Leizig",
	"envicool":                       "Envicool",
	"autento":                        "Autento",
	"frzcllo":                        "FRZCLLO",
	"wonsor":                         "Wonsor",
	"qichen":                         "QICHEN",
	"flagat":                         "Flagat",
	"wjonline":                       "Wjonline",
}

// hasLatinWord reports whether s contains at least one contiguous run of >= 2 ASCII
// letters (so single-letter Chinese prefixes like "S号" are NOT treated as English brands).
func hasLatinWord(s string) bool {
	run := 0
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			run++
			if run >= 2 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

// stripCJKKeepEnglish removes Han characters and their surrounding separator noise
// from a mixed Chinese+English brand string, returning only the clean English portion.
func stripCJKKeepEnglish(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	// Remove dangling separators left over from patterns like "湾测/Wonsor" or "Brand (中文)".
	out = strings.Trim(out, "/|·-:,()[] ")
	// Collapse internal repeated whitespace.
	return strings.Join(strings.Fields(out), " ")
}

// normalizeBrand standardizes manufacturer/brand names accurately:
//   - Mixed Chinese + English (with a genuine >=2-letter English word): keeps only English.
//   - Pure Chinese (or single-letter Chinese markers like "S号"): keeps Chinese untouched.
//   - Verified casing/spacing/typo/SAP-legal-suffix variants: maps to canonical brand name.
//   - Slash-joined dual English brands (e.g. "KSS/ZheTian"): normalizes each side cleanly.
func normalizeBrand(raw string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if s == "" {
		return ""
	}
	if hasCJK(s) {
		if !hasLatinWord(s) {
			return s
		}
		en := stripCJKKeepEnglish(s)
		if en == "" {
			return s
		}
		s = en
	}
	if canon, ok := canonicalBrandMap[strings.ToLower(s)]; ok {
		return canon
	}
	// Handle compound slash brands like "KSS/ZheTian" without touching single brands containing "/".
	if strings.Contains(s, "/") && !strings.Contains(s, "AWG") && !strings.Contains(s, "V") {
		parts := strings.Split(s, "/")
		changed := false
		for i, p := range parts {
			pt := strings.TrimSpace(p)
			if pt == "" {
				continue
			}
			if c, ok := canonicalBrandMap[strings.ToLower(pt)]; ok && c != pt {
				parts[i] = c
				changed = true
			} else {
				parts[i] = pt
			}
		}
		if changed {
			return strings.Join(parts, "/")
		}
	}
	return s
}

var (
	// Empty trailing parentheses commonly left in cable specs, e.g. "4G2,5mm²()" -> "4G2,5mm²".
	techEmptyParensRe = regexp.MustCompile(`\(\s*\)`)
	// European decimal comma between digits (e.g. "0,25mm²", "55,0NM", "0,28-0,40A", "30,7X30,2").
	// Checked dynamically in fixEuropeanDecimals so lists like "1,2,3" or codes like "1,5xxxD" are untouched.
	techDecCommaRe = regexp.MustCompile(`\d+,\d+`)
	// Degree Celsius spacing, e.g. "+80° C" -> "+80°C".
	techDegCRe = regexp.MustCompile(`°\s*[Cc]\b`)
	// Spaced multiplication "2 X 5" or "2 x 5" -> "2×5".
	techSpacedMulRe = regexp.MustCompile(`(\d)\s+[xX]\s+(\d)`)
	// Tight multiplication "250x150" / "12X5" / "M4x10" -> "250×150" / "12×5" / "M4×10".
	techTightMulRe = regexp.MustCompile(`(\d)[xX](\d)`)
	// Multi-letter or unambiguous engineering units attached to a preceding digit (optionally spaced).
	// Order matters: longer units first so "kHz" matches before "Hz", "VAC" before "V", "mA" before "A".
	techUnitRe = regexp.MustCompile(`(\d)\s*(mm²|mm2|MM2|qmm|QMM|k-?ohm|K-?OHM|kΩ|ohm|OHM|Ω|upm|UPM|rpm|RPM|watt|WATT|kW|KW|kw|MW|mW|W|kHz|KHZ|khz|MHz|MHZ|mhz|Hz|HZ|hz|VAC|vac|VDC|vdc|mV|V|mA|MA|A|μF|µF|uF|Nm|NM|mm|MM|cm|CM|kg|KG|bar|BAR|AWG|ms|min|m|s|h)(?:$|([^A-Za-z0-9_²³]))`)
)

func isDecimalFollowByte(s string, idx int) bool {
	if idx >= len(s) {
		return true
	}
	c := s[idx]
	switch c {
	case ' ', '\t', ';', '/', '-', ')', ']', '*', '×', '%':
		return true
	case ',':
		// Comma right after digits (e.g. "1,2,3") means this is a comma-separated list, NOT a decimal.
		return false
	case 'x', 'X':
		// Allow dimension multiplier "30,7X30,2" (x followed by digit or space+digit),
		// reject placeholder patterns like "BAF 1,5xxxD".
		j := idx + 1
		for j < len(s) && s[j] == ' ' {
			j++
		}
		return j < len(s) && s[j] >= '0' && s[j] <= '9'
	}
	// Check if followed by a known unit prefix (e.g., "0,25mm²", "42,5A", "0,5-1QMM", "1,2KW", "2,5K").
	rest := s[idx:]
	for _, u := range []string{
		"mm²", "mm2", "MM2", "qmm", "QMM", "mm", "MM", "cm", "CM",
		"VAC", "VDC", "vac", "vdc", "V", "mA", "MA", "A",
		"kW", "KW", "kw", "WATT", "watt", "W",
		"Nm", "NM", "Hz", "HZ", "kHz", "KHZ", "MHz", "MHZ",
		"kΩ", "Ω", "KOHM", "kohm", "OHM", "ohm", "K", "k",
		"bar", "BAR", "kg", "KG", "g", "m", "ms", "s", "h",
		"μF", "µF", "uF", "°", "AWG", "UPM", "rpm", "RPM",
	} {
		if strings.HasPrefix(rest, u) {
			end := len(u)
			if end >= len(rest) || !isASCIIAlphaNum(rest[end]) {
				return true
			}
		}
	}
	return false
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// fixEuropeanDecimals converts European decimal commas (e.g. "0,25mm²", "42,5A",
// "0,28-0,40A", "30,7X30,2X133,4") into standard decimal points while leaving
// comma-separated lists ("1,2,3") and model codes ("BAF 1,5xxxD") strictly untouched.
func fixEuropeanDecimals(s string) string {
	if !strings.ContainsRune(s, ',') {
		return s
	}
	locs := techDecCommaRe.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	last := 0
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		if start > 0 && s[start-1] == ',' {
			continue
		}
		if !isDecimalFollowByte(s, end) {
			continue
		}
		b.WriteString(s[last:start])
		b.WriteString(strings.Replace(s[start:end], ",", ".", 1))
		last = end
	}
	b.WriteString(s[last:])
	return b.String()
}

func canonicalTechUnit(u string) string {
	switch u {
	case "mm²", "mm2", "MM2", "qmm", "QMM":
		return "mm²"
	case "k-ohm", "K-OHM", "k-OHM", "K-ohm", "kohm", "KOHM", "kΩ":
		return "kΩ"
	case "ohm", "OHM", "Ω":
		return "Ω"
	case "upm", "UPM", "rpm", "RPM":
		return "rpm"
	case "watt", "WATT", "W":
		return "W"
	case "kW", "KW", "kw":
		return "kW"
	case "MW":
		return "MW"
	case "mW":
		return "mW"
	case "Hz", "HZ", "hz":
		return "Hz"
	case "kHz", "KHZ", "khz":
		return "kHz"
	case "MHz", "MHZ", "mhz":
		return "MHz"
	case "VAC", "vac":
		return "VAC"
	case "VDC", "vdc":
		return "VDC"
	case "V":
		return "V"
	case "mV":
		return "mV"
	case "mA", "MA":
		return "mA"
	case "A":
		return "A"
	case "μF", "µF", "uF":
		return "μF"
	case "Nm", "NM":
		return "Nm"
	case "mm", "MM":
		return "mm"
	case "cm", "CM":
		return "cm"
	case "kg", "KG":
		return "kg"
	case "bar", "BAR":
		return "bar"
	case "AWG":
		return "AWG"
	default:
		return u
	}
}

// formatTechSegment formats a single engineering parameter segment conservatively:
// cleans empty "()", normalizes European decimal commas, standardizes engineering
// units & spacing, and converts numeric dimension separators "x"/"X" to "×".
func formatTechSegment(seg string) string {
	s := strings.TrimSpace(seg)
	if s == "" {
		return ""
	}
	s = techEmptyParensRe.ReplaceAllString(s, "")
	s = fixEuropeanDecimals(s)
	s = techDegCRe.ReplaceAllString(s, "°C")
	// Convert dimension/count multipliers between digits ("6x2x24" -> "6×2×24", "2 X 5" -> "2×5").
	for i := 0; i < 3; i++ {
		next := techTightMulRe.ReplaceAllString(s, "$1×$2")
		next = techSpacedMulRe.ReplaceAllString(next, "$1×$2")
		if next == s {
			break
		}
		s = next
	}
	// Normalize engineering units & ensure single clean space between number and unit.
	s = techUnitRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := techUnitRe.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		digit, unit, tail := sub[1], sub[2], sub[3]
		// Avoid splitting cable core specs like "4G14AWG" inside the leading "4G"?
		// Here digit is "4" of "14", unit is "AWG" -> "4G14 AWG", which is clean and accurate!
		// Avoid touching "100mA/230VAC" -> "100 mA/230 VAC" (tail is "/").
		return digit + " " + canonicalTechUnit(unit) + tail
	})
	// Normalize stray spaces around "/" only when single tight pair isn't distorted, and collapse spaces.
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, ",; ")
	return s
}

func techDedupKey(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// formatTechParams splits a raw EPLAN/SAP technical parameter string safely (preserving
// European decimals), formats each item's content and units, deduplicates equivalent
// tokens (e.g. "5 kΩ, 5KOHM" -> "5 kΩ"), and joins them with clean ", " separators.
func formatTechParams(raw string) string {
	items := splitFormattedTechParams(raw)
	return strings.Join(items, ", ")
}

// splitFormattedTechParams returns the deduplicated, formatted list of individual
// technical parameters for both inline display and comma-split bullet display.
func splitFormattedTechParams(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	// Convert full-width separators and European decimal commas BEFORE splitting on commas,
	// so "4G2,5mm²(), 4G14AWG" stays ["4G2.5 mm²", "4G14 AWG"] instead of splitting "2,5".
	s = strings.ReplaceAll(s, "，", ",")
	s = strings.ReplaceAll(s, "；", ";")
	s = techEmptyParensRe.ReplaceAllString(s, "")
	s = fixEuropeanDecimals(s)

	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';'
	})
	out := make([]string, 0, len(parts))
	seen := make([]string, 0, len(parts))
	for _, p := range parts {
		ft := formatTechSegment(p)
		if ft == "" {
			continue
		}
		key := techDedupKey(ft)
		dup := false
		for _, prev := range seen {
			if prev == key {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		seen = append(seen, key)
		out = append(out, ft)
	}
	return out
}
