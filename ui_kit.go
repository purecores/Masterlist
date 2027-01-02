package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kubai087/kubai-icons/packages/mygo/line"
)

func stBorder(w float32, c s.Color) s.Attr { return s.Of(s.BorderWidth(w), s.BorderColor(c)) }
func stSize(w, h float32) s.Attr           { return s.Of(s.Width(w), s.Height(h)) }

var (
	stCenter = s.Of(s.Align(s.Center), s.Justify(s.Center))
	stFill   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	stFillH  = s.Height(s.Fill)
	// Unified Inter + Noto Sans SC font with tabular numerals so digits align in columns
	// while all Latin letters stay 100% consistent across the entire UI.
	stMono = s.Of(s.FontFeatures("tnum"))

	stIconBtn    = s.Of(stSize(28, 28), s.Radius(8), stCenter, s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	stLink       = s.Of(s.Height(22), s.Padding(0, 5), s.Radius(5), s.Align(s.Center), s.TextColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.Selection), s.TextColor(s.Palette.AccentHover)))
	stSecLabel   = s.Of(s.FontSize(11), s.FontWeight(600), s.LetterSpacing(0.35), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	stColHdr     = s.Of(s.FontSize(11), s.FontWeight(500), s.LetterSpacing(0.3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	stTitle      = s.Of(s.FontSize(16), s.FontWeight(600), s.LetterSpacing(-0.25), s.TextColor(s.Palette.Text))
	stSub        = s.Of(s.FontSize(12), s.FontWeight(400), s.TextColor(s.Palette.TextMuted))
	stSetTitle   = s.Of(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text))
	stCopyHover  = s.Of(stSize(24, 24), s.Radius(6), stCenter, s.TextColor(s.Palette.TextMuted), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	stDialogAnim = s.Of(ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Enter(s.Opacity(0), s.Scale(0.97)), s.Exit(s.Opacity(0), s.Scale(0.97)))

	// Package-level match highlight styles used by highlightSpans & unit tests.
	stMatchExact = s.Of(s.Background(s.LightDark(s.Hex("#FDE68A"), s.RGBA(234, 179, 8, 0.30))), s.TextColor(s.LightDark(s.Hex("#78350F"), s.Hex("#FEF08A"))), s.FontWeight(600), s.Padding(0, 1.5), s.Radius(3))
	stMatchFuzzy = s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent), s.FontWeight(600), s.DottedUnderline(true), s.DecorationColor(s.Palette.Accent), s.Padding(0, 1.5), s.Radius(3))
)

func hrow(fn func(), st ...s.Attr) ui.Element { return ui.Row().Style(st...).Children(fn) }
func vcol(fn func(), st ...s.Attr) ui.Element { return ui.Column().Style(st...).Children(fn) }

func (a *app) stDiv() s.Rule { return s.Rule{Width: 1, Color: a.tk().BorderSubtle} }

func (a *app) stMeta() s.Attr {
	return s.Of(stMono, s.FontSize(10.5), s.FontWeight(500), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.SingleLine(true))
}

func (a *app) paneAttr() s.Attr {
	return s.Dynamic(func() s.Attr {
		tk := a.tk()
		if a.surfaceFrostSig.Get() {
			bg := tk.PaneFrost
			if tk.GlassOnPanes {
				bg = s.Transparent
			}
			return s.Of(
				s.Radius(tk.PaneRadius), s.Background(bg),
				stBorder(1, tk.Border), s.Overflow(s.Clip),
				s.Shadow(
					s.BoxShadow{Y: 8, Blur: 26, Color: tk.PaneShadow},
					s.BoxShadow{Y: 1, Color: tk.RimTop, Inset: true},
				),
			)
		}
		return s.Of(s.Radius(tk.PaneRadius), s.Background(tk.Pane), stBorder(1, tk.Border), s.Overflow(s.Clip))
	})
}

// attachLightFieldBackdrop paints the active theme's ambient radial light orbs
// (e.g. HarmonyOS NEXT overhead light field or ColorOS 17 refractive optical stage)
// directly onto the root canvas beneath frosted/liquid-glass surfaces.
func (a *app) attachLightFieldBackdrop(el ui.Element) ui.Element {
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !a.surfaceFrostSig.Peek() {
			return
		}
		tk := a.tokensSig.Peek()
		if tk.LightOrbCount == 0 {
			return
		}
		span := max(r.W, r.H)
		for i := 0; i < tk.LightOrbCount && i < len(tk.LightOrbs); i++ {
			orb := tk.LightOrbs[i]
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: orb.CX, Y: orb.CY},
				Radius: orb.RadiusFrac * span,
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: orb.Color, At: 0},
					{Color: orb.Color.Alpha(0.32), At: 0.48},
					{Color: s.Transparent, At: 1},
				},
			}, 0)
		}
	})
	return el
}

// applyPaneOpticalMaterial binds real GPU Liquid Glass (plugins/glass) and directional
// specular rim highlights to main cards whenever the active theme requests them.
func (a *app) applyPaneOpticalMaterial(el ui.Element) ui.Element {
	el.MaterialFunc(func() ui.Material {
		if !a.surfaceFrostSig.Get() {
			return nil
		}
		tk := a.tk()
		if !tk.GlassOnPanes {
			return nil
		}
		return glass.Glass{
			Style:   tk.GlassStyle,
			Clarity: tk.GlassClarity,
			Tint:    tk.GlassTint,
		}
	})
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !a.surfaceFrostSig.Peek() {
			return
		}
		tk := a.tokensSig.Peek()
		if tk.GlassMode == GlassNone || r.W < 32 {
			return
		}
		inset := min(tk.PaneRadius, r.W*0.2)
		rimRect := ui.Rect{X: r.X + inset, Y: r.Y + 0.5, W: max(r.W-inset*2, 1), H: 1.5}
		switch tk.GlassMode {
		case GlassLightField:
			// Directional overhead skylight reflection concentrated at top-center.
			if tk.LightRimTop.IsSet() {
				p.FillGradient(rimRect, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: s.Transparent, At: 0},
						{Color: tk.LightRimTop, At: 0.5},
						{Color: s.Transparent, At: 1},
					},
				}, 0.75)
			}
		case GlassLiquid:
			// Liquid Glass specular bevel catchlight sweeping across top-left edge.
			if tk.SpecularRim.IsSet() {
				p.FillGradient(rimRect, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: s.Transparent, At: 0},
						{Color: tk.SpecularRim, At: 0.28},
						{Color: tk.SpecularRim.Alpha(0.35), At: 0.72},
						{Color: s.Transparent, At: 1},
					},
				}, 0.75)
			}
		}
	})
	return el
}

func (a *app) modalAttr() s.Attr {
	return s.Dynamic(func() s.Attr {
		tk := a.tk()
		return s.Of(
			s.Padding(18, 22), s.Gap(12), s.Radius(tk.PaneRadius+2),
			s.Background(tk.Pane), stBorder(1, tk.BorderStrong),
			s.Shadow(s.BoxShadow{Y: 20, Blur: 54, Color: tk.ModalShadow}),
		)
	})
}

func (a *app) popAttr() s.Attr {
	return s.Dynamic(func() s.Attr {
		tk := a.tk()
		return s.Of(
			s.Padding(10), s.Gap(8), s.Radius(12),
			s.Background(tk.Pane), stBorder(1, tk.BorderStrong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: tk.ModalShadow}),
		)
	})
}

func (a *app) shellCanvasStyle() s.Attr {
	c := ui.Current()
	vibrant := c.Vibrancy()
	return s.Dynamic(func() s.Attr {
		tk := a.tk()
		if !a.surfaceFrostSig.Get() {
			return s.Background(tk.Canvas)
		}
		if vibrant.Get() && tk.LightOrbCount == 0 {
			return s.Background(s.Transparent)
		}
		return ui.GradientFill(tk.CanvasGradient())
	})
}

// applyGlassMaterial attaches real GPU Liquid Glass (plugins/glass) when the
// active theme opts into glass (ColorOS 17) and frost mode is enabled.
func (a *app) applyGlassMaterial(el ui.Element, interactive bool) ui.Element {
	return el.MaterialFunc(func() ui.Material {
		tk := a.tk()
		if !a.surfaceFrostSig.Get() || !tk.UsesGlass {
			return nil
		}
		return glass.Glass{
			Style:       glass.Regular,
			Clarity:     tk.GlassClarity,
			Tint:        tk.GlassTint,
			Interactive: interactive,
		}
	})
}

func kubaiLineIcon(name string) *line.Icon {
	switch name {
	case "layout-dashboard":
		return line.LayoutDashboard()
	case "rotate-cw":
		return line.RotateCw()
	case "columns-3":
		return line.Columns()
	case "settings":
		return line.Settings()
	case "sliders-horizontal":
		return line.Sliders()
	case "arrow-up-down":
		return line.ArrowUpDown()
	case "chevron-down":
		return line.ChevronDown()
	case "chevron-left":
		return line.ChevronLeft()
	case "chevron-right":
		return line.ChevronRight()
	case "copy":
		return line.Copy()
	case "folder-open":
		return line.FolderOpen()
	case "x":
		return line.X()
	default:
		return nil
	}
}

func iconBtn(name, label string, onClick func()) ui.Element {
	hov := ui.NewSignal(false)
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).
		OnHover(func(in bool) { hov.Set(in) }).
		Style(stIconBtn).Children(func() {
		if ic := kubaiLineIcon(name); ic != nil {
			ic.View(line.Options{Size: 14, Color: s.Palette.TextMuted, Hovered: hov.Get})
		} else if ic := icon(name); ic != nil {
			ui.Icon(ic).Style(s.FontSize(14))
		}
	})
}

func accentLink(label string, onClick func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(stLink).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
	})
}

// primaryBtn renders a crisp, theme-styled filled primary button (no cheap default chrome).
func (a *app) primaryBtn(label string, onClick func(), h float32) ui.Element {
	el := ui.ButtonBase().Label(label).OnClick(onClick).Style(
		s.Height(h), s.Padding(0, 14), s.Radius(func() float32 { return a.tk().ControlRadius }),
		stCenter, s.NoShrink(true),
		s.Background(func() s.Color { return a.tk().PrimaryBg }),
		s.TextColor(func() s.Color { return a.tk().PrimaryText }),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Scale(0.98)),
		s.Disabled(s.Opacity(0.45)),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
	})
	return el
}

// secondaryBtn renders a refined quiet pill/surface button.
func (a *app) secondaryBtn(label string, onClick func(), h float32) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(onClick).Style(
		s.Height(h), s.Padding(0, 12), s.Radius(func() float32 { return a.tk().ControlRadius }),
		stCenter, s.NoShrink(true),
		s.Background(func() s.Color { return a.tk().Subtle }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().Border }),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Scale(0.98)),
		s.Disabled(s.Opacity(0.45)),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
	})
}

// segPill renders a refined recessed-track segmented control (Magpie / ColorOS style),
// with a distinct outer border so unselected items read cleanly inside their capsule.
func (a *app) segPill(sig *ui.Signal[int], labels []string, onChange func(int)) ui.Element {
	return ui.Row().Style(
		s.Padding(3), s.Gap(2), s.Radius(10), s.Align(s.Center), s.NoShrink(true),
		s.Background(func() s.Color { return a.tk().SegTrack }),
		s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().Border }),
	).Children(func() {
		for i, lbl := range labels {
			idx, text := i, lbl
			ui.ButtonBase().Label(text).OnClick(func() {
				if sig.Peek() != idx {
					sig.Set(idx)
					if onChange != nil {
						onChange(idx)
					}
				}
			}).Style(s.Dynamic(func() s.Attr {
				tk := a.tk()
				if sig.Get() == idx {
					return s.Of(
						s.Height(24), s.Padding(0, 11), s.Radius(7), stCenter,
						s.Background(tk.SegThumb), s.TextColor(tk.Text),
						s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: tk.PaneShadow}),
					)
				}
				return s.Of(
					s.Height(24), s.Padding(0, 11), s.Radius(7), stCenter,
					s.Background(s.Transparent), s.TextColor(tk.TextMuted),
					s.Hover(s.TextColor(s.Palette.Text)),
				)
			})).Children(func() {
				ui.Text(text).Style(s.FontSize(12), s.FontWeight(func() s.Weight {
					if sig.Get() == idx {
						return 600
					}
					return 450
				}), s.SingleLine(true))
			})
		}
	})
}

// settingsGroup renders a clean SaltUI / macOS / ColorOS rounded grouped settings card.
func (a *app) settingsGroup(title string, fn func()) {
	vcol(func() {
		ui.Text(title).Style(stSecLabel, s.Padding(0, 4))
		ui.Column().Dividers(a.stDiv()).Style(
			s.Radius(12), s.Padding(0, 16),
			s.Background(func() s.Color { return a.tk().Subtle }),
			s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }),
		).Children(fn)
	}, s.Gap(7))
}

// themeSwatchCard renders a visual clickable theme picker tile in Settings.
func (a *app) themeSwatchCard(prov ThemeProvider) {
	sw := prov.Swatches()
	id := prov.ID()
	ui.ButtonBase().Label(prov.Name()).OnClick(func() { a.setColorTheme(id) }).Style(s.Dynamic(func() s.Attr {
		tk := a.tk()
		active := a.colorThemeSig.Get() == id
		bd := tk.Border
		bg := tk.Subtle
		var sh s.Attr
		if active {
			bd = tk.Accent
			bg = tk.AccentSoft
			sh = s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: tk.PaneShadow})
		}
		return s.Of(
			s.Direction(s.Vertical), s.Align(s.Center), s.Padding(11, 10), s.Gap(7), s.Radius(11),
			s.Background(bg), stBorder(1.25, bd), sh,
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	})).Children(func() {
		// Symmetric left/right 14px slots keep the 3 palette dots mathematically dead-center
		// directly above the centered theme name and subtitle.
		hrow(func() {
			ui.Box().Style(stSize(14, 14), s.NoShrink(true))
			ui.Spacer()
			hrow(func() {
				for _, col := range sw {
					ui.Box().Style(stSize(13, 13), s.Radius(6.5), s.Background(col), stBorder(1, s.Palette.Border))
				}
			}, s.Gap(5), s.Align(s.Center), s.NoShrink(true))
			ui.Spacer()
			hrow(func() {
				ui.Show(func() bool { return a.colorThemeSig.Get() == id }, func() {
					if ic := icon("check"); ic != nil {
						ui.Icon(ic).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
					}
				})
			}, stSize(14, 14), stCenter, s.NoShrink(true))
		}, s.Width(s.Fill), s.Align(s.Center))
		vcol(func() {
			ui.Text(prov.Name()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(s.Palette.Text), s.TextAlign(s.Center), s.SingleLine(true))
			ui.Text(prov.Subtitle()).Style(s.FontSize(10.5), s.FontWeight(400), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.SingleLine(true))
		}, s.Width(s.Fill), s.Align(s.Center), s.Gap(2))
	})
}

func emptyState(iconName, title string) {
	vcol(func() {
		if ic := icon(iconName); ic != nil {
			ui.Icon(ic).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
		}
		ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	}, s.Grow(1), stCenter, s.Gap(8), s.Padding(36))
}

func modalHeader(titleFn func() string, onClose func()) {
	hrow(func() {
		ui.Text(titleFn).Style(stTitle, s.Grow(1))
		iconBtn("x", "关闭", onClose)
	}, s.Align(s.Center))
}
