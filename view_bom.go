package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kubai087/kubai-icons/packages/mygo/line"

	"masterlist-native/bomdiff"
)

// bomWorkspaceView renders the full-featured, corrugated-line universal BOM Diff workspace
// using Masterlist's exact optical surfaces, 6-theme tokens, and restrained visual language.
func (a *app) bomWorkspaceView() {
	vcol(func() {
		a.bomFileStrip()
		ui.Show(a.bom.hasDataSig.Get, func() {
			a.bomKpiStrip()
			a.bomSubToolbar()
			card := vcol(func() {
				ui.Dynamic(func() {
					tab := a.bom.subTabSig.Get()
					switch tab {
					case 0:
						a.bomReallocTreeView()
					case 1:
						a.bomDiffListView()
					default:
						a.bomHealthAndVcView()
					}
				})
			}, s.Grow(1), s.MinHeight(0), a.paneAttr())
			a.applyPaneOpticalMaterial(card)
		}, func() {
			a.bomEmptyHero()
		})
	}, s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8))
}

// stripExcelExt removes common Excel extensions (.xlsx/.xlsm/.xls) for cleaner UI labels.
func stripExcelExt(name string) string {
	ext := filepath.Ext(name)
	switch strings.ToLower(ext) {
	case ".xlsx", ".xlsm", ".xls":
		return strings.TrimSuffix(name, ext)
	}
	return name
}

// splitMiddleEllipsis splits a string into (head, tail) so Flexbox can natively truncate
// the middle with "…" when constrained, while always keeping both the beginning and ending visible.
func splitMiddleEllipsis(text string) (string, string) {
	runes := []rune(text)
	if len(runes) <= 10 {
		return text, ""
	}
	// Reserve ~7-8 visual columns (about 7-8 ASCII chars or 4 CJK chars) for the tail,
	// capped at 1/3 of total runes so the head always keeps a strong leading prefix.
	maxRunes := len(runes) / 3
	if maxRunes < 3 {
		return text, ""
	}
	cols := 0
	tailCount := 0
	for i := len(runes) - 1; i >= 0 && tailCount < maxRunes; i-- {
		w := 1
		if runes[i] > 127 {
			w = 2
		}
		if cols+w > 8 && tailCount >= 3 {
			break
		}
		cols += w
		tailCount++
	}
	if tailCount < 3 || tailCount >= len(runes)-4 {
		return text, ""
	}
	splitIdx := len(runes) - tailCount
	return string(runes[:splitIdx]), string(runes[splitIdx:])
}

// bomFileStrip renders the compact top bar for picking/swapping BOM A, BOM B, VC Checklist & exporting.
func (a *app) bomFileStrip() {
	filePill := func(slot, tag string, labelFn func() string, subFn func() string, loadedFn func() bool) {
		ui.ButtonBase().Label("选择 " + tag).Tooltip(func() string {
			lbl := labelFn()
			if loadedFn() && lbl != "" {
				return lbl + "（点击重新选择，或直接拖入 Excel）"
			}
			return "点击选择 Excel 文件，或直接将文件拖入窗口"
		}).OnClick(func() {
			a.bomPickFile(slot)
		}).Style(s.Dynamic(func() s.Attr {
			tk := a.tk()
			bg := tk.Pane
			if a.surfaceFrostSig.Get() && tk.UsesGlass {
				bg = tk.PaneFrost
			}
			bd := tk.Border
			if loadedFn() {
				bd = tk.AccentBorder
			}
			return s.Of(
				s.Grow(1), s.MinWidth(140), s.Height(34), s.Padding(0, 10), s.Gap(7),
				s.Radius(tk.ControlRadius), s.Align(s.Center), s.Justify(s.Start), s.Overflow(s.Clip),
				s.Background(bg), stBorder(1, bd),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
			)
		})).Children(func() {
			ui.Row().Style(
				s.Height(18), s.Padding(0, 6), s.Radius(5), stCenter, s.NoShrink(true),
				s.Background(func() s.Color {
					if loadedFn() {
						return a.tk().AccentSoft
					}
					return a.tk().Pill
				}),
			).Children(func() {
				ui.Text(tag).Style(s.FontSize(10), s.FontWeight(600), s.LineHeight(1), s.TextColor(func() s.Color {
					if loadedFn() {
						return a.tk().Accent
					}
					return a.tk().TextMuted
				}), s.SingleLine(true))
			})
			// Middle-truncating label: head shrinks with native "…" while tail stays pinned so start & end remain visible.
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start), s.Gap(0), s.Overflow(s.Clip)).Children(func() {
				ui.Text(func() string {
					h, _ := splitMiddleEllipsis(labelFn())
					return h
				}).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0), s.Shrink(1), s.SingleLine(true))
				ui.Show(func() bool {
					_, tail := splitMiddleEllipsis(labelFn())
					return tail != ""
				}, func() {
					ui.Text(func() string {
						_, tail := splitMiddleEllipsis(labelFn())
						return tail
					}).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Text), s.NoShrink(true), s.SingleLine(true))
				})
			})
			ui.Show(func() bool { return subFn() != "" }, func() {
				ui.Text(subFn).Style(a.stMeta(), s.NoShrink(true))
			})
		})
	}

	hrow(func() {
		filePill("A", "BOM A", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.bomA == nil {
				return "点击选择基准 BOM（VC / EPLAN）…"
			}
			m := a.bom.bomA.Meta
			if m.OrderNo != "" {
				return m.OrderNo + "/" + valueOr(m.ItemNo, "2001") + " · " + valueOr(m.MachineDesc, stripExcelExt(m.FileName))
			}
			return stripExcelExt(m.FileName)
		}, func() string {
			_ = a.bom.verSig.Get()
			if a.bom.bomA == nil {
				return ""
			}
			return bomStyleShort(a.bom.bomA.SourceStyle)
		}, func() bool { _ = a.bom.verSig.Get(); return a.bom.bomA != nil })

		swapHov := ui.NewSignal(false)
		ui.ButtonBase().Label("交换 BOM A/B").Tooltip("交换 BOM A 与 BOM B").OnClick(a.bomSwap).
			OnHover(func(in bool) { swapHov.Set(in) }).Style(
			stSize(34, 34), s.Radius(func() float32 { return a.tk().ControlRadius }), stCenter, s.NoShrink(true),
			s.Background(func() s.Color { return a.tk().Subtle }),
			stBorder(1, s.Palette.Border), s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		).Children(func() {
			line.ArrowUpDown().View(line.Options{Size: 13, Color: s.Palette.TextMuted, Hovered: swapHov.Get})
		})

		filePill("B", "BOM B", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.bomB == nil {
				return "点击选择对照 BOM（EPLAN / VC）…"
			}
			m := a.bom.bomB.Meta
			if m.OrderNo != "" {
				return m.OrderNo + "/" + valueOr(m.ItemNo, "2001") + " · " + valueOr(m.MachineDesc, stripExcelExt(m.FileName))
			}
			return stripExcelExt(m.FileName)
		}, func() string {
			_ = a.bom.verSig.Get()
			if a.bom.bomB == nil {
				return ""
			}
			return bomStyleShort(a.bom.bomB.SourceStyle)
		}, func() bool { _ = a.bom.verSig.Get(); return a.bom.bomB != nil })

		filePill("VC", "VC表", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.vcList == nil {
				return "选配清单 (可选)…"
			}
			return stripExcelExt(a.bom.vcList.FileName)
		}, func() string {
			_ = a.bom.verSig.Get()
			if a.bom.vcList == nil {
				return ""
			}
			return fmt.Sprintf("%d项", len(a.bom.vcList.Items))
		}, func() bool { _ = a.bom.verSig.Get(); return a.bom.vcList != nil })

		ui.Show(a.bom.busySig.Get, func() {
			ui.Spinner()
		}, func() {
			ui.Show(a.bom.hasDataSig.Get, func() {
				a.primaryBtn("导出报告", a.bomExportExcel, 34)
			}, func() {
				a.secondaryBtn("RS 示例", a.bomLoadDemoData, 34)
			})
		})
	}, s.Height(34), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
}

// bomEmptyHero renders a clean, inviting onboarding card when BOM A/B are not both loaded yet.
func (a *app) bomEmptyHero() {
	hero := vcol(func() {
		vcol(func() {
			if ic := icon("table"); ic != nil {
				ui.Icon(ic).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
			}
			ui.Text("瓦线全机型电气 BOM 智能对比").Style(stTitle)
			ui.Text("直接将 SAP CS12 导出的两份 BOM（.xlsx / .xls）和可选 VC 选配清单拖入窗口，或点击上方栏位选择文件。").Style(
				stSub, s.TextAlign(s.Center), s.MaxWidth(540), s.Wrap(true),
			)
			hrow(func() {
				badge := func(t string) {
					ui.Row().Style(s.Height(24), s.Padding(0, 10), s.Radius(12), stCenter,
						s.Background(func() s.Color { return a.tk().Subtle }), s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().BorderSubtle })).Children(func() {
						ui.Text(t).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
				}
				badge("自适应套件拆包")
				badge("3 阶段位置族核销")
				badge("实时联动 Masterlist 主库 & PDF")
				badge("疑似换号智能配对")
			}, s.Gap(6), s.Wrap(true), s.Justify(s.Center), s.Margin(4, 0))
			hrow(func() {
				a.primaryBtn("选择 BOM A", func() { a.bomPickFile("A") }, 34)
				a.secondaryBtn("选择 BOM B", func() { a.bomPickFile("B") }, 34)
				a.secondaryBtn("加载 RS 示例数据", a.bomLoadDemoData, 34)
			}, s.Gap(8), s.Margin(8, 0, 0, 0))
		}, stCenter, s.Gap(8), s.Padding(32))
	}, s.Grow(1), stCenter, a.paneAttr())
	a.applyPaneOpticalMaterial(hero)
}

// bomKpiStrip renders a single sleek hairline-divided metric strip with clickable quick filters.
func (a *app) bomKpiStrip() {
	kpi := func(label string, valFn func() string, colorFn func() s.Color, onClick func()) {
		ui.ButtonBase().Label(label).OnClick(onClick).Style(
			s.Grow(1), s.MinWidth(0), s.Padding(7, 12), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(1),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).Children(func() {
			ui.Text(label).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			ui.Text(valFn).Style(stMono, s.FontSize(15), s.FontWeight(600), s.TextColor(colorFn), s.SingleLine(true))
		})
	}

	bar := ui.Row().Dividers(a.stDiv()).Style(
		s.NoShrink(true), s.Align(s.Stretch), a.paneAttr(),
	).Children(func() {
		kpi("核销率 / 机型", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.reallocation == nil {
				return "—"
			}
			mCode := a.bom.reallocation.TemplateMeta.MachineType
			return fmt.Sprintf("%.1f%% · %s", a.bom.reallocation.Summary.FulfillmentRate, valueOr(mCode, "LINE"))
		}, func() s.Color { return a.tk().SuccessText }, func() {
			a.bom.onlyUnresolved = false
			a.bom.groupFilter = ""
			a.bom.subTabSig.Set(0)
			a.bomRecompute()
		})

		kpi("核心器件冲突", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.comparison == nil {
				return "0"
			}
			return fmt.Sprintf("%d 项", a.bom.comparison.Summary.CoreDiffCount)
		}, func() s.Color {
			if a.bom.comparison != nil && a.bom.comparison.Summary.CoreDiffCount > 0 {
				return a.tk().DangerText
			}
			return a.tk().SuccessText
		}, func() {
			a.bom.catFilter = "core"
			a.bom.statusFilter = "diffs"
			a.bom.subTabSig.Set(1)
			a.bomRefreshVisibleLists()
		})

		kpi("短缺 / 多出", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.reallocation == nil {
				return "0 / 0"
			}
			rs := a.bom.reallocation.Summary
			return fmt.Sprintf("-%d / +%d", rs.ShortageRowCount, rs.SurplusItemCount)
		}, func() s.Color {
			if a.bom.reallocation != nil && a.bom.reallocation.Summary.ShortageRowCount > 0 {
				return a.tk().WarningText
			}
			return a.tk().Text
		}, func() {
			a.bom.onlyUnresolved = true
			a.bom.subTabSig.Set(0)
			a.bomRefreshVisibleLists()
		})

		kpi("同区 / 跨柜移位", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.reallocation == nil {
				return "0 / 0"
			}
			rs := a.bom.reallocation.Summary
			return fmt.Sprintf("%d / %d", rs.SameFamilyFullCount, rs.CrossGroupFullCount)
		}, func() s.Color { return a.tk().Accent }, func() {
			a.bom.statusFilter = "moved"
			a.bom.catFilter = "all"
			a.bom.subTabSig.Set(1)
			a.bomRefreshVisibleLists()
		})

		kpi("估算造价差 (B-A)", func() string {
			_ = a.bom.verSig.Get()
			if a.bom.health == nil || !a.bom.health.CatalogLoaded {
				return "—"
			}
			d := a.bom.health.CostDelta
			if d > 1e-2 {
				return "+" + formatCNY(d)
			}
			return formatCNY(d)
		}, func() s.Color {
			if a.bom.health != nil && a.bom.health.CostDelta < -1e-2 {
				return a.tk().DangerText
			}
			if a.bom.health != nil && a.bom.health.CostDelta > 1e-2 {
				return a.tk().Accent
			}
			return a.tk().Text
		}, func() {
			a.bom.subTabSig.Set(2)
		})

		kpi("SAP 风险 / 疑似换号", func() string {
			_ = a.bom.verSig.Get()
			risks := 0
			if a.bom.health != nil {
				risks = len(a.bom.health.RiskyParts)
			}
			return fmt.Sprintf("%d 风险 · %d 疑似", risks, len(a.bom.suspects))
		}, func() s.Color {
			if a.bom.health != nil && len(a.bom.health.RiskyParts) > 0 {
				return a.tk().DangerText
			}
			return a.tk().TextMuted
		}, func() {
			if len(a.bom.suspects) > 0 {
				a.bom.subTabSig.Set(1)
			} else {
				a.bom.subTabSig.Set(2)
			}
		})
	})
	a.applyPaneOpticalMaterial(bar)
}

// bomSubToolbar renders the 34px-aligned sub-view switcher, search box, quick toggles, and option popover.
func (a *app) bomSubToolbar() {
	hrow(func() {
		a.segPill(a.bom.subTabSig, []string{"核销树", "差异清单", "体检与选配"}, func(_ int) {
			a.bomRefreshVisibleLists()
		})

		// 34px search input strictly matched to Masterlist's searchBarBox style
		hrow(func() {
			if ic := icon("search"); ic != nil {
				ui.Icon(ic).Style(s.FontSize(13.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			ui.TextInputBase(a.bom.querySig).Ref(&a.bom.searchEl).
				Placeholder("搜索物料号、描述、品牌、型号、2层级组…").Label("搜索 BOM 差异").
				OnChange(func() {
					a.bom.query = a.bom.querySig.Peek()
					clear(a.bom.collapsed)
					a.bomRefreshVisibleLists()
				}).
				OnKey(func(k ui.KeyEvent) bool {
					if k.Key == ui.KeyEscape && k.Mods == 0 && a.bom.querySig.Peek() != "" {
						a.bom.query = ""
						a.bom.querySig.Set("")
						clear(a.bom.collapsed)
						a.bomRefreshVisibleLists()
						return true
					}
					return false
				}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(s.Palette.Text), s.Background(s.Transparent))
			ui.Show(func() bool { return a.bom.querySig.Get() != "" }, func() {
				ui.ButtonBase().Label("清空 BOM 搜索").OnClick(func() {
					a.bom.query = ""
					a.bom.querySig.Set("")
					clear(a.bom.collapsed)
					a.bomRefreshVisibleLists()
				}).Style(stSize(18, 18), s.Radius(9), stCenter, s.NoShrink(true),
					s.Background(func() s.Color { return a.tk().Pill }), s.TextColor(s.Palette.TextMuted)).Children(func() {
					if ic := icon("x"); ic != nil {
						ui.Icon(ic).Style(s.FontSize(10))
					}
				})
			})
		}, s.Grow(1), s.MinWidth(140), s.Height(34), s.Padding(0, 10), s.Gap(6), s.Align(s.Center),
			s.Radius(func() float32 { return a.tk().ControlRadius }),
			s.Background(func() s.Color {
				tk := a.tk()
				if a.surfaceFrostSig.Get() && tk.UsesGlass {
					return tk.PaneFrost
				}
				return tk.Pane
			}),
			stBorder(1, s.Palette.Border), s.FocusWithin(s.BorderColor(s.Palette.Accent)))

		// Quick filter pill: 仅看未核销 (tab 0) or 仅看核心 (tab 1)
		ui.Show(func() bool { return a.bom.subTabSig.Get() == 0 }, func() {
			a.bomToggleChip("仅看短缺/盈余", func() bool { _ = a.bom.verSig.Get(); return a.bom.onlyUnresolved }, func() {
				a.bom.onlyUnresolved = !a.bom.onlyUnresolved
				a.bomRefreshVisibleLists()
			})
		})
		ui.Show(func() bool { return a.bom.subTabSig.Get() == 1 }, func() {
			a.bomToggleChip("仅核心器件", func() bool { _ = a.bom.verSig.Get(); return a.bom.catFilter == "core" }, func() {
				if a.bom.catFilter == "core" {
					a.bom.catFilter = "all"
				} else {
					a.bom.catFilter = "core"
				}
				a.bomRefreshVisibleLists()
			})
		})

		// Active 2-level group filter chip (always visible & one-click clearable so groups never appear "missing")
		ui.Show(func() bool { _ = a.bom.verSig.Get(); return a.bom.groupFilter != "" }, func() {
			ui.ButtonBase().Label("清除分组筛选").Tooltip("当前仅显示该 2 层级组，点击恢复显示全部组").OnClick(func() {
				a.bom.groupFilter = ""
				a.bomRecompute()
			}).Style(
				s.Height(34), s.Padding(0, 10), s.Gap(5), s.Radius(func() float32 { return a.tk().ControlRadius }),
				s.Align(s.Center), s.NoShrink(true),
				s.Background(func() s.Color { return a.tk().AccentSoft }),
				s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().AccentBorder }),
				s.TextColor(func() s.Color { return a.tk().Accent }),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			).Children(func() {
				ui.Text(func() string { _ = a.bom.verSig.Get(); return "组: " + a.bom.groupFilter }).Style(
					stMono, s.FontSize(11.5), s.FontWeight(600), s.SingleLine(true),
				)
				if ic := icon("x"); ic != nil {
					ui.Icon(ic).Style(s.FontSize(11))
				}
			})
		})

		// Algorithm & Filter Options Popover button
		optHov := ui.NewSignal(false)
		optBtn := ui.ButtonBase().Label("对比策略与筛选").OnClick(func() {
			a.bom.optPopOpenSig.Set(!a.bom.optPopOpenSig.Peek())
		}).OnHover(func(in bool) { optHov.Set(in) }).Style(s.Dynamic(func() s.Attr {
			_ = a.bom.verSig.Get()
			tk := a.tk()
			active := a.bom.groupFilter != "" || a.bom.hideConfirmed
			bg, bd, fg := tk.Subtle, tk.Border, tk.Text
			if active {
				bg, bd, fg = tk.AccentSoft, tk.AccentBorder, tk.Accent
			}
			return s.Of(
				s.Height(34), s.Padding(0, 11), s.Gap(5), s.Radius(tk.ControlRadius),
				s.Align(s.Center), s.NoShrink(true),
				s.Background(bg), stBorder(1, bd), s.TextColor(fg),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		})).Children(func() {
			ui.Dynamic(func() {
				_ = a.bom.verSig.Get()
				col := s.Palette.Text
				if a.bom.groupFilter != "" || a.bom.hideConfirmed {
					col = s.Palette.Accent
				}
				line.Sliders().View(line.Options{Size: 13, Color: col, Hovered: optHov.Get})
			})
			ui.Text("策略").Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
		})
		ui.Popover(optBtn, a.bom.optPopOpenSig, a.bomOptionsPopover, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
	}, s.Height(34), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
}

func (a *app) bomToggleChip(label string, activeFn func() bool, onClick func()) {
	ui.ButtonBase().Label(label).OnClick(onClick).Style(s.Dynamic(func() s.Attr {
		tk := a.tk()
		bg, fg, bd := tk.Subtle, tk.TextMuted, tk.Border
		if activeFn() {
			bg, fg, bd = tk.AccentSoft, tk.Accent, tk.AccentBorder
		}
		return s.Of(
			s.Height(34), s.Padding(0, 11), s.Radius(tk.ControlRadius), stCenter, s.NoShrink(true),
			s.Background(bg), stBorder(1, bd), s.TextColor(fg),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	})).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
	})
}

func (a *app) bomOptionsPopover(panel ui.Element) {
	panel.Style(a.popAttr(), s.Width(350), s.MaxHeight(520))
	choiceRow := func(title string, items [][2]string, curFn func() string, onPick func(string)) {
		vcol(func() {
			ui.Text(title).Style(stSecLabel)
			hrow(func() {
				for _, it := range items {
					val, lbl := it[0], it[1]
					ui.ButtonBase().Label(lbl).OnClick(func() { onPick(val) }).Style(s.Dynamic(func() s.Attr {
						tk := a.tk()
						act := curFn() == val
						bg, fg, bd := tk.Subtle, tk.TextMuted, tk.BorderSubtle
						if act {
							bg, fg, bd = tk.AccentSoft, tk.Accent, tk.AccentBorder
						}
						return s.Of(
							s.Height(26), s.Padding(0, 9), s.Radius(7), stCenter,
							s.Background(bg), stBorder(1, bd), s.TextColor(fg),
						)
					})).Children(func() {
						ui.Text(lbl).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
					})
				}
			}, s.Gap(5), s.Wrap(true))
		}, s.Gap(5))
	}
	checkRow := func(label string, onFn func() bool, toggle func()) {
		ui.ButtonBase().Label(label).OnClick(toggle).Style(
			s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Radius(7), s.Align(s.Center), s.Justify(s.Start), s.Gap(9),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).Children(func() {
			ui.Row().Style(stSize(15, 15), s.Radius(4), stCenter, s.NoShrink(true),
				s.Background(func() s.Color {
					if onFn() {
						return a.tk().Accent
					}
					return a.tk().Subtle
				}), s.BorderWidth(1), s.BorderColor(func() s.Color {
					if onFn() {
						return a.tk().Accent
					}
					return a.tk().BorderStrong
				})).Children(func() {
				ui.Show(onFn, func() {
					if ic := icon("check"); ic != nil {
						ui.Icon(ic).Style(s.FontSize(10), s.TextColor(func() s.Color { return a.tk().PrimaryText }))
					}
				})
			})
			ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.TextAlign(s.Start), s.SingleLine(true))
		})
	}

	ui.ScrollView().Style(s.MaxHeight(490)).Children(func() {
		vcol(func() {
			choiceRow("BOM 对比范围", [][2]string{
				{string(bomdiff.ScopeElectrical), "仅电气 (E*/I*)"},
				{string(bomdiff.ScopeAll), "全机(电+机)"},
				{string(bomdiff.ScopeMechanical), "仅机械"},
			}, func() string { _ = a.bom.verSig.Get(); return string(a.bom.scope) }, func(v string) {
				a.bom.scope = bomdiff.ComparisonScope(v)
				a.bom.groupFilter = ""
				a.bomRecompute()
			})

			choiceRow("套件 S 号拆包策略", [][2]string{
				{string(bomdiff.KitAdaptive), "自适应智能(推荐)"},
				{string(bomdiff.KitPreserveEplanL3), "保留EPLAN 3层"},
				{string(bomdiff.KitFullExplode), "全展开底层"},
			}, func() string { _ = a.bom.verSig.Get(); return string(a.bom.kitHandling) }, func(v string) {
				a.bom.kitHandling = bomdiff.KitHandling(v)
				a.bomRecompute()
			})

			choiceRow("差异清单汇总模式", [][2]string{
				{string(bomdiff.ModeGlobalLeaf), "全机汇总"},
				{string(bomdiff.ModeGroupLeaf), "按2层级组"},
				{string(bomdiff.ModeKitAware), "共享套件合并"},
			}, func() string { _ = a.bom.verSig.Get(); return string(a.bom.mode) }, func(v string) {
				a.bom.mode = bomdiff.ComparisonMode(v)
				a.bomRecompute()
			})

			choiceRow("差异状态过滤（差异清单）", [][2]string{
				{"diffs", "全部差异"},
				{"all", "含一致项"},
				{"only_a", "仅 A"},
				{"only_b", "仅 B"},
				{"qty_diff", "数量差"},
				{"cable_minor", "线缆微差"},
				{"moved", "跨组一致"},
			}, func() string { _ = a.bom.verSig.Get(); return a.bom.statusFilter }, func(v string) {
				a.bom.statusFilter = v
				a.bomRefreshVisibleLists()
			})

			choiceRow("器件分级过滤", [][2]string{
				{"all", "全部"},
				{"core", "核心器件"},
				{"terminal", "端子"},
				{"cable", "线缆"},
				{"consumable", "辅材"},
			}, func() string { _ = a.bom.verSig.Get(); return a.bom.catFilter }, func(v string) {
				a.bom.catFilter = v
				a.bomRefreshVisibleLists()
			})

			ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))

			vcol(func() {
				checkRow("允许跨电柜组核销（同区优先 → 跨柜）", func() bool { _ = a.bom.verSig.Get(); return a.bom.allowCross }, func() {
					a.bom.allowCross = !a.bom.allowCross
					a.bomRecompute()
				})
				checkRow("线缆长度容差（±5% 或 ±1m 标为微差）", func() bool { _ = a.bom.verSig.Get(); return a.bom.enableCableTol }, func() {
					a.bom.enableCableTol = !a.bom.enableCableTol
					a.bomRecompute()
				})
				checkRow("SAP 新旧料/后继替代链自动归并", func() bool { _ = a.bom.verSig.Get(); return a.bom.applySAPAuto }, func() {
					a.bom.applySAPAuto = !a.bom.applySAPAuto
					a.bomRecompute()
				})
				checkRow("应用 VC 与智能配对 1:1 替换规则", func() bool { _ = a.bom.verSig.Get(); return a.bom.applySubRules }, func() {
					a.bom.applySubRules = !a.bom.applySubRules
					a.bomRecompute()
				})
				checkRow("隐藏已标记「已确认无误」的条目", func() bool { _ = a.bom.verSig.Get(); return a.bom.hideConfirmed }, func() {
					a.bom.hideConfirmed = !a.bom.hideConfirmed
					a.bomRefreshVisibleLists()
				})
			}, s.Gap(2))

			if a.bom.groupFilter != "" {
				accentLink("清除 2 层级组筛选："+a.bom.groupFilter, func() {
					a.bom.groupFilter = ""
					a.bomRecompute()
				})
			}
		}, s.Gap(10), s.Padding(2))
	})
}

// bomReallocTreeView renders the virtualized VC Hierarchy Reallocation Tree (Sub-tab 0).
func (a *app) bomReallocTreeView() {
	// Header row
	hrow(func() {
		ui.Text("2 层级组 / S 号与物料（基准模板）").Style(stColHdr, s.Grow(1), s.MinWidth(0))
		ui.Text("基准 / 核销").Style(stColHdr, s.Width(96), s.NoShrink(true), s.TextAlign(s.End))
		ui.Text("核销状态").Style(stColHdr, s.Width(86), s.NoShrink(true), s.TextAlign(s.Center))
		ui.Text("对侧来源追溯").Style(stColHdr, s.Width(175), s.NoShrink(true))
	}, s.Height(32), s.NoShrink(true), s.Padding(0, 18), s.Gap(10), s.Align(s.Center),
		s.Background(func() s.Color { return a.tk().Subtle }),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))

	// Active group-filter notice banner inside Reallocation Tree so users always know why other groups are hidden
	ui.Show(func() bool { _ = a.bom.verSig.Get(); return a.bom.groupFilter != "" }, func() {
		hrow(func() {
			ui.Text(func() string {
				_ = a.bom.verSig.Get()
				total := 0
				if a.bom.reallocation != nil {
					total = len(a.bom.reallocation.Sections)
				}
				if total > 1 {
					return fmt.Sprintf("当前仅显示 2 层级组 %s（共 %d 个电气组，其余 %d 个组已按筛选隐藏）", a.bom.groupFilter, total, total-1)
				}
				return "当前已按 2 层级组筛选：" + a.bom.groupFilter
			}).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.Accent), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			accentLink("显示全部分组", func() {
				a.bom.groupFilter = ""
				a.bomRecompute()
			})
		}, s.Height(32), s.NoShrink(true), s.Padding(0, 16), s.Gap(8), s.Align(s.Center),
			s.Background(func() s.Color { return a.tk().AccentSoft }),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))
	})

	ui.Show(func() bool { return len(a.bom.treeRowsSig.Get()) == 0 }, func() {
		vcol(func() { emptyState("circle-check", "当前筛选条件下无未核销差异") }, s.Grow(1), stCenter)
	}, func() {
		ui.List(a.bom.treeRowsSig, func(r bomTreeRow) string { return r.Key }, a.bomTreeRowItem).
			Select(a.bom.selectedKeySig).SelectionColor(s.Transparent).RowHeight(36).
			OnActivate(func(r bomTreeRow) {
				// section/surplus_hdr already toggle on single click; skip duplicate toggle
				// when double-click landed on a node's chevron button.
				if r.Kind == "node" && r.Expandable && time.Since(a.bom.lastChevronPress) > 80*time.Millisecond {
					a.bomToggleExpand(r.Key, r.Expanded)
				}
			}).Label("BOM 核销树").Style(s.Grow(1), s.Padding(4, 0))
	})
}

func (a *app) bomTreeRowItem(r bomTreeRow, row ui.ListRow) {
	if r.Kind == "section" {
		ui.ButtonBase().Label(r.L2Code + " " + r.LabelZh).OnClick(func() {
			if r.Expandable {
				a.bomToggleExpand(r.Key, r.Expanded)
			}
		}).Style(
			s.Height(34), s.Margin(1, 8), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.Gap(8),
			s.Background(func() s.Color { return a.tk().Subtle }),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).Children(func() {
			if r.Expandable {
				chIcon := "chevron-right"
				if r.Expanded {
					chIcon = "chevron-down"
				}
				if ic := icon(chIcon); ic != nil {
					ui.Icon(ic).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				}
			} else {
				ui.Box().Style(stSize(12, 12), s.NoShrink(true))
			}
			ui.Text(r.L2Code).Style(stMono, s.FontSize(12.5), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.NoShrink(true))
			ui.Text(r.LabelZh).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			if r.Location != "" {
				a.bomBadge(r.Location, "neutral")
			}
			ui.Spacer()
			if r.LeafCount == 0 && r.SurplusCount == 0 {
				ui.Text("空组").Style(a.stMeta())
			} else {
				ui.Text(fmt.Sprintf("%d/%d 满额", r.FullCount, r.LeafCount)).Style(a.stMeta())
			}
			if r.ShortCount > 0 {
				a.bomBadge(fmt.Sprintf("缺 %d", r.ShortCount), "danger")
			}
			if r.SurplusCount > 0 {
				a.bomBadge(fmt.Sprintf("多 +%d", r.SurplusCount), "accent")
			}
		})
		return
	}

	if r.Kind == "surplus_hdr" {
		ui.ButtonBase().Label(r.LabelZh).OnClick(func() { a.bomToggleExpand(r.Key, r.Expanded) }).Style(
			s.Height(32), s.Margin(1, 8), s.Padding(0, 10, 0, 26), s.Radius(7), s.Align(s.Center), s.Gap(6),
			s.Background(func() s.Color { return a.tk().AccentSoft }),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).Children(func() {
			chIcon := "chevron-right"
			if r.Expanded {
				chIcon = "chevron-down"
			}
			if ic := icon(chIcon); ic != nil {
				ui.Icon(ic).Style(s.FontSize(11), s.TextColor(s.Palette.Accent))
			}
			ui.Text(r.LabelZh).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Accent), s.SingleLine(true))
		})
		return
	}

	// Normal tree node or surplus item
	indent := float32(min(r.Depth, 5)*16 + 4)
	ui.Row().OnClick(func() {
		a.bomSelectComponent(r.Key, valueOr(r.Canonical, r.Component))
	}).Style(a.rowFrameStyle(36, row.Selected), s.Gap(10)).Children(func() {
		hrow(func() {
			if r.Expandable {
				ui.ButtonBase().Label("展开/折叠 "+r.Component).Tooltip("点击展开或折叠子项").
					OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress && ev.Button == 0 {
							a.bom.lastChevronPress = time.Now()
						}
					}).
					OnClick(func() { a.bomToggleExpand(r.Key, r.Expanded) }).Style(
					stSize(26, 26), s.Radius(6), stCenter, s.NoShrink(true),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				).Children(func() {
					icName := "chevron-right"
					if r.Expanded {
						icName = "chevron-down"
					}
					if ic := icon(icName); ic != nil {
						ui.Icon(ic).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
			} else {
				ui.Box().Style(stSize(26, 26), s.NoShrink(true))
			}

			ui.Text(r.Component).Style(stMono, s.FontSize(12), s.FontWeight(func() s.Weight {
				if r.Status == bomdiff.ReallocGroupParent || r.IsIntactKit {
					return 600
				}
				return 500
			}), s.TextColor(func() s.Color {
				if row.Selected() {
					return a.tk().Accent
				}
				if r.IsBundled {
					return a.tk().TextFaint
				}
				return a.tk().Text
			}), s.Width(96), s.NoShrink(true), s.SingleLine(true))

			ui.Text(r.Desc).Style(s.FontSize(12), s.TextColor(func() s.Color {
				if r.IsBundled {
					return a.tk().TextFaint
				}
				return a.tk().TextMuted
			}), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()

			if rev := a.bom.reviews[valueOr(r.Canonical, r.Component)].Status; rev != bomdiff.ReviewNone {
				a.bomReviewChip(rev)
			}
		}, s.Grow(1), s.MinWidth(0), s.PaddingLeft(indent), s.Gap(6), s.Align(s.Center))

		// Quantities
		qtyText := ""
		if r.Kind == "surplus" {
			qtyText = fmt.Sprintf("0 / +%s %s", formatQtyCompact(r.AllocQty), r.UoM)
		} else if r.Status == bomdiff.ReallocGroupParent {
			qtyText = fmt.Sprintf("%d/%d 项", r.FullCount, r.LeafCount)
		} else if r.IsBundled {
			qtyText = fmt.Sprintf("套件内 %s %s", formatQtyCompact(r.NeedQty), r.UoM)
		} else {
			qtyText = fmt.Sprintf("%s / %s %s", formatQtyCompact(r.NeedQty), formatQtyCompact(r.AllocQty), r.UoM)
		}
		ui.Text(qtyText).Style(stMono, s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.Text), s.Width(96), s.NoShrink(true), s.TextAlign(s.End), s.SingleLine(true))

		// Status badge
		hrow(func() {
			if r.Kind == "surplus" {
				if r.ExtraOnly {
					a.bomBadge("仅对侧", "accent")
				} else {
					a.bomBadge("余量", "accent")
				}
			} else if r.Status == bomdiff.ReallocGroupParent {
				if r.ShortCount > 0 {
					a.bomBadge(fmt.Sprintf("缺 %d", r.ShortCount), "danger")
				} else {
					a.bomBadge("S号全满", "success")
				}
			} else {
				lbl, tone := reallocBadgeMeta(r.Status)
				a.bomBadge(lbl, tone)
			}
		}, s.Width(86), s.NoShrink(true), stCenter)

		// Source provenance
		hint := r.SourceHint
		if hint == "" && r.SubNote != "" {
			hint = r.SubNote
		}
		ui.Text(hint).Style(a.stMeta(), s.Width(175), s.NoShrink(true)).TooltipTruncated()
	})
}

// bomDiffListView renders the Summary Diff Table + Fuzzy Suspect Pairing Banner (Sub-tab 1).
func (a *app) bomDiffListView() {
	// Suspect Fuzzy Pairing Banner (Pain Point 4 killer feature!)
	ui.Show(func() bool { _ = a.bom.verSig.Get(); return len(a.bom.suspects) > 0 }, func() {
		vcol(func() {
			hrow(func() {
				ui.Text(fmt.Sprintf("智能发现 %d 组疑似同类/换号配对（基于 Masterlist 品牌 + 型号/订货号）", len(a.bom.suspects))).Style(
					s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Accent), s.SingleLine(true),
				)
			}, s.Align(s.Center), s.Gap(6))
			maxShow := min(len(a.bom.suspects), 3)
			for i := 0; i < maxShow; i++ {
				sp := a.bom.suspects[i]
				hrow(func() {
					ui.Text(fmt.Sprintf("%s (%g) ↔ %s (%g)", sp.CompA, sp.QtyA, sp.CompB, sp.QtyB)).Style(
						stMono, s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoShrink(true),
					)
					ui.Text(sp.Reason).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
					a.bomBadge(fmt.Sprintf("%.0f%%", sp.Score), "accent")
					accentLink("采纳替换", func() { a.bomAdoptSuspectPair(sp) })
				}, s.Align(s.Center), s.Gap(8))
			}
		}, s.Padding(8, 16), s.Gap(4), s.NoShrink(true),
			s.Background(func() s.Color { return a.tk().AccentSoft }),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))
	})

	// Table Header
	hrow(func() {
		ui.Text("状态").Style(stColHdr, s.Width(68), s.NoShrink(true))
		ui.Text("物料号").Style(stColHdr, s.Width(96), s.NoShrink(true))
		ui.Text("描述 / 品牌 · 型号").Style(stColHdr, s.Grow(1), s.MinWidth(0))
		ui.Text("分级").Style(stColHdr, s.Width(54), s.NoShrink(true), s.TextAlign(s.Center))
		ui.Text("A / B / 差额").Style(stColHdr, s.Width(116), s.NoShrink(true), s.TextAlign(s.End))
		ui.Text("造价差").Style(stColHdr, s.Width(82), s.NoShrink(true), s.TextAlign(s.End))
		ui.Text("2 层级组").Style(stColHdr, s.Width(124), s.PaddingLeft(6), s.NoShrink(true))
	}, s.Height(32), s.NoShrink(true), s.Padding(0, 18), s.Gap(8), s.Align(s.Center),
		s.Background(func() s.Color { return a.tk().Subtle }),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))

	ui.Show(func() bool { return len(a.bom.diffRowsSig.Get()) == 0 }, func() {
		vcol(func() { emptyState("circle-check", "无匹配的差异物料") }, s.Grow(1), stCenter)
	}, func() {
		ui.List(a.bom.diffRowsSig, func(r bomdiff.DiffRow) string { return "diff:" + r.Key }, a.bomDiffRowItem).
			Select(a.bom.selectedKeySig).SelectionColor(s.Transparent).RowHeight(38).
			Label("BOM 差异清单").Style(s.Grow(1), s.Padding(4, 0))
	})
}

func (a *app) bomDiffRowItem(r bomdiff.DiffRow, row ui.ListRow) {
	rowKey := "diff:" + r.Key
	lbl, tone := diffBadgeMeta(r.Status)
	catalog := a.newBomCatalogAdapter()
	metaSub := ""
	if cp, ok := catalog.Lookup(r.Component); ok {
		parts := make([]string, 0, 2)
		if cp.Manufacturer != "" {
			parts = append(parts, cp.Manufacturer)
		}
		if cp.Spec != "" {
			parts = append(parts, cp.Spec)
		}
		metaSub = strings.Join(parts, " · ")
	}
	deltaStr := formatQtyCompact(r.Delta)
	if r.Delta > 0 {
		deltaStr = "+" + deltaStr
	}

	ui.Row().OnClick(func() {
		a.bomSelectComponent(rowKey, r.Component)
	}).Style(a.rowFrameStyle(38, row.Selected), s.Gap(8)).Children(func() {
		hrow(func() { a.bomBadge(lbl, tone) }, s.Width(68), s.NoShrink(true), s.Align(s.Center))

		ui.Text(r.Component).Style(stMono, s.FontSize(12), s.FontWeight(600), s.TextColor(func() s.Color {
			if row.Selected() {
				return a.tk().Accent
			}
			return a.tk().Text
		}), s.Width(96), s.NoShrink(true), s.SingleLine(true))

		hrow(func() {
			ui.Text(r.Description).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Text), s.Shrink(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			if metaSub != "" {
				ui.Text(metaSub).Style(a.stMeta(), s.MaxWidth(170)).TooltipTruncated()
			}
			if rev := a.bom.reviews[r.Component].Status; rev != bomdiff.ReviewNone {
				a.bomReviewChip(rev)
			}
		}, s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center))

		hrow(func() {
			a.bomBadge(catShortLabel(r.Category), catTone(r.Category))
		}, s.Width(54), s.NoShrink(true), stCenter)

		ui.Text(fmt.Sprintf("%s / %s (%s)", formatQtyCompact(r.QtyA), formatQtyCompact(r.QtyB), deltaStr)).Style(
			stMono, s.FontSize(11.5), s.FontWeight(500),
			s.TextColor(func() s.Color {
				if r.Delta < 0 {
					return a.tk().DangerText
				}
				if r.Delta > 0 {
					return a.tk().Accent
				}
				return a.tk().TextMuted
			}), s.Width(116), s.NoShrink(true), s.TextAlign(s.End), s.SingleLine(true),
		)

		costTxt := "—"
		if math.Abs(r.CostDelta) > 1e-2 {
			if r.CostDelta > 0 {
				costTxt = "+" + formatCNY(r.CostDelta)
			} else {
				costTxt = formatCNY(r.CostDelta)
			}
		}
		ui.Text(costTxt).Style(stMono, s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Width(82), s.NoShrink(true), s.TextAlign(s.End), s.SingleLine(true))

		ui.Text(r.GroupKey).Style(a.stMeta(), s.Width(124), s.PaddingLeft(6), s.NoShrink(true)).TooltipTruncated()
	})
}

// bomHealthAndVcView renders Cost Health, SAP Risky Parts, L2 Group Matrix, and VC/Substitute Manager (Sub-tab 2).
func (a *app) bomHealthAndVcView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(14, 18)).Children(func() {
		vcol(func() {
			// 1. 2-Level Group Matrix (clickable to filter diff list by group)
			if a.bom.comparison != nil && len(a.bom.comparison.GroupSummaries) > 0 {
				a.bomHealthSection("2 层级组统计（点击可按组筛选）", func() {
					for _, g := range a.bom.comparison.GroupSummaries {
						grp := g
						diffs := grp.DiffCount + grp.OnlyACount + grp.OnlyBCount
						ui.ButtonBase().Label(grp.Code).OnClick(func() {
							a.bom.groupFilter = grp.Code
							a.bom.statusFilter = "all"
							a.bom.subTabSig.Set(1)
							a.bomRecompute()
						}).Style(
							s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Radius(7), s.Align(s.Center), s.Gap(10),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).Children(func() {
							ui.Text(grp.Code).Style(stMono, s.FontSize(12), s.FontWeight(600), s.Width(108), s.NoShrink(true), s.TextColor(s.Palette.Text), s.SingleLine(true))
							ui.Text(grp.LabelZh).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							a.bomBadge(grp.Location, "neutral")
							ui.Text(fmt.Sprintf("A:%d / B:%d", grp.UniqueA, grp.UniqueB)).Style(a.stMeta(), s.Width(80), s.NoShrink(true), s.TextAlign(s.End))
							if diffs > 0 {
								a.bomBadge(fmt.Sprintf("差异 %d", diffs), "danger")
							} else {
								a.bomBadge("全一致", "success")
							}
						})
					}
				})
			}

			// 2. SAP Discontinued / Frozen Risky Parts
			if a.bom.health != nil && len(a.bom.health.RiskyParts) > 0 {
				a.bomHealthSection(fmt.Sprintf("SAP 停产 / 冻结风险件 (%d 项)", len(a.bom.health.RiskyParts)), func() {
					for _, r := range a.bom.health.RiskyParts {
						rp := r
						ui.ButtonBase().Label(rp.Component).OnClick(func() {
							a.bomSelectComponent("risk:"+rp.Component, rp.Component)
						}).Style(
							s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Radius(7), s.Align(s.Center), s.Gap(8),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).Children(func() {
							a.bomBadge(rp.SAPStatus, "danger")
							ui.Text(rp.Component).Style(stMono, s.FontSize(12), s.FontWeight(600), s.Width(96), s.NoShrink(true), s.TextColor(s.Palette.Text), s.SingleLine(true))
							ui.Text(valueOr(rp.TypeNumber, rp.Description)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
							if rp.FollowUp != "" {
								ui.Text("→ " + rp.FollowUp).Style(stMono, s.FontSize(11), s.TextColor(s.Palette.Accent), s.NoShrink(true))
							}
							ui.Text(fmt.Sprintf("A:%g B:%g", rp.QtyA, rp.QtyB)).Style(a.stMeta(), s.Width(72), s.NoShrink(true), s.TextAlign(s.End))
						})
					}
				})
			}

			// 3. Top Cost Delta Items
			if a.bom.health != nil && len(a.bom.health.TopCostDiffs) > 0 {
				limit := min(len(a.bom.health.TopCostDiffs), 12)
				a.bomHealthSection(fmt.Sprintf("造价差 Top %d（A: %s vs B: %s）", limit, formatCNY(a.bom.health.TotalCostA), formatCNY(a.bom.health.TotalCostB)), func() {
					for i := 0; i < limit; i++ {
						it := a.bom.health.TopCostDiffs[i]
						ui.ButtonBase().Label(it.Component).OnClick(func() {
							a.bomSelectComponent("cost:"+it.Component, it.Component)
						}).Style(
							s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Radius(7), s.Align(s.Center), s.Gap(8),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).Children(func() {
							ui.Text(it.Component).Style(stMono, s.FontSize(12), s.FontWeight(600), s.Width(96), s.NoShrink(true), s.TextColor(s.Palette.Text), s.SingleLine(true))
							ui.Text(it.Description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
							ui.Text(fmt.Sprintf("单价 %s · Δ%g", formatCNY(it.UnitPrice), it.DeltaQty)).Style(a.stMeta(), s.NoShrink(true))
							costStr := formatCNY(it.CostDelta)
							if it.CostDelta > 0 {
								costStr = "+" + costStr
							}
							ui.Text(costStr).Style(stMono, s.FontSize(12), s.FontWeight(600), s.TextColor(func() s.Color {
								if it.CostDelta < 0 {
									return a.tk().DangerText
								}
								return a.tk().Accent
							}), s.Width(82), s.NoShrink(true), s.TextAlign(s.End))
						})
					}
				})
			}

			// 4. VC Checklist Cross-check & Active 1:1 Substitute Rules
			if a.bom.vcCheck != nil {
				vc := a.bom.vcCheck
				a.bomHealthSection(fmt.Sprintf("VC 选配核对（已选 %d / 命中 %d / 缺失 %d / 未选却出现 %d）",
					vc.SelectedCount, vc.MatchedInBomA, vc.MissingInBomA, vc.ExtraUnselectedInBomA), func() {
					shown := 0
					for _, r := range vc.Rows {
						if r.Status == "unselected" {
							continue
						}
						vr := r
						shown++
						if shown > 40 {
							break
						}
						hrow(func() {
							tone := "success"
							stLbl := "命中"
							if vr.Status == "missing_in_a" {
								tone, stLbl = "danger", "缺失"
							} else if vr.Status == "extra_unselected_in_a" {
								tone, stLbl = "warning", "未选出现"
							}
							a.bomBadge(stLbl, tone)
							ui.Text(vr.VcItem.L2Group).Style(a.stMeta(), s.Width(86), s.NoShrink(true))
							ui.Text(vr.VcItem.SNumber).Style(stMono, s.FontSize(12), s.FontWeight(600), s.Width(92), s.NoShrink(true), s.TextColor(s.Palette.Text))
							ui.Text(vr.VcItem.Description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
							ui.Text(fmt.Sprintf("A:%g B:%g", vr.QtyA, vr.QtyB)).Style(a.stMeta(), s.NoShrink(true))
						}, s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
					}
				})
			}

			// 5. Adopted / SAP Auto / VC 1:1 Substitute Rules
			var vcSubs []bomdiff.SubstituteRule
			if a.bom.vcList != nil {
				vcSubs = a.bom.vcList.Substitutes
			}
			if len(vcSubs) > 0 || len(a.bom.customSubs) > 0 || len(a.bom.sapAutoLinks) > 0 {
				a.bomHealthSection(fmt.Sprintf("已生效的 1:1 替换与 SAP 新旧料归并 (%d 条)", len(vcSubs)+len(a.bom.customSubs)+len(a.bom.sapAutoLinks)), func() {
					for _, rule := range vcSubs {
						hrow(func() {
							a.bomBadge("VC替换", "neutral")
							ui.Text(rule.FromMaterial + " → " + rule.ToMaterial).Style(stMono, s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoShrink(true))
							ui.Text(rule.Note).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
						}, s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
					}
					for i, r := range a.bom.customSubs {
						idx, rule := i, r
						hrow(func() {
							a.bomBadge("自定义", "accent")
							ui.Text(rule.FromMaterial + " → " + rule.ToMaterial).Style(stMono, s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoShrink(true))
							ui.Text(rule.Note).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
							accentLink("移除", func() { a.bomRemoveCustomSub(idx) })
						}, s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
					}
					for _, l := range a.bom.sapAutoLinks {
						hrow(func() {
							a.bomBadge("SAP链", "success")
							ui.Text(l.FromMaterial + " → " + l.ToMaterial).Style(stMono, s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoShrink(true))
							ui.Text(l.Note).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
						}, s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
					}
				})
			}
		}, s.Gap(14))
	})
}

func (a *app) bomHealthSection(title string, body func()) {
	vcol(func() {
		ui.Text(title).Style(stSecLabel, s.Padding(0, 2))
		ui.Column().Dividers(a.stDiv()).Style(
			s.Radius(10), s.Padding(4, 6),
			s.Background(func() s.Color { return a.tk().Subtle }),
			s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }),
		).Children(body)
	}, s.Gap(6))
}

// bomTraceDetailSection renders the compact BOM Provenance & Review Disposition card
// at the top of Masterlist's unified right detailPanel whenever BOM Diff mode is active.
func (a *app) bomTraceDetailSection(comp string) {
	if !a.bom.activeSig.Peek() || comp == "" {
		return
	}
	dr := a.bom.diffByComp[comp]
	rev := a.bom.reviews[comp]

	vcol(func() {
		hrow(func() {
			ui.Text("BOM 对比溯源与审阅").Style(stSecLabel)
			ui.Spacer()
			if dr != nil {
				lbl, tone := diffBadgeMeta(dr.Status)
				a.bomBadge(lbl, tone)
			}
		}, s.Align(s.Center), s.Gap(6))

		if dr != nil {
			deltaStr := formatQtyCompact(dr.Delta)
			if dr.Delta > 0 {
				deltaStr = "+" + deltaStr
			}
			hrow(func() {
				ui.Text(fmt.Sprintf("BOM A: %s %s", formatQtyCompact(dr.QtyA), dr.UoM)).Style(stMono, s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.Text))
				ui.Text("·").Style(a.stMeta())
				ui.Text(fmt.Sprintf("BOM B: %s %s", formatQtyCompact(dr.QtyB), dr.UoM)).Style(stMono, s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.Text))
				ui.Text("·").Style(a.stMeta())
				ui.Text("Δ " + deltaStr).Style(stMono, s.FontSize(11.5), s.FontWeight(600), s.TextColor(func() s.Color {
					if dr.Delta < 0 {
						return a.tk().DangerText
					}
					if dr.Delta > 0 {
						return a.tk().Accent
					}
					return a.tk().SuccessText
				}))
			}, s.Gap(6), s.Align(s.Center), s.Wrap(true))

			if dr.SubstituteApplied != "" {
				ui.Text("替代归并：" + dr.SubstituteApplied).Style(s.FontSize(11), s.TextColor(s.Palette.Accent), s.Wrap(true))
			}

			renderOccs := func(side string, occs []bomdiff.DiffOccurrence) {
				if len(occs) == 0 {
					return
				}
				vcol(func() {
					ui.Text(fmt.Sprintf("BOM %s 原始行号 (%d 处)", side, len(occs))).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().TextFaint }))
					for i, oc := range occs {
						if i >= 4 {
							ui.Text(fmt.Sprintf("… 另有 %d 处", len(occs)-4)).Style(a.stMeta())
							break
						}
						pathTxt := strings.Join(oc.AncestorPath, " › ")
						line := fmt.Sprintf("#%d · L%d · %s · ×%s", oc.RowIndex, oc.Level, oc.L2Group, formatQtyCompact(oc.Qty))
						if oc.SourceKit != "" {
							line += " (拆自 " + oc.SourceKit + ")"
						}
						ui.Text(line).Tooltip(pathTxt).Style(stMono, s.FontSize(11), s.TextColor(s.Palette.Text), s.SingleLine(true)).TooltipTruncated()
					}
				}, s.Gap(2))
			}
			renderOccs("A", dr.OccurrencesA)
			renderOccs("B", dr.OccurrencesB)
		}

		// One-click Engineer Review Disposition buttons
		hrow(func() {
			revBtn := func(label string, st bomdiff.ReviewStatus, tone string) {
				active := rev.Status == st
				ui.ButtonBase().Label(label).OnClick(func() { a.bomSetReview(comp, st) }).Style(s.Dynamic(func() s.Attr {
					tk := a.tk()
					bg, fg, bd := tk.Subtle, tk.TextMuted, tk.BorderSubtle
					if active {
						bg, fg = a.bomToneColors(tone)
						bd = fg
					}
					return s.Of(
						s.Height(24), s.Padding(0, 8), s.Radius(6), stCenter,
						s.Background(bg), stBorder(1, bd), s.TextColor(fg),
					)
				})).Children(func() {
					ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.SingleLine(true))
				})
			}
			revBtn("已确认", bomdiff.ReviewConfirmed, "success")
			revBtn("改 EPLAN", bomdiff.ReviewFixEplan, "warning")
			revBtn("改 SAP", bomdiff.ReviewFixSAP, "danger")
		}, s.Gap(5), s.Margin(4, 0, 0, 0))
	}, s.Padding(11, 0), s.Gap(6))
}

func (a *app) bomToneColors(tone string) (bg, fg s.Color) {
	tk := a.tk()
	switch tone {
	case "success":
		return tk.SuccessBg, tk.SuccessText
	case "warning":
		return tk.WarningBg, tk.WarningText
	case "danger":
		return tk.DangerBg, tk.DangerText
	case "accent":
		return tk.AccentSoft, tk.Accent
	default:
		return tk.Pill, tk.TextMuted
	}
}

func (a *app) bomBadge(text, tone string) {
	ui.Row().Style(s.Height(18), s.Padding(0, 6), s.Radius(5), stCenter, s.NoShrink(true),
		s.Background(func() s.Color { bg, _ := a.bomToneColors(tone); return bg })).Children(func() {
		ui.Text(text).Style(s.FontSize(10), s.FontWeight(600), s.LineHeight(1),
			s.TextColor(func() s.Color { _, fg := a.bomToneColors(tone); return fg }), s.SingleLine(true))
	})
}

func (a *app) bomReviewChip(st bomdiff.ReviewStatus) {
	switch st {
	case bomdiff.ReviewConfirmed:
		a.bomBadge("✓确认", "success")
	case bomdiff.ReviewFixEplan:
		a.bomBadge("改EPLAN", "warning")
	case bomdiff.ReviewFixSAP:
		a.bomBadge("改SAP", "danger")
	}
}

func bomStyleShort(st bomdiff.BomSourceStyle) string {
	switch st {
	case bomdiff.StyleVCHierarchy:
		return "VC层级"
	case bomdiff.StyleEplanFlat:
		return "EPLAN"
	default:
		return "混合"
	}
}

func diffBadgeMeta(st bomdiff.DiffStatus) (string, string) {
	switch st {
	case bomdiff.StatusMatch:
		return "一致", "success"
	case bomdiff.StatusMoved:
		return "跨组一致", "accent"
	case bomdiff.StatusCableMinor:
		return "线缆微差", "neutral"
	case bomdiff.StatusQtyDiff:
		return "数量差", "warning"
	case bomdiff.StatusOnlyA:
		return "仅 A", "danger"
	case bomdiff.StatusOnlyB:
		return "仅 B", "accent"
	default:
		return string(st), "neutral"
	}
}

func reallocBadgeMeta(st bomdiff.ReallocStatus) (string, string) {
	switch st {
	case bomdiff.ReallocSameGroup:
		return "同组满额", "success"
	case bomdiff.ReallocSameFamily:
		return "同区满额", "accent"
	case bomdiff.ReallocCrossGroup:
		return "跨柜核销", "warning"
	case bomdiff.ReallocCableMinor:
		return "线缆微差", "neutral"
	case bomdiff.ReallocPartialShortage:
		return "部分短缺", "warning"
	case bomdiff.ReallocMissing:
		return "缺失", "danger"
	case bomdiff.ReallocBundledChild:
		return "套件内", "neutral"
	default:
		return "容器", "neutral"
	}
}

func catShortLabel(c bomdiff.MaterialCategory) string {
	switch c {
	case bomdiff.CatCore:
		return "核心"
	case bomdiff.CatTerminal:
		return "端子"
	case bomdiff.CatCable:
		return "线缆"
	default:
		return "辅材"
	}
}

func catTone(c bomdiff.MaterialCategory) string {
	switch c {
	case bomdiff.CatCore:
		return "danger"
	case bomdiff.CatTerminal:
		return "accent"
	case bomdiff.CatCable:
		return "warning"
	default:
		return "neutral"
	}
}
