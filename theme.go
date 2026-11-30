package main

import "github.com/egoist/mygo/ui"

type statusTone struct {
	dot  ui.Color
	text ui.Color
	name string
}

// Palette is the art direction of the app: a technical drawing sheet. The
// light theme is drafting paper with graphite rules; the dark theme is the
// same sheet at night, in blueprint ink. Identifiers, rules and the active
// selection are the only places colour is allowed.
type Palette struct {
	IsDark        bool
	AppBg         ui.Color
	SidebarBg     ui.Color
	MainBg        ui.Color
	StatusBarBg   ui.Color
	Surface       ui.Color
	SurfaceHover  ui.Color
	SurfaceActive ui.Color
	RowEven       ui.Color
	RowOdd        ui.Color
	RowHover      ui.Color
	RowSelected   ui.Color
	Border        ui.Color
	BorderSubtle  ui.Color
	BorderStrong  ui.Color
	Divider       ui.Color
	Text          ui.Color
	TextMuted     ui.Color
	TextFaint     ui.Color
	Accent        ui.Color
	AccentHover   ui.Color
	AccentPressed ui.Color
	AccentText    ui.Color
	AccentCyan    ui.Color
	AccentCyanBg  ui.Color
	Success       ui.Color
	SuccessText   ui.Color
	Warning       ui.Color
	WarningText   ui.Color
	Danger        ui.Color
	DangerText    ui.Color
}

// Light: drafting paper, graphite rules, one blueprint blue for parts.
var lightPalette = Palette{
	IsDark:        false,
	AppBg:         ui.Hex("#E6E4DE"),
	SidebarBg:     ui.Hex("#EFEDE7"),
	MainBg:        ui.Hex("#F7F6F2"),
	StatusBarBg:   ui.Hex("#EDEBE5"),
	Surface:       ui.Hex("#FFFFFF"),
	SurfaceHover:  ui.Hex("#F1EFE9"),
	SurfaceActive: ui.Hex("#E4E1D9"),
	RowEven:       ui.Hex("#F7F6F2"),
	RowOdd:        ui.Hex("#F2F1EC"),
	RowHover:      ui.Hex("#EDF0F3"),
	RowSelected:   ui.Hex("#E3ECF7"),
	Border:        ui.Hex("#D6D2C8"),
	BorderSubtle:  ui.Hex("#E2DFD7"),
	BorderStrong:  ui.Hex("#B9B4A8"),
	Divider:       ui.Hex("#DDD9D0"),
	Text:          ui.Hex("#1A1B1D"),
	TextMuted:     ui.Hex("#575A5E"),
	TextFaint:     ui.Hex("#83878C"),
	Accent:        ui.Hex("#164F8C"),
	AccentHover:   ui.Hex("#123F70"),
	AccentPressed: ui.Hex("#0E3157"),
	AccentText:    ui.Hex("#FFFFFF"),
	AccentCyan:    ui.Hex("#164F8C"),
	AccentCyanBg:  ui.Hex("#EAF1F8"),
	Success:       ui.Hex("#2C6E4F"),
	SuccessText:   ui.Hex("#1F5A3E"),
	Warning:       ui.Hex("#8A5A12"),
	WarningText:   ui.Hex("#744A0C"),
	Danger:        ui.Hex("#9B2C24"),
	DangerText:    ui.Hex("#7F221B"),
}

// Dark: blueprint ink, chalk rules, the same blue lifted for contrast.
var darkPalette = Palette{
	IsDark:        true,
	AppBg:         ui.Hex("#0B0F14"),
	SidebarBg:     ui.Hex("#10161D"),
	MainBg:        ui.Hex("#0E141A"),
	StatusBarBg:   ui.Hex("#0A0E13"),
	Surface:       ui.Hex("#161E26"),
	SurfaceHover:  ui.Hex("#1C2630"),
	SurfaceActive: ui.Hex("#233042"),
	RowEven:       ui.Hex("#0E141A"),
	RowOdd:        ui.Hex("#111820"),
	RowHover:      ui.Hex("#16202A"),
	RowSelected:   ui.Hex("#12283F"),
	Border:        ui.RGBA(214, 226, 236, 0.14),
	BorderSubtle:  ui.RGBA(214, 226, 236, 0.07),
	BorderStrong:  ui.RGBA(214, 226, 236, 0.26),
	Divider:       ui.RGBA(214, 226, 236, 0.10),
	Text:          ui.Hex("#E8ECEF"),
	TextMuted:     ui.Hex("#9AA7B2"),
	TextFaint:     ui.Hex("#6E7D8A"),
	Accent:        ui.Hex("#6BA6F2"),
	AccentHover:   ui.Hex("#8CBDFC"),
	AccentPressed: ui.Hex("#4E8CD8"),
	AccentText:    ui.Hex("#0B0F14"),
	AccentCyan:    ui.Hex("#8CC3FF"),
	AccentCyanBg:  ui.RGBA(86, 148, 224, 0.16),
	Success:       ui.Hex("#4FB488"),
	SuccessText:   ui.Hex("#7ACDA6"),
	Warning:       ui.Hex("#D9A441"),
	WarningText:   ui.Hex("#EBC16E"),
	Danger:        ui.Hex("#D96A62"),
	DangerText:    ui.Hex("#EE9189"),
}

// A single radius for every control keeps the sheet's rules and boxes
// consistent: 4 DIPs, like a drafting stencil, not a pill.
const uiRadius float32 = 4

// uiFontScale is the app-wide text scale, set at the start of each view
// build from the saved setting; sf applies it to the explicit sizes in the
// layouts, while setupTheme applies it to the widget theme.
var uiFontScale float32 = 1

func sf(v float32) float32 { return v * uiFontScale }

func clampFontScale(v float64) float32 {
	if v < 0.8 {
		return 0.8
	}
	if v > 1.5 {
		return 1.5
	}
	if v == 0 {
		return 1
	}
	return float32(v)
}

func (a *app) theme() *Palette {
	if a.lightTheme {
		return &lightPalette
	}
	return &darkPalette
}

func statusInfo(status string, isLight bool) statusTone {
	pal := &darkPalette
	if isLight {
		pal = &lightPalette
	}
	switch status {
	case "inactive":
		return statusTone{dot: pal.TextFaint, text: pal.TextMuted, name: "停用"}
	case "obsolete":
		return statusTone{dot: pal.Warning, text: pal.WarningText, name: "历史"}
	default:
		return statusTone{dot: pal.Success, text: pal.SuccessText, name: "有效"}
	}
}

// setupTheme gives the widgets the same sheet: one family, four scale steps,
// tabular figures for the numbers, and a single radius throughout.
func setupTheme(base *ui.Theme, isLight bool) *ui.Theme {
	var t ui.Theme
	pal := &darkPalette
	if isLight {
		pal = &lightPalette
		t = *ui.LightTheme()
		t.Scrollbar = ui.RGBA(26, 27, 29, 0.22)
	} else {
		t = *ui.DarkTheme()
		t.Scrollbar = ui.RGBA(232, 236, 239, 0.20)
	}
	t.Background = pal.MainBg
	t.Surface = pal.Surface
	t.SurfaceHover = pal.SurfaceHover
	t.SurfacePressed = pal.SurfaceActive
	t.Border = pal.Border
	t.Text = pal.Text
	t.TextMuted = pal.TextMuted
	t.Accent = pal.Accent
	t.AccentHover = pal.AccentHover
	t.AccentPressed = pal.AccentPressed
	t.AccentText = pal.AccentText
	t.Selection = pal.RowSelected
	t.Radius = uiRadius
	t.Spacing = 4
	t.FontSize = sf(13)
	t.Font = "Segoe UI, Microsoft YaHei UI, PingFang SC, sans-serif"
	return &t
}
