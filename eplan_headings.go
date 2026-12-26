package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// HeadingDict provides bilingual EN <-> ZH lookup for EPLAN column I (Heading / 类别).
// Default mappings are embedded from real EPLAN exports; any entries saved by the user
// in <exeDir>/data/eplan-headings.json override or extend the defaults seamlessly.
type HeadingDict struct {
	mu           sync.RWMutex
	defaultEN2ZH map[string]string // lower(en) -> zh
	defaultZH2EN map[string]string // lower(zh) -> en
	customEN2ZH  map[string]string // lower(en) -> zh
	customZH2EN  map[string]string // lower(zh) -> en
	customRaw    map[string]string // original-case user map (en -> zh)
	defaultCount int
}

var globalHeadingDict = &HeadingDict{
	defaultEN2ZH: map[string]string{},
	defaultZH2EN: map[string]string{},
	customEN2ZH:  map[string]string{},
	customZH2EN:  map[string]string{},
	customRaw:    map[string]string{},
}

func initHeadingDict(exeDir string) {
	globalHeadingDict.loadDefaults(embeddedEplanHeadings)
	globalHeadingDict.LoadUserFile(exeDir)
}

func (d *HeadingDict) loadDefaults(data []byte) {
	if len(data) == 0 {
		return
	}
	var raw map[string]string
	if json.Unmarshal(data, &raw) != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.defaultEN2ZH = make(map[string]string, len(raw))
	d.defaultZH2EN = make(map[string]string, len(raw))
	d.defaultCount = 0
	// Sort keys so deterministic reverse lookup favors shorter canonical English headings.
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, en := range keys {
		enT := strings.TrimSpace(en)
		zhT := strings.TrimSpace(raw[en])
		if enT == "" || zhT == "" {
			continue
		}
		d.defaultEN2ZH[strings.ToLower(enT)] = zhT
		d.defaultCount++
		zk := strings.ToLower(zhT)
		if prev, ok := d.defaultZH2EN[zk]; !ok || len(enT) < len(prev) {
			d.defaultZH2EN[zk] = enT
		}
	}
}

func userHeadingDictPath(exeDir string) string {
	return filepath.Join(exeDir, "data", "eplan-headings.json")
}

// LoadUserFile loads optional user-maintained EN -> ZH overrides from <exeDir>/data/eplan-headings.json.
func (d *HeadingDict) LoadUserFile(exeDir string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.customEN2ZH = map[string]string{}
	d.customZH2EN = map[string]string{}
	d.customRaw = map[string]string{}
	if strings.TrimSpace(exeDir) == "" {
		return 0
	}
	data, err := os.ReadFile(userHeadingDictPath(exeDir))
	if err != nil {
		return 0
	}
	var raw map[string]string
	if json.Unmarshal(data, &raw) != nil {
		return 0
	}
	for en, zh := range raw {
		enT, zhT := strings.TrimSpace(en), strings.TrimSpace(zh)
		if enT == "" || zhT == "" {
			continue
		}
		d.customRaw[enT] = zhT
		d.customEN2ZH[strings.ToLower(enT)] = zhT
		d.customZH2EN[strings.ToLower(zhT)] = enT
	}
	return len(d.customRaw)
}

// EnsureUserFile creates a starter <exeDir>/data/eplan-headings.json if absent and returns its path.
func (d *HeadingDict) EnsureUserFile(exeDir string) (string, error) {
	path := userHeadingDictPath(exeDir)
	if fileExists(path) {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	starter := map[string]string{
		"Circuit breaker": "断路器",
		"Contactor":       "接触器",
		"Cable":           "电缆",
	}
	data, err := json.MarshalIndent(starter, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o666); err != nil {
		return "", err
	}
	d.LoadUserFile(exeDir)
	return path, nil
}

// MergeUserPairs merges newly learned or user-supplied EN -> ZH pairs into the user file.
func (d *HeadingDict) MergeUserPairs(exeDir string, pairs map[string]string) (int, error) {
	if len(pairs) == 0 || strings.TrimSpace(exeDir) == "" {
		return 0, nil
	}
	d.mu.Lock()
	added := 0
	for en, zh := range pairs {
		enT, zhT := strings.TrimSpace(en), strings.TrimSpace(zh)
		if enT == "" || zhT == "" || strings.EqualFold(enT, zhT) {
			continue
		}
		if d.customEN2ZH[strings.ToLower(enT)] == zhT {
			continue
		}
		if d.defaultEN2ZH[strings.ToLower(enT)] == zhT && d.customEN2ZH[strings.ToLower(enT)] == "" {
			continue
		}
		d.customRaw[enT] = zhT
		d.customEN2ZH[strings.ToLower(enT)] = zhT
		d.customZH2EN[strings.ToLower(zhT)] = enT
		added++
	}
	snapshot := make(map[string]string, len(d.customRaw))
	for k, v := range d.customRaw {
		snapshot[k] = v
	}
	d.mu.Unlock()
	if added == 0 {
		return 0, nil
	}
	path := userHeadingDictPath(exeDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return added, err
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return added, err
	}
	return added, os.WriteFile(path, data, 0o666)
}

func (d *HeadingDict) Counts() (defaults, custom int) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.defaultCount, len(d.customRaw)
}

// Lookup resolves raw (either English or Chinese EPLAN Heading) into (en, zh).
// User custom entries always take priority over built-in defaults.
func (d *HeadingDict) Lookup(raw string) (en, zh string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	key := strings.ToLower(raw)
	d.mu.RLock()
	defer d.mu.RUnlock()
	if hasCJK(raw) {
		if e := d.customZH2EN[key]; e != "" {
			return e, raw
		}
		if e := d.defaultZH2EN[key]; e != "" {
			return e, raw
		}
		return "", raw
	}
	if z := d.customEN2ZH[key]; z != "" {
		return raw, z
	}
	if z := d.defaultEN2ZH[key]; z != "" {
		return raw, z
	}
	return raw, ""
}

// FormatBilingual returns "English · 中文" when a counterpart exists, or raw itself.
func (d *HeadingDict) FormatBilingual(raw string) string {
	en, zh := d.Lookup(raw)
	switch {
	case en != "" && zh != "" && !strings.EqualFold(en, zh):
		return en + " · " + zh
	case en != "":
		return en
	default:
		return zh
	}
}

// Counterpart returns the translated counterpart for search indexing (EN->ZH or ZH->EN).
func (d *HeadingDict) Counterpart(raw string) string {
	en, zh := d.Lookup(raw)
	if hasCJK(raw) {
		return en
	}
	return zh
}

// splitCommaParams splits a technical parameter string by ASCII/CJK commas cleanly.
func splitCommaParams(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
