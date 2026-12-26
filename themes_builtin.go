package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
)

const defaultColorThemeID = "coloros"

func init() {
	RegisterTheme(colorOSTheme{})
	RegisterTheme(harmonyTheme{})
	RegisterTheme(mintTheme{})
	RegisterTheme(skyTheme{})
	RegisterTheme(magpieTheme{})
	RegisterTheme(daylightTheme{})
}

// sharedSemantics fills consistent, legible status & search highlight tokens.
func sharedSemantics(dark bool, accent, accentSoft, accentText s.Color) ThemeTokens {
	if !dark {
		return ThemeTokens{
			Dark:          false,
			RimTop:        s.RGBA(255, 255, 255, 0.96),
			PaneShadow:    s.RGBA(15, 28, 52, 0.055),
			ModalShadow:   s.RGBA(12, 20, 38, 0.22),
			Success:       s.Hex("#169B62"),
			SuccessText:   s.Hex("#0F7A4D"),
			SuccessBg:     s.Hex("#E7F7EF"),
			Warning:       s.Hex("#B8700A"),
			WarningText:   s.Hex("#8E5506"),
			WarningBg:     s.Hex("#FEF4DF"),
			Danger:        s.Hex("#DC3545"),
			DangerText:    s.Hex("#B4232E"),
			DangerBg:      s.Hex("#FDECEC"),
			DangerBorder:  s.Hex("#F7C6CA"),
			MatchExactBg:  s.Hex("#FDE68A"),
			MatchExactTx:  s.Hex("#78350F"),
			MatchFuzzyBg:  accentSoft,
			MatchFuzzyTx:  accent,
			Scrollbar:     s.RGBA(20, 30, 48, 0.18),
			Accent:        accent,
			AccentText:    accentText,
			AccentSoft:    accentSoft,
			PaneRadius:    13,
			ControlRadius: 8,
		}
	}
	return ThemeTokens{
		Dark:          true,
		RimTop:        s.RGBA(255, 255, 255, 0.11),
		PaneShadow:    s.RGBA(0, 0, 0, 0.36),
		ModalShadow:   s.RGBA(0, 0, 0, 0.52),
		Success:       s.Hex("#3DD68C"),
		SuccessText:   s.Hex("#6CE2AA"),
		SuccessBg:     s.RGBA(61, 214, 140, 0.14),
		Warning:       s.Hex("#F0B44C"),
		WarningText:   s.Hex("#F7CC7C"),
		WarningBg:     s.RGBA(240, 180, 76, 0.14),
		Danger:        s.Hex("#F26D6D"),
		DangerText:    s.Hex("#F89B9B"),
		DangerBg:      s.RGBA(242, 109, 109, 0.15),
		DangerBorder:  s.RGBA(242, 109, 109, 0.34),
		MatchExactBg:  s.RGBA(234, 179, 8, 0.30),
		MatchExactTx:  s.Hex("#FEF08A"),
		MatchFuzzyBg:  accentSoft,
		MatchFuzzyTx:  accent,
		Scrollbar:     s.RGBA(230, 238, 250, 0.18),
		Accent:        accent,
		AccentText:    accentText,
		AccentSoft:    accentSoft,
		PaneRadius:    13,
		ControlRadius: 8,
	}
}

// 1. ColorOS 17 液态玻璃 — True GPU lens-refracting Liquid Glass over a luminous sky-pearl optical stage.
type colorOSTheme struct{}

func (colorOSTheme) ID() string       { return "coloros" }
func (colorOSTheme) Name() string     { return "ColorOS 17 液态" }
func (colorOSTheme) Subtitle() string { return "透镜折射 · 通透冰蓝" }
func (colorOSTheme) Swatches() [3]s.Color {
	return [3]s.Color{s.Hex("#DCEBFB"), s.Hex("#1677FF"), s.Hex("#FFFFFF")}
}
func (colorOSTheme) Resolve(dark bool) ThemeTokens {
	if !dark {
		t := sharedSemantics(false, s.Hex("#1677FF"), s.Hex("#EBF3FF"), s.Hex("#FFFFFF"))
		t.ID = "coloros"
		t.Canvas = s.Hex("#E6EFFA")
		t.CanvasTop = s.Hex("#DCEAFB")
		t.CanvasBottom = s.Hex("#F2F7FD")
		t.Pane = s.Hex("#FFFFFF")
		t.PaneFrost = s.RGBA(255, 255, 255, 0.72)
		t.Subtle = s.RGBA(244, 248, 255, 0.68)
		t.Pill = s.RGBA(232, 241, 252, 0.76)
		t.PillHover = s.RGBA(221, 234, 250, 0.88)
		t.SegTrack = s.RGBA(224, 236, 250, 0.72)
		t.SegThumb = s.RGBA(255, 255, 255, 0.90)
		t.Border = s.RGBA(182, 206, 236, 0.68)
		t.BorderSubtle = s.RGBA(186, 206, 232, 0.44)
		t.BorderStrong = s.RGBA(158, 188, 224, 0.78)
		t.Text = s.Hex("#111927")
		t.TextMuted = s.Hex("#506078")
		t.TextFaint = s.Hex("#7888A0")
		t.AccentHover = s.Hex("#0F65E0")
		t.AccentPressed = s.Hex("#0B54BD")
		t.AccentBorder = s.Hex("#BDD7FF")
		t.PrimaryBg = s.Hex("#1677FF")
		t.PrimaryHover = s.Hex("#0F65E0")
		t.PrimaryText = s.Hex("#FFFFFF")
		t.RowHover = s.RGBA(22, 119, 255, 0.048)
		t.RowSelected = s.RGBA(22, 119, 255, 0.11)
		t.RowSelectedBorder = s.Transparent
		t.SelectionBar = s.Hex("#1677FF")
		t.UsesGlass = true
		t.GlassMode = GlassLiquid
		t.GlassOnPanes = true
		t.GlassStyle = glass.Regular
		t.GlassClarity = 0.56
		t.GlassTint = s.RGBA(255, 255, 255, 0.34)
		t.SpecularRim = s.RGBA(255, 255, 255, 0.92)
		t.LightOrbs = [3]LightOrb{
			{CX: 0.18, CY: 0.12, RadiusFrac: 0.55, Color: s.RGBA(96, 175, 255, 0.28)},
			{CX: 0.84, CY: 0.18, RadiusFrac: 0.50, Color: s.RGBA(120, 214, 245, 0.24)},
			{CX: 0.52, CY: 0.92, RadiusFrac: 0.52, Color: s.RGBA(168, 178, 255, 0.20)},
		}
		t.LightOrbCount = 3
		t.Vibrancy = mygo.VibrancyNone
		t.PaneRadius = 16
		t.ControlRadius = 10
		return t
	}
	t := sharedSemantics(true, s.Hex("#5FA8FF"), s.RGBA(95, 168, 255, 0.16), s.Hex("#081220"))
	t.ID = "coloros"
	t.Canvas = s.Hex("#09101A")
	t.CanvasTop = s.Hex("#0C1626")
	t.CanvasBottom = s.Hex("#080D16")
	t.Pane = s.Hex("#141E2E")
	t.PaneFrost = s.RGBA(20, 31, 48, 0.66)
	t.Subtle = s.RGBA(26, 39, 60, 0.62)
	t.Pill = s.RGBA(34, 49, 74, 0.72)
	t.PillHover = s.RGBA(44, 62, 92, 0.82)
	t.SegTrack = s.RGBA(17, 26, 41, 0.78)
	t.SegThumb = s.RGBA(40, 58, 86, 0.86)
	t.Border = s.RGBA(186, 218, 255, 0.17)
	t.BorderSubtle = s.RGBA(186, 218, 255, 0.085)
	t.BorderStrong = s.RGBA(186, 218, 255, 0.28)
	t.Text = s.Hex("#EFF4FC")
	t.TextMuted = s.Hex("#9CB0C9")
	t.TextFaint = s.Hex("#7388A4")
	t.AccentHover = s.Hex("#7AB9FF")
	t.AccentPressed = s.Hex("#4793EE")
	t.AccentBorder = s.RGBA(95, 168, 255, 0.36)
	t.PrimaryBg = s.Hex("#5FA8FF")
	t.PrimaryHover = s.Hex("#7AB9FF")
	t.PrimaryText = s.Hex("#081220")
	t.RowHover = s.RGBA(186, 218, 255, 0.055)
	t.RowSelected = s.RGBA(95, 168, 255, 0.16)
	t.RowSelectedBorder = s.Transparent
	t.SelectionBar = s.Hex("#5FA8FF")
	t.UsesGlass = true
	t.GlassMode = GlassLiquid
	t.GlassOnPanes = true
	t.GlassStyle = glass.Regular
	t.GlassClarity = 0.58
	t.GlassTint = s.RGBA(18, 30, 52, 0.32)
	t.SpecularRim = s.RGBA(200, 226, 255, 0.24)
	t.LightOrbs = [3]LightOrb{
		{CX: 0.20, CY: 0.10, RadiusFrac: 0.56, Color: s.RGBA(42, 128, 255, 0.24)},
		{CX: 0.82, CY: 0.20, RadiusFrac: 0.50, Color: s.RGBA(34, 198, 232, 0.18)},
		{CX: 0.48, CY: 0.90, RadiusFrac: 0.52, Color: s.RGBA(104, 114, 255, 0.16)},
	}
	t.LightOrbCount = 3
	t.Vibrancy = mygo.VibrancyNone
	t.PaneRadius = 16
	t.ControlRadius = 10
	return t
}

// 2. 鸿蒙光场 (HarmonyOS NEXT Light Field) — Overhead directional light dome + porcelain rim-lit surfaces.
type harmonyTheme struct{}

func (harmonyTheme) ID() string       { return "harmony" }
func (harmonyTheme) Name() string     { return "鸿蒙光场" }
func (harmonyTheme) Subtitle() string { return "顶部光域 · 瓷感微光" }
func (harmonyTheme) Swatches() [3]s.Color {
	return [3]s.Color{s.Hex("#EDF2FC"), s.Hex("#0A59F7"), s.Hex("#D9E8FF")}
}
func (harmonyTheme) Resolve(dark bool) ThemeTokens {
	if !dark {
		t := sharedSemantics(false, s.Hex("#0A59F7"), s.Hex("#EAF1FF"), s.Hex("#FFFFFF"))
		t.ID = "harmony"
		t.Canvas = s.Hex("#EEF1F7")
		t.CanvasTop = s.Hex("#E7EEFA")
		t.CanvasBottom = s.Hex("#F3F5F9")
		t.Pane = s.Hex("#FFFFFF")
		t.PaneFrost = s.RGBA(255, 255, 255, 0.80)
		t.Subtle = s.RGBA(246, 248, 253, 0.82)
		t.Pill = s.RGBA(236, 241, 250, 0.85)
		t.PillHover = s.RGBA(225, 234, 248, 0.92)
		t.SegTrack = s.RGBA(227, 234, 246, 0.82)
		t.SegThumb = s.Hex("#FFFFFF")
		t.Border = s.RGBA(212, 223, 240, 0.85)
		t.BorderSubtle = s.RGBA(224, 232, 244, 0.72)
		t.BorderStrong = s.Hex("#BFD0EA")
		t.Text = s.Hex("#121722")
		t.TextMuted = s.Hex("#556074")
		t.TextFaint = s.Hex("#7E8A9E")
		t.AccentHover = s.Hex("#0849CE")
		t.AccentPressed = s.Hex("#063BAE")
		t.AccentBorder = s.Hex("#B8D0FE")
		t.PrimaryBg = s.Hex("#0A59F7")
		t.PrimaryHover = s.Hex("#0849CE")
		t.PrimaryText = s.Hex("#FFFFFF")
		t.RowHover = s.RGBA(10, 89, 247, 0.042)
		t.RowSelected = s.RGBA(10, 89, 247, 0.095)
		t.RowSelectedBorder = s.Transparent
		t.SelectionBar = s.Hex("#0A59F7")
		t.UsesGlass = true
		t.GlassMode = GlassLightField
		t.GlassOnPanes = true
		t.GlassStyle = glass.Regular
		t.GlassClarity = 0.28
		t.GlassTint = s.RGBA(255, 255, 255, 0.56)
		t.SpecularRim = s.RGBA(255, 255, 255, 0.96)
		t.LightRimTop = s.RGBA(255, 255, 255, 0.98)
		// Overhead HarmonyOS directional radial light field (top-center azure + warm ceramic rim)
		t.LightOrbs = [3]LightOrb{
			{CX: 0.50, CY: -0.04, RadiusFrac: 0.62, Color: s.RGBA(74, 144, 255, 0.24)},
			{CX: 0.78, CY: 0.06, RadiusFrac: 0.44, Color: s.RGBA(144, 126, 255, 0.16)},
			{CX: 0.22, CY: 0.10, RadiusFrac: 0.42, Color: s.RGBA(255, 228, 196, 0.26)},
		}
		t.LightOrbCount = 3
		t.Vibrancy = mygo.VibrancyNone
		t.PaneRadius = 16
		t.ControlRadius = 10
		return t
	}
	t := sharedSemantics(true, s.Hex("#5291FF"), s.RGBA(82, 145, 255, 0.16), s.Hex("#071022"))
	t.ID = "harmony"
	t.Canvas = s.Hex("#0A0D16")
	t.CanvasTop = s.Hex("#10172B")
	t.CanvasBottom = s.Hex("#080B12")
	t.Pane = s.Hex("#141926")
	t.PaneFrost = s.RGBA(21, 27, 42, 0.76)
	t.Subtle = s.RGBA(27, 34, 52, 0.74)
	t.Pill = s.RGBA(34, 43, 66, 0.80)
	t.PillHover = s.RGBA(44, 55, 82, 0.88)
	t.SegTrack = s.RGBA(18, 24, 38, 0.84)
	t.SegThumb = s.RGBA(40, 52, 78, 0.92)
	t.Border = s.RGBA(175, 202, 255, 0.15)
	t.BorderSubtle = s.RGBA(175, 202, 255, 0.075)
	t.BorderStrong = s.RGBA(175, 202, 255, 0.26)
	t.Text = s.Hex("#F0F4FC")
	t.TextMuted = s.Hex("#99A7C2")
	t.TextFaint = s.Hex("#70809E")
	t.AccentHover = s.Hex("#73A7FF")
	t.AccentPressed = s.Hex("#3B7DF2")
	t.AccentBorder = s.RGBA(82, 145, 255, 0.36)
	t.PrimaryBg = s.Hex("#5291FF")
	t.PrimaryHover = s.Hex("#73A7FF")
	t.PrimaryText = s.Hex("#071022")
	t.RowHover = s.RGBA(175, 202, 255, 0.05)
	t.RowSelected = s.RGBA(82, 145, 255, 0.16)
	t.RowSelectedBorder = s.Transparent
	t.SelectionBar = s.Hex("#5291FF")
	t.UsesGlass = true
	t.GlassMode = GlassLightField
	t.GlassOnPanes = true
	t.GlassStyle = glass.Regular
	t.GlassClarity = 0.34
	t.GlassTint = s.RGBA(20, 28, 48, 0.46)
	t.SpecularRim = s.RGBA(190, 215, 255, 0.24)
	t.LightRimTop = s.RGBA(150, 195, 255, 0.34)
	// Overhead HarmonyOS dark cosmic light cone
	t.LightOrbs = [3]LightOrb{
		{CX: 0.50, CY: -0.05, RadiusFrac: 0.64, Color: s.RGBA(48, 118, 255, 0.30)},
		{CX: 0.80, CY: 0.08, RadiusFrac: 0.46, Color: s.RGBA(116, 86, 255, 0.22)},
		{CX: 0.20, CY: 0.14, RadiusFrac: 0.44, Color: s.RGBA(24, 184, 224, 0.16)},
	}
	t.LightOrbCount = 3
	t.Vibrancy = mygo.VibrancyNone
	t.PaneRadius = 16
	t.ControlRadius = 10
	return t
}

// 2. 清新青瓷 (Mint Dew) — Fresh sunlit jade & airy white.
type mintTheme struct{}

func (mintTheme) ID() string       { return "mint" }
func (mintTheme) Name() string     { return "清新青瓷" }
func (mintTheme) Subtitle() string { return "通透薄荷 · 护眼轻盈" }
func (mintTheme) Swatches() [3]s.Color {
	return [3]s.Color{s.Hex("#EFF7F4"), s.Hex("#0E9F6E"), s.Hex("#FFFFFF")}
}
func (mintTheme) Resolve(dark bool) ThemeTokens {
	if !dark {
		t := sharedSemantics(false, s.Hex("#0E9F6E"), s.Hex("#E7F7F0"), s.Hex("#FFFFFF"))
		t.ID = "mint"
		t.Canvas = s.Hex("#F0F6F4")
		t.CanvasTop = s.Hex("#EAF4F0")
		t.CanvasBottom = s.Hex("#F7FBFA")
		t.Pane = s.Hex("#FFFFFF")
		t.PaneFrost = s.RGBA(255, 255, 255, 0.86)
		t.Subtle = s.Hex("#F5FAF8")
		t.Pill = s.Hex("#ECF3F0")
		t.PillHover = s.Hex("#E1ECE7")
		t.SegTrack = s.Hex("#DFECE6")
		t.SegThumb = s.Hex("#FFFFFF")
		t.Border = s.Hex("#D5E5DE")
		t.BorderSubtle = s.Hex("#EAF2EE")
		t.BorderStrong = s.Hex("#BDD6CB")
		t.Text = s.Hex("#15211D")
		t.TextMuted = s.Hex("#4E655D")
		t.TextFaint = s.Hex("#779087")
		t.AccentHover = s.Hex("#0A875C")
		t.AccentPressed = s.Hex("#08704C")
		t.AccentBorder = s.Hex("#B3E6D3")
		t.PrimaryBg = s.Hex("#0E9F6E")
		t.PrimaryHover = s.Hex("#0A875C")
		t.PrimaryText = s.Hex("#FFFFFF")
		t.RowHover = s.RGBA(14, 159, 110, 0.042)
		t.RowSelected = s.RGBA(14, 159, 110, 0.10)
		t.RowSelectedBorder = s.Transparent
		t.SelectionBar = s.Hex("#0E9F6E")
		t.UsesGlass = false
		t.Vibrancy = mygo.VibrancyMica
		return t
	}
	t := sharedSemantics(true, s.Hex("#34D399"), s.RGBA(52, 211, 153, 0.16), s.Hex("#061913"))
	t.ID = "mint"
	t.Canvas = s.Hex("#0C1312")
	t.CanvasTop = s.Hex("#101A18")
	t.CanvasBottom = s.Hex("#0A100F")
	t.Pane = s.Hex("#141E1C")
	t.PaneFrost = s.RGBA(20, 30, 28, 0.82)
	t.Subtle = s.Hex("#1A2624")
	t.Pill = s.Hex("#202F2C")
	t.PillHover = s.Hex("#283B37")
	t.SegTrack = s.Hex("#13201D")
	t.SegThumb = s.Hex("#253834")
	t.Border = s.RGBA(186, 232, 216, 0.13)
	t.BorderSubtle = s.RGBA(186, 232, 216, 0.07)
	t.BorderStrong = s.RGBA(186, 232, 216, 0.24)
	t.Text = s.Hex("#ECF6F3")
	t.TextMuted = s.Hex("#97B2A9")
	t.TextFaint = s.Hex("#718C83")
	t.AccentHover = s.Hex("#55E0AE")
	t.AccentPressed = s.Hex("#22B882")
	t.AccentBorder = s.RGBA(52, 211, 153, 0.34)
	t.PrimaryBg = s.Hex("#34D399")
	t.PrimaryHover = s.Hex("#55E0AE")
	t.PrimaryText = s.Hex("#061913")
	t.RowHover = s.RGBA(186, 232, 216, 0.048)
	t.RowSelected = s.RGBA(52, 211, 153, 0.14)
	t.RowSelectedBorder = s.Transparent
	t.SelectionBar = s.Hex("#34D399")
	t.UsesGlass = false
	t.Vibrancy = mygo.VibrancyMica
	return t
}

// 3. 晴空冰蓝 (Clear Sky) — Clean Nordic glacier blue & crisp snow white.
type skyTheme struct{}

func (skyTheme) ID() string       { return "sky" }
func (skyTheme) Name() string     { return "晴空冰蓝" }
func (skyTheme) Subtitle() string { return "明亮澄澈 · 现代工具" }
func (skyTheme) Swatches() [3]s.Color {
	return [3]s.Color{s.Hex("#F2F6FC"), s.Hex("#2563EB"), s.Hex("#FFFFFF")}
}
func (skyTheme) Resolve(dark bool) ThemeTokens {
	if !dark {
		t := sharedSemantics(false, s.Hex("#2563EB"), s.Hex("#EEF4FF"), s.Hex("#FFFFFF"))
		t.ID = "sky"
		t.Canvas = s.Hex("#F3F6FB")
		t.CanvasTop = s.Hex("#EEF3FB")
		t.CanvasBottom = s.Hex("#F8FAFD")
		t.Pane = s.Hex("#FFFFFF")
		t.PaneFrost = s.RGBA(255, 255, 255, 0.88)
		t.Subtle = s.Hex("#F7F9FC")
		t.Pill = s.Hex("#EEF2F7")
		t.PillHover = s.Hex("#E3EAF3")
		t.SegTrack = s.Hex("#E3E9F3")
		t.SegThumb = s.Hex("#FFFFFF")
		t.Border = s.Hex("#DBE2EE")
		t.BorderSubtle = s.Hex("#EDF2F8")
		t.BorderStrong = s.Hex("#C5D0E1")
		t.Text = s.Hex("#161D2B")
		t.TextMuted = s.Hex("#57657A")
		t.TextFaint = s.Hex("#808FA5")
		t.AccentHover = s.Hex("#1D4ED8")
		t.AccentPressed = s.Hex("#1E40AF")
		t.AccentBorder = s.Hex("#C3D8FD")
		t.PrimaryBg = s.Hex("#2563EB")
		t.PrimaryHover = s.Hex("#1D4ED8")
		t.PrimaryText = s.Hex("#FFFFFF")
		t.RowHover = s.RGBA(37, 99, 235, 0.036)
		t.RowSelected = s.RGBA(37, 99, 235, 0.092)
		t.RowSelectedBorder = s.Transparent
		t.SelectionBar = s.Hex("#2563EB")
		t.UsesGlass = false
		t.Vibrancy = mygo.VibrancyNone
		return t
	}
	t := sharedSemantics(true, s.Hex("#60A5FA"), s.RGBA(96, 165, 250, 0.16), s.Hex("#0A1324"))
	t.ID = "sky"
	t.Canvas = s.Hex("#0E131D")
	t.CanvasTop = s.Hex("#121927")
	t.CanvasBottom = s.Hex("#0B1018")
	t.Pane = s.Hex("#161E2C")
	t.PaneFrost = s.RGBA(22, 30, 44, 0.84)
	t.Subtle = s.Hex("#1D2738")
	t.Pill = s.Hex("#232F43")
	t.PillHover = s.Hex("#2B3951")
	t.SegTrack = s.Hex("#151D2B")
	t.SegThumb = s.Hex("#283750")
	t.Border = s.RGBA(191, 212, 245, 0.13)
	t.BorderSubtle = s.RGBA(191, 212, 245, 0.07)
	t.BorderStrong = s.RGBA(191, 212, 245, 0.24)
	t.Text = s.Hex("#EEF3FA")
	t.TextMuted = s.Hex("#9AA9BF")
	t.TextFaint = s.Hex("#73849D")
	t.AccentHover = s.Hex("#82B8FC")
	t.AccentPressed = s.Hex("#3B82F6")
	t.AccentBorder = s.RGBA(96, 165, 250, 0.34)
	t.PrimaryBg = s.Hex("#60A5FA")
	t.PrimaryHover = s.Hex("#82B8FC")
	t.PrimaryText = s.Hex("#0A1324")
	t.RowHover = s.RGBA(191, 212, 245, 0.048)
	t.RowSelected = s.RGBA(96, 165, 250, 0.145)
	t.RowSelectedBorder = s.Transparent
	t.SelectionBar = s.Hex("#60A5FA")
	t.UsesGlass = false
	t.Vibrancy = mygo.VibrancyNone
	return t
}

// 5. 极简墨白 (Magpie Pure) — Quiet gallery white + ink-black primary action + indigo focus.
type magpieTheme struct{}

func (magpieTheme) ID() string       { return "magpie" }
func (magpieTheme) Name() string     { return "极简墨白" }
func (magpieTheme) Subtitle() string { return "素白纸面 · 墨黑主钮" }
func (magpieTheme) Swatches() [3]s.Color {
	return [3]s.Color{s.Hex("#F4F4F6"), s.Hex("#1C1C21"), s.Hex("#4F46E5")}
}
func (magpieTheme) Resolve(dark bool) ThemeTokens {
	if !dark {
		t := sharedSemantics(false, s.Hex("#4F46E5"), s.Hex("#EFEEFE"), s.Hex("#FFFFFF"))
		t.ID = "magpie"
		t.Canvas = s.Hex("#F4F4F6")
		t.CanvasTop = s.Hex("#F2F2F5")
		t.CanvasBottom = s.Hex("#F7F7F9")
		t.Pane = s.Hex("#FFFFFF")
		t.PaneFrost = s.RGBA(255, 255, 255, 0.90)
		t.Subtle = s.Hex("#F9F9FB")
		t.Pill = s.Hex("#F1F1F4")
		t.PillHover = s.Hex("#E8E8EE")
		t.SegTrack = s.Hex("#E4E4EC")
		t.SegThumb = s.Hex("#FFFFFF")
		t.Border = s.Hex("#DFDFE6")
		t.BorderSubtle = s.Hex("#EEEEF3")
		t.BorderStrong = s.Hex("#C9C9D3")
		t.Text = s.Hex("#1B1B20")
		t.TextMuted = s.Hex("#5B5B64")
		t.TextFaint = s.Hex("#81818B")
		t.AccentHover = s.Hex("#4338CA")
		t.AccentPressed = s.Hex("#3730A3")
		t.AccentBorder = s.Hex("#CFCBF9")
		t.PrimaryBg = s.Hex("#1C1C21")
		t.PrimaryHover = s.Hex("#32323A")
		t.PrimaryText = s.Hex("#FFFFFF")
		t.RowHover = s.RGBA(28, 28, 33, 0.036)
		t.RowSelected = s.RGBA(79, 70, 229, 0.088)
		t.RowSelectedBorder = s.Transparent
		t.SelectionBar = s.Hex("#4F46E5")
		t.UsesGlass = false
		t.Vibrancy = mygo.VibrancyNone
		return t
	}
	t := sharedSemantics(true, s.Hex("#818CF8"), s.RGBA(129, 140, 248, 0.16), s.Hex("#0E0E18"))
	t.ID = "magpie"
	t.Canvas = s.Hex("#16161A")
	t.CanvasTop = s.Hex("#19191E")
	t.CanvasBottom = s.Hex("#141418")
	t.Pane = s.Hex("#202026")
	t.PaneFrost = s.RGBA(32, 32, 38, 0.86)
	t.Subtle = s.Hex("#26262E")
	t.Pill = s.Hex("#2D2D36")
	t.PillHover = s.Hex("#363641")
	t.SegTrack = s.Hex("#1E1E25")
	t.SegThumb = s.Hex("#34343F")
	t.Border = s.Hex("#353540")
	t.BorderSubtle = s.Hex("#2A2A33")
	t.BorderStrong = s.Hex("#484855")
	t.Text = s.Hex("#EFEFF3")
	t.TextMuted = s.Hex("#A5A5AF")
	t.TextFaint = s.Hex("#7D7D88")
	t.AccentHover = s.Hex("#A5B4FC")
	t.AccentPressed = s.Hex("#6366F1")
	t.AccentBorder = s.RGBA(129, 140, 248, 0.34)
	t.PrimaryBg = s.Hex("#EDEDF1")
	t.PrimaryHover = s.Hex("#FFFFFF")
	t.PrimaryText = s.Hex("#16161A")
	t.RowHover = s.RGBA(255, 255, 255, 0.042)
	t.RowSelected = s.RGBA(129, 140, 248, 0.145)
	t.RowSelectedBorder = s.Transparent
	t.SelectionBar = s.Hex("#818CF8")
	t.UsesGlass = false
	t.Vibrancy = mygo.VibrancyNone
	return t
}

// 5. 晨光暖纸 (Warm Daylight) — Bright ivory paper + refined amber-terracotta accent.
type daylightTheme struct{}

func (daylightTheme) ID() string       { return "daylight" }
func (daylightTheme) Name() string     { return "晨光暖纸" }
func (daylightTheme) Subtitle() string { return "柔和象牙 · 温暖耐看" }
func (daylightTheme) Swatches() [3]s.Color {
	return [3]s.Color{s.Hex("#F7F5F0"), s.Hex("#C26D2D"), s.Hex("#FFFFFF")}
}
func (daylightTheme) Resolve(dark bool) ThemeTokens {
	if !dark {
		t := sharedSemantics(false, s.Hex("#C26D2D"), s.Hex("#FBF0E4"), s.Hex("#FFFFFF"))
		t.ID = "daylight"
		t.Canvas = s.Hex("#F6F4EE")
		t.CanvasTop = s.Hex("#F3F0E8")
		t.CanvasBottom = s.Hex("#FAF9F5")
		t.Pane = s.Hex("#FFFFFF")
		t.PaneFrost = s.RGBA(255, 255, 255, 0.88)
		t.Subtle = s.Hex("#FAF8F4")
		t.Pill = s.Hex("#F1EEE7")
		t.PillHover = s.Hex("#E7E2D8")
		t.SegTrack = s.Hex("#E6E0D6")
		t.SegThumb = s.Hex("#FFFFFF")
		t.Border = s.Hex("#E0DAD0")
		t.BorderSubtle = s.Hex("#EFEAE2")
		t.BorderStrong = s.Hex("#CAC2B4")
		t.Text = s.Hex("#1E1B17")
		t.TextMuted = s.Hex("#625B51")
		t.TextFaint = s.Hex("#8B8378")
		t.AccentHover = s.Hex("#A85B22")
		t.AccentPressed = s.Hex("#8E4B1A")
		t.AccentBorder = s.Hex("#F0CEAE")
		t.PrimaryBg = s.Hex("#C26D2D")
		t.PrimaryHover = s.Hex("#A85B22")
		t.PrimaryText = s.Hex("#FFFFFF")
		t.RowHover = s.RGBA(194, 109, 45, 0.04)
		t.RowSelected = s.RGBA(194, 109, 45, 0.10)
		t.RowSelectedBorder = s.Transparent
		t.SelectionBar = s.Hex("#C26D2D")
		t.UsesGlass = false
		t.Vibrancy = mygo.VibrancyNone
		return t
	}
	t := sharedSemantics(true, s.Hex("#E89D5E"), s.RGBA(232, 157, 94, 0.16), s.Hex("#1C130B"))
	t.ID = "daylight"
	t.Canvas = s.Hex("#151311")
	t.CanvasTop = s.Hex("#1A1714")
	t.CanvasBottom = s.Hex("#12100E")
	t.Pane = s.Hex("#1F1C19")
	t.PaneFrost = s.RGBA(31, 28, 25, 0.84)
	t.Subtle = s.Hex("#26221E")
	t.Pill = s.Hex("#2E2924")
	t.PillHover = s.Hex("#38322C")
	t.SegTrack = s.Hex("#1D1A16")
	t.SegThumb = s.Hex("#36302A")
	t.Border = s.RGBA(235, 220, 200, 0.13)
	t.BorderSubtle = s.RGBA(235, 220, 200, 0.07)
	t.BorderStrong = s.RGBA(235, 220, 200, 0.24)
	t.Text = s.Hex("#F3EEE7")
	t.TextMuted = s.Hex("#ACA296")
	t.TextFaint = s.Hex("#857B70")
	t.AccentHover = s.Hex("#F2B37D")
	t.AccentPressed = s.Hex("#D48444")
	t.AccentBorder = s.RGBA(232, 157, 94, 0.34)
	t.PrimaryBg = s.Hex("#E89D5E")
	t.PrimaryHover = s.Hex("#F2B37D")
	t.PrimaryText = s.Hex("#1C130B")
	t.RowHover = s.RGBA(255, 245, 230, 0.045)
	t.RowSelected = s.RGBA(232, 157, 94, 0.14)
	t.RowSelectedBorder = s.Transparent
	t.SelectionBar = s.Hex("#E89D5E")
	t.UsesGlass = false
	t.Vibrancy = mygo.VibrancyNone
	return t
}
