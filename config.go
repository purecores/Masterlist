package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type SortMode string

const (
	SortSourceOrder  SortMode = "source"
	SortBHS          SortMode = "bhs"
	SortName         SortMode = "name"
	SortManufacturer SortMode = "manufacturer"
	SortSpec         SortMode = "spec"
	SortUpdated      SortMode = "updated"

	defaultMasterlistPath         = `W:\TD\1_部门资料 Section\TE\2.1_E Parts Database\2.1.2_Master list-总表`
	defaultDatasheetA             = `D:\Knowledge\MM01\Datasheet`
	defaultDatasheetB             = `W:\TD\1_部门资料 Section\TE\2.1_E Parts Database\2.1.1_Data sheet`
	defaultPDFNewPartsPath        = `W:\TD\1_部门资料 Section\TE\2.1_E Parts Database\2.1.1_Data sheet\NEW PARTS`
	uiRadius              float32 = 8
	uiFont                        = "Inter, Noto Sans SC, Segoe UI Variable, Microsoft YaHei UI, sans-serif"
	monoFont                      = "Maple Mono, JetBrains Mono, Consolas, monospace"
)

type Config struct {
	DatasheetPaths        []string `json:"datasheet_paths"`
	MasterlistPaths       []string `json:"masterlist_paths"`
	Theme                 string   `json:"theme"`
	TrayEnabled           bool     `json:"tray_enabled"`
	CloseToTray           bool     `json:"close_to_tray"`
	ReadOnlyPDF           bool     `json:"read_only_pdf"`
	PDFReaderPath         string   `json:"pdf_reader_path"`
	SortMode              SortMode `json:"sort_mode"`
	SortDesc              bool     `json:"sort_desc"`
	CategoryFilter        string   `json:"category_filter"`
	ManufacturerFilter    string   `json:"manufacturer_filter"`
	DatasheetOnly         bool     `json:"datasheet_only"`
	PDFIndexMaxAgeMinutes int      `json:"pdf_index_max_age_minutes"`
	PDFAutoSyncHours      int      `json:"pdf_auto_sync_hours"`
	PDFNewPartsPath       string   `json:"pdf_new_parts_path"`
	DetailPinned          bool     `json:"detail_pinned"`
	OpenExcelPassword     bool     `json:"open_excel_password"`
	ExcelPassword         string   `json:"excel_password"`
	AutoSyncMinutes       int      `json:"auto_sync_minutes"`
	FontScale             float64  `json:"font_scale"`
	ExcludedWorkbooks     []string `json:"excluded_workbooks"`
	EplanExcelPath        string   `json:"eplan_excel_path"`
	SAPExcelPath          string   `json:"sap_excel_path"`
	EplanImageDir         string   `json:"eplan_image_dir"`
	ColorTheme            string   `json:"color_theme"`
	SurfaceStyle          string   `json:"surface_style"`
	ListDensity           string   `json:"list_density"`
	SplitTechParams       bool     `json:"split_tech_params"`
}

func defaultConfig() Config {
	return Config{
		DatasheetPaths:        []string{defaultDatasheetA, defaultDatasheetB},
		MasterlistPaths:       []string{defaultMasterlistPath},
		PDFNewPartsPath:       defaultPDFNewPartsPath,
		PDFAutoSyncHours:      24,
		PDFIndexMaxAgeMinutes: 24 * 60,
		Theme:                 "auto", ColorTheme: defaultColorThemeID,
		SurfaceStyle: "frost", ListDensity: "compact",
		TrayEnabled: true, CloseToTray: true,
		SortMode: SortBHS, SortDesc: true, DetailPinned: true, AutoSyncMinutes: 60, FontScale: 1.0,
	}
}

func loadConfig(exeDir string) Config {
	cfg := defaultConfig()
	data, err := os.ReadFile(filepath.Join(exeDir, "config.json"))
	if err != nil {
		return cfg
	}
	var loaded Config
	if json.Unmarshal(data, &loaded) != nil {
		return cfg
	}
	if len(loaded.DatasheetPaths) > 0 {
		cfg.DatasheetPaths = cleanPathList(loaded.DatasheetPaths)
	}
	if len(loaded.MasterlistPaths) > 0 {
		cfg.MasterlistPaths = cleanPathList(loaded.MasterlistPaths)
	}
	if loaded.Theme == "light" || loaded.Theme == "dark" || loaded.Theme == "auto" {
		cfg.Theme = loaded.Theme
	}
	if sortModeLabel(loaded.SortMode) != "" && loaded.SortMode != "" {
		cfg.SortMode = loaded.SortMode
	}
	cfg.CategoryFilter = strings.TrimSpace(loaded.CategoryFilter)
	cfg.ManufacturerFilter = strings.TrimSpace(loaded.ManufacturerFilter)
	cfg.DatasheetOnly = loaded.DatasheetOnly
	cfg.PDFReaderPath = strings.TrimSpace(loaded.PDFReaderPath)
	cfg.ExcelPassword = strings.TrimSpace(loaded.ExcelPassword)
	cfg.AutoSyncMinutes = max(loaded.AutoSyncMinutes, 0)
	cfg.PDFIndexMaxAgeMinutes = max(loaded.PDFIndexMaxAgeMinutes, 0)
	if p := cleanPathEntry(loaded.PDFNewPartsPath); p != "" {
		cfg.PDFNewPartsPath = p
	}
	if loaded.FontScale >= 0.8 && loaded.FontScale <= 1.5 {
		cfg.FontScale = loaded.FontScale
	}
	if len(loaded.ExcludedWorkbooks) > 0 {
		cfg.ExcludedWorkbooks = cleanPathList(loaded.ExcludedWorkbooks)
	}
	cfg.EplanExcelPath = cleanPathEntry(loaded.EplanExcelPath)
	cfg.SAPExcelPath = cleanPathEntry(loaded.SAPExcelPath)
	cfg.EplanImageDir = cleanPathEntry(loaded.EplanImageDir)
	if strings.TrimSpace(loaded.ColorTheme) != "" {
		cfg.ColorTheme = strings.ToLower(strings.TrimSpace(loaded.ColorTheme))
	}
	if loaded.SurfaceStyle == "frost" || loaded.SurfaceStyle == "clean" {
		cfg.SurfaceStyle = loaded.SurfaceStyle
	}
	if loaded.ListDensity == "compact" || loaded.ListDensity == "comfort" {
		cfg.ListDensity = loaded.ListDensity
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) == nil {
		if v, ok := raw["pdf_auto_sync_hours"]; ok {
			var h int
			if json.Unmarshal(v, &h) == nil {
				cfg.PDFAutoSyncHours = max(h, 0)
			}
		}
		for k, dst := range map[string]*bool{
			"sort_desc": &cfg.SortDesc, "tray_enabled": &cfg.TrayEnabled, "close_to_tray": &cfg.CloseToTray,
			"read_only_pdf": &cfg.ReadOnlyPDF, "datasheet_only": &cfg.DatasheetOnly,
			"detail_pinned": &cfg.DetailPinned, "open_excel_password": &cfg.OpenExcelPassword,
			"split_tech_params": &cfg.SplitTechParams,
		} {
			if v, ok := raw[k]; ok {
				_ = json.Unmarshal(v, dst)
			}
		}
	}
	return cfg
}

func saveConfig(exeDir string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(exeDir, "config.json"), data, 0o666)
}

func cleanPathEntry(p string) string {
	return strings.Trim(strings.TrimSpace(p), `"'`)
}

func cleanPathList(list []string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

var sortModes = []struct {
	mode  SortMode
	label string
}{
	{SortSourceOrder, "原表顺序"}, {SortBHS, "零件号"}, {SortName, "元件名称"},
	{SortManufacturer, "品牌/供应商"}, {SortSpec, "型号 / 规格"}, {SortUpdated, "最近修改"},
}

func sortModeOptions() []string {
	out := make([]string, len(sortModes))
	for i, m := range sortModes {
		out[i] = m.label
	}
	return out
}

func sortModeLabel(m SortMode) string {
	for _, sm := range sortModes {
		if sm.mode == m {
			return sm.label
		}
	}
	return "原表顺序"
}

func sortModeFromLabel(label string) SortMode {
	for _, sm := range sortModes {
		if sm.label == label {
			return sm.mode
		}
	}
	return SortSourceOrder
}

func expandWindowsEnv(p string) string {
	for {
		i := strings.IndexByte(p, '%')
		if i < 0 {
			break
		}
		j := strings.IndexByte(p[i+1:], '%')
		if j < 0 {
			break
		}
		j += i + 1
		if val, ok := os.LookupEnv(p[i+1 : j]); ok {
			p = p[:i] + val + p[j+1:]
		} else {
			p = p[:i] + "%\x00%" + p[j+1:]
		}
	}
	return strings.ReplaceAll(p, "%\x00%", "%")
}

func resolveConfiguredDir(exeDir, configured string) string {
	p := strings.Trim(os.ExpandEnv(expandWindowsEnv(strings.TrimSpace(configured))), `"`)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, `//`) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(exeDir, p))
}

func resolveExcelPath(exeDir string, paths []string, filename string) string {
	if filename == "" {
		return ""
	}
	for _, p := range paths {
		dir := p
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(exeDir, dir)
		}
		if cand := filepath.Join(dir, filename); fileExists(cand) {
			if abs, err := filepath.Abs(cand); err == nil {
				return abs
			}
			return cand
		}
	}
	return ""
}

func resolveAllExcelPaths(exeDir, fileName string, paths []string) []string {
	var out []string
	for _, p := range paths {
		if dir := resolveConfiguredDir(exeDir, p); dir != "" {
			if c := filepath.Join(dir, fileName); fileExists(c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func resolveSourceExcelPath(exeDir, fileName string, paths []string) string {
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return ""
	}
	if hits := resolveAllExcelPaths(exeDir, fileName, paths); len(hits) > 0 {
		return hits[0]
	}
	stem := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	for _, p := range paths {
		dir := resolveConfiguredDir(exeDir, p)
		if dir == "" {
			continue
		}
		for _, ext := range []string{".xlsx", ".xlsm", ".xls"} {
			if c := filepath.Join(dir, stem+ext); fileExists(c) {
				return c
			}
		}
	}
	return ""
}

type DirCountStatus struct {
	ConfiguredPath, ResolvedPath string
	Exists                       bool
	FileCount                    int
}

func checkExcelDirStatuses(baseDir string, paths []string) []DirCountStatus {
	var list []DirCountStatus
	for _, p := range paths {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		resolved := trimmed
		if !filepath.IsAbs(resolved) && !strings.HasPrefix(resolved, `\\`) {
			resolved = filepath.Join(baseDir, resolved)
		}
		if abs, err := filepath.Abs(resolved); err == nil {
			resolved = abs
		}
		st := DirCountStatus{ConfiguredPath: trimmed, ResolvedPath: resolved}
		if fi, err := os.Stat(resolved); err == nil && fi.IsDir() {
			st.Exists = true
			if entries, err := os.ReadDir(resolved); err == nil {
				for _, e := range entries {
					if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".xlsx") {
						st.FileCount++
					}
				}
			}
		}
		list = append(list, st)
	}
	return list
}

func fileExists(path string) bool { fi, err := os.Stat(path); return err == nil && !fi.IsDir() }

var fileNameSanitizer = strings.NewReplacer(`\`, `_`, `"`, `_`, "*", "_", "?", "_", "<", "_", ">", "_", ":", "_", "|", "_", "/", "_")

func sanitizeFileName(name string) string { return strings.TrimSpace(fileNameSanitizer.Replace(name)) }

func readerCandidates(configured string) []string {
	var out []string
	if t := strings.TrimSpace(configured); t != "" {
		out = append(out, t)
	}
	pf, pf86, local := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")
	for _, dir := range []string{pf, pf86, local} {
		if dir != "" {
			out = append(out, filepath.Join(dir, "SumatraPDF", "SumatraPDF.exe"), filepath.Join(dir, "Programs", "SumatraPDF", "SumatraPDF.exe"))
		}
	}
	for _, dir := range []string{pf, pf86} {
		if dir != "" {
			for _, rel := range []string{
				`Adobe\Acrobat DC\Acrobat\Acrobat.exe`, `Adobe\Acrobat Reader DC\Reader\AcroRd32.exe`,
				`Adobe\Acrobat Reader DC\Reader\Acrobat.exe`, `Adobe\Acrobat Reader\Reader\AcroRd32.exe`,
			} {
				out = append(out, filepath.Join(dir, rel))
			}
		}
	}
	for _, dir := range []string{pf, pf86, local} {
		if dir != "" {
			out = append(out, filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	return out
}

func cleanPDFReaderArgument(p string) string {
	p = strings.Trim(strings.TrimSpace(os.ExpandEnv(p)), `"`)
	if p == "" || !fileExists(p) {
		return ""
	}
	return p
}

// Palette kept for backward compatibility with existing unit tests.
type Palette struct{ IsDark bool }

var (
	lightPalette = Palette{IsDark: false}
	darkPalette  = Palette{IsDark: true}
)

func clampFontScale(v float64) float32 {
	if v == 0 {
		return 1
	}
	return float32(min(max(v, 0.8), 1.5))
}

func (a *app) theme() *Palette {
	if a.lightTheme {
		return &lightPalette
	}
	return &darkPalette
}
