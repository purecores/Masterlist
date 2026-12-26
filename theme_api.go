package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LightOrb describes a soft ambient radial light source painted on the window canvas
// (e.g. HarmonyOS NEXT Light Field overhead light cones or ColorOS Liquid Glass optical backdrop).
type LightOrb struct {
	CX, CY     float32 // normalized center (0..1 of canvas width/height)
	RadiusFrac float32 // radius as fraction of max(width, height)
	Color      s.Color // peak center color (fades to transparent in Oklab)
}

// GlassMode selects the optical surface model rendered by the theme.
type GlassMode uint8

const (
	GlassNone       GlassMode = iota // clean solid / frosted pane
	GlassLiquid                      // true GPU refractive Liquid Glass (lens bezel + lit rim)
	GlassLightField                  // HarmonyOS NEXT directional Light Field (overhead light cone + ceramic rim)
)

// ThemeProvider is the open theme extension interface.
// Built-in themes and external JSON themes (in <exeDir>/themes/*.json) both
// implement this interface so themes can be added or customized without
// modifying any view or business logic.
type ThemeProvider interface {
	ID() string
	Name() string
	Subtitle() string
	Swatches() [3]s.Color // [canvas, accent, card] for theme preview cards
	Resolve(dark bool) ThemeTokens
}

// ThemeTokens holds all semantic colors, radii, and material properties
// consumed by the UI layer. Views depend exclusively on ThemeTokens and
// style.Palette rather than hardcoded color globals.
type ThemeTokens struct {
	ID   string
	Dark bool

	// Canvas & surface hierarchy
	Canvas       s.Color
	CanvasTop    s.Color
	CanvasBottom s.Color
	Pane         s.Color
	PaneFrost    s.Color
	Subtle       s.Color
	Pill         s.Color
	PillHover    s.Color
	SegTrack     s.Color
	SegThumb     s.Color

	// Borders, rims & shadows
	Border       s.Color
	BorderSubtle s.Color
	BorderStrong s.Color
	RimTop       s.Color
	PaneShadow   s.Color
	ModalShadow  s.Color

	// Typography
	Text      s.Color
	TextMuted s.Color
	TextFaint s.Color

	// Brand accent & primary ink action
	Accent        s.Color
	AccentHover   s.Color
	AccentPressed s.Color
	AccentText    s.Color
	AccentSoft    s.Color
	AccentBorder  s.Color
	PrimaryBg     s.Color
	PrimaryHover  s.Color
	PrimaryText   s.Color

	// Row interaction states
	RowHover          s.Color
	RowSelected       s.Color
	RowSelectedBorder s.Color
	SelectionBar      s.Color

	// Semantic status & search highlights
	Success      s.Color
	SuccessText  s.Color
	SuccessBg    s.Color
	Warning      s.Color
	WarningText  s.Color
	WarningBg    s.Color
	Danger       s.Color
	DangerText   s.Color
	DangerBg     s.Color
	DangerBorder s.Color
	MatchExactBg s.Color
	MatchExactTx s.Color
	MatchFuzzyBg s.Color
	MatchFuzzyTx s.Color
	Scrollbar    s.Color

	// Material, optical light field & geometry
	UsesGlass     bool
	GlassMode     GlassMode
	GlassOnPanes  bool
	GlassStyle    glass.Style
	GlassClarity  float32
	GlassTint     s.Color
	SpecularRim   s.Color
	LightRimTop   s.Color
	LightOrbs     [3]LightOrb
	LightOrbCount int
	Vibrancy      mygo.Vibrancy
	PaneRadius    float32
	ControlRadius float32
}

// BuildUITheme converts ThemeTokens into a MyGo *ui.Theme so all built-in
// widgets and style.Palette.* references track the active theme live.
func (t ThemeTokens) BuildUITheme() *ui.Theme {
	var base ui.Theme
	if t.Dark {
		base = *ui.DarkTheme()
	} else {
		base = *ui.LightTheme()
	}
	base.Dark = t.Dark
	base.Background = t.Canvas
	base.Surface = t.Pane
	base.SurfaceHover = t.PillHover
	base.SurfacePressed = t.SegTrack
	base.Border = t.Border
	base.BorderStrong = t.BorderStrong
	base.Text = t.Text
	base.TextMuted = t.TextMuted
	base.Accent = t.Accent
	base.AccentHover = t.AccentHover
	base.AccentPressed = t.AccentPressed
	base.AccentText = t.AccentText
	base.Danger = t.Danger
	base.Warning = t.Warning
	base.Success = t.Success
	base.Selection = t.RowSelected
	base.Focus = t.Accent
	base.Scrollbar = t.Scrollbar
	base.Inverse = t.PrimaryBg
	base.InverseText = t.PrimaryText
	base.Radius = t.ControlRadius
	base.Spacing = 6
	base.FontSize = 13
	base.Font = uiFont
	return &base
}

// CanvasGradient returns the linear ambient gradient behind frosted panes.
func (t ThemeTokens) CanvasGradient() ui.LinearGradient {
	return ui.LinearGradient{Angle: 160, Oklab: true, From: t.CanvasTop, To: t.CanvasBottom}
}

// ThemeRegistry manages all built-in and externally registered ThemeProviders.
type ThemeRegistry struct {
	mu    sync.RWMutex
	order []string
	items map[string]ThemeProvider
}

var defaultThemeRegistry = &ThemeRegistry{
	items: make(map[string]ThemeProvider),
}

// RegisterTheme registers or replaces a ThemeProvider by its ID.
func RegisterTheme(p ThemeProvider) {
	if p == nil || strings.TrimSpace(p.ID()) == "" {
		return
	}
	defaultThemeRegistry.mu.Lock()
	defer defaultThemeRegistry.mu.Unlock()
	id := strings.ToLower(strings.TrimSpace(p.ID()))
	if _, exists := defaultThemeRegistry.items[id]; !exists {
		defaultThemeRegistry.order = append(defaultThemeRegistry.order, id)
	}
	defaultThemeRegistry.items[id] = p
}

// GetTheme returns the registered ThemeProvider for id, falling back to the default theme.
func GetTheme(id string) ThemeProvider {
	defaultThemeRegistry.mu.RLock()
	defer defaultThemeRegistry.mu.RUnlock()
	key := strings.ToLower(strings.TrimSpace(id))
	if p, ok := defaultThemeRegistry.items[key]; ok {
		return p
	}
	if p, ok := defaultThemeRegistry.items[defaultColorThemeID]; ok {
		return p
	}
	if len(defaultThemeRegistry.order) > 0 {
		return defaultThemeRegistry.items[defaultThemeRegistry.order[0]]
	}
	return colorOSTheme{}
}

// ListThemes returns all registered themes in deterministic registration order.
func ListThemes() []ThemeProvider {
	defaultThemeRegistry.mu.RLock()
	defer defaultThemeRegistry.mu.RUnlock()
	out := make([]ThemeProvider, 0, len(defaultThemeRegistry.order))
	for _, id := range defaultThemeRegistry.order {
		if p, ok := defaultThemeRegistry.items[id]; ok {
			out = append(out, p)
		}
	}
	return out
}

// ExternalThemeJSON is the public JSON schema for user-defined themes dropped
// into <exeDir>/themes/*.json. Any omitted field inherits cleanly from Base.
type ExternalThemeJSON struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Subtitle      string            `json:"subtitle,omitempty"`
	Base          string            `json:"base,omitempty"` // e.g. "coloros", "mint", "sky", "magpie", "daylight"
	UsesGlass     *bool             `json:"uses_glass,omitempty"`
	GlassClarity  *float32          `json:"glass_clarity,omitempty"`
	PaneRadius    *float32          `json:"pane_radius,omitempty"`
	ControlRadius *float32          `json:"control_radius,omitempty"`
	Light         map[string]string `json:"light,omitempty"`
	Dark          map[string]string `json:"dark,omitempty"`
}

type jsonThemeProvider struct {
	spec ExternalThemeJSON
}

func (j jsonThemeProvider) ID() string   { return j.spec.ID }
func (j jsonThemeProvider) Name() string { return valueOr(j.spec.Name, j.spec.ID) }
func (j jsonThemeProvider) Subtitle() string {
	return valueOr(j.spec.Subtitle, "外部主题")
}
func (j jsonThemeProvider) Swatches() [3]s.Color {
	tk := j.Resolve(false)
	return [3]s.Color{tk.Canvas, tk.Accent, tk.Pane}
}
func (j jsonThemeProvider) Resolve(dark bool) ThemeTokens {
	baseID := valueOr(j.spec.Base, defaultColorThemeID)
	if strings.EqualFold(baseID, j.spec.ID) {
		baseID = defaultColorThemeID
	}
	tk := GetTheme(baseID).Resolve(dark)
	tk.ID = j.spec.ID
	if j.spec.UsesGlass != nil {
		tk.UsesGlass = *j.spec.UsesGlass
	}
	if j.spec.GlassClarity != nil {
		tk.GlassClarity = *j.spec.GlassClarity
	}
	if j.spec.PaneRadius != nil {
		tk.PaneRadius = *j.spec.PaneRadius
	}
	if j.spec.ControlRadius != nil {
		tk.ControlRadius = *j.spec.ControlRadius
	}
	overrides := j.spec.Light
	if dark {
		overrides = j.spec.Dark
	}
	applyTokenOverrides(&tk, overrides)
	return tk
}

func applyTokenOverrides(tk *ThemeTokens, m map[string]string) {
	if len(m) == 0 {
		return
	}
	set := func(key string, dst *s.Color) {
		if raw, ok := m[key]; ok {
			if c, err := s.ParseHex(strings.TrimSpace(raw)); err == nil {
				*dst = c
			}
		}
	}
	set("canvas", &tk.Canvas)
	set("canvas_top", &tk.CanvasTop)
	set("canvas_bottom", &tk.CanvasBottom)
	set("pane", &tk.Pane)
	set("subtle", &tk.Subtle)
	set("pill", &tk.Pill)
	set("pill_hover", &tk.PillHover)
	set("seg_track", &tk.SegTrack)
	set("seg_thumb", &tk.SegThumb)
	set("border", &tk.Border)
	set("border_subtle", &tk.BorderSubtle)
	set("border_strong", &tk.BorderStrong)
	set("text", &tk.Text)
	set("text_muted", &tk.TextMuted)
	set("text_faint", &tk.TextFaint)
	set("accent", &tk.Accent)
	set("accent_hover", &tk.AccentHover)
	set("accent_text", &tk.AccentText)
	set("accent_soft", &tk.AccentSoft)
	set("primary_bg", &tk.PrimaryBg)
	set("primary_hover", &tk.PrimaryHover)
	set("primary_text", &tk.PrimaryText)
	set("row_hover", &tk.RowHover)
	set("row_selected", &tk.RowSelected)
	set("row_selected_border", &tk.RowSelectedBorder)
	set("selection_bar", &tk.SelectionBar)
}

// themesDir returns the external themes directory next to the executable.
func themesDir(exeDir string) string { return filepath.Join(exeDir, "themes") }

// LoadExternalThemes discovers and registers all valid *.json themes in <exeDir>/themes/.
func LoadExternalThemes(exeDir string) int {
	dir := themesDir(exeDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	loaded := 0
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var spec ExternalThemeJSON
		if json.Unmarshal(data, &spec) != nil {
			continue
		}
		if strings.TrimSpace(spec.ID) == "" {
			spec.ID = strings.TrimSuffix(name, filepath.Ext(name))
		}
		RegisterTheme(jsonThemeProvider{spec: spec})
		loaded++
	}
	return loaded
}

// ExportThemeTemplate writes a starter external theme JSON file into <exeDir>/themes/.
func ExportThemeTemplate(exeDir string) (string, error) {
	dir := themesDir(exeDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	usesGlass := true
	clarity := float32(0.42)
	tpl := ExternalThemeJSON{
		ID:           "custom-fresh",
		Name:         "自定义清新主题",
		Subtitle:     "基于 ColorOS 17 扩展",
		Base:         "coloros",
		UsesGlass:    &usesGlass,
		GlassClarity: &clarity,
		Light: map[string]string{
			"canvas":              "#F2F7F6",
			"accent":              "#0E9F6E",
			"accent_hover":        "#0B875C",
			"row_selected":        "#E6F6EF",
			"row_selected_border": "#B8E6D3",
			"selection_bar":       "#0E9F6E",
		},
		Dark: map[string]string{
			"canvas":        "#0E1514",
			"accent":        "#34D399",
			"row_selected":  "#18302A",
			"selection_bar": "#34D399",
		},
	}
	data, err := json.MarshalIndent(tpl, "", "  ")
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "custom-fresh.json")
	if err := os.WriteFile(out, data, 0o666); err != nil {
		return "", err
	}
	return out, nil
}
