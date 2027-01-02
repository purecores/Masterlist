package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kubai087/kubai-icons/packages/mygo/line"
)

func (a *app) masterColumn() {
	vcol(func() {
		// Search + Filter + Sort + Add row — strictly aligned at 34px height
		hrow(func() {
			a.searchBarBox()
			a.filterMenuBtn()
			a.sortMenuBtn()
			a.primaryBtn("+ 新增", a.openAdd, 34)
		}, s.Height(34), s.Gap(6), s.Align(s.Center), s.NoShrink(true))

		// Active filter chips (only when user actively applied filters)
		ui.Show(func() bool { _ = a.filterVerSig.Get(); return a.filterActive() }, func() {
			hrow(func() {
				ui.Dynamic(func() {
					_ = a.filterVerSig.Get()
					chip := func(label string, fn func()) {
						ui.ButtonBase().Label(label).OnClick(func() { fn(); _ = saveConfig(a.exeDir, a.cfg); a.refreshResults(0) }).
							Style(s.Height(22), s.Padding(0, 9), s.Gap(5), s.Radius(11),
								s.Background(func() s.Color { return a.tk().AccentSoft }), s.Align(s.Center)).Children(func() {
							ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(s.Palette.Accent), s.SingleLine(true))
							if ic := icon("x"); ic != nil {
								ui.Icon(ic).Style(s.FontSize(9), s.TextColor(s.Palette.Accent))
							}
						})
					}
					if a.filterStatus > 0 {
						chip(filterStatusOptions[a.filterStatus], func() { a.filterStatus = 0 })
					}
					if a.filterCategory != "" {
						chip(categoryName(a.filterCategory), func() { a.filterCategory, a.cfg.CategoryFilter = "", "" })
					}
					if a.filterMfr != "" {
						chip(a.filterMfr, func() { a.filterMfr, a.cfg.ManufacturerFilter = "", "" })
					}
					if a.filterTypes > 0 {
						chip(filterTypeOptions[a.filterTypes], func() { a.filterTypes, a.cfg.DatasheetOnly = 0, false })
					}
					if a.filterEnrich > 0 {
						chip(filterEnrichOptions[a.filterEnrich], func() { a.filterEnrich = 0 })
					}
					accentLink("清除", a.clearFilters)
				})
			}, s.Gap(6), s.Align(s.Center), s.Wrap(true), s.NoShrink(true))
		})

		// Compact single-line worksheet bar (only when viewing a specific workbook / extended library)
		ui.Show(func() bool { return a.workbookSelSig.Get() != -1 }, a.compactSheetStrip)

		// Single clean rounded master list card with clickable column headers & optical material
		masterCard := vcol(func() {
			a.tableHeader()
			ui.Show(func() bool { return len(a.resultsSig.Get()) == 0 }, func() {
				vcol(func() {
					emptyState("search", "无匹配结果")
					ui.Show(func() bool { return a.extHitCntSig.Get() > 0 }, func() {
						ui.ButtonBase().Label("查看扩展库").OnClick(func() {
							a.selectWorkbook(extWorkbookSel)
						}).Style(
							s.Height(30), s.Padding(0, 14), s.Radius(func() float32 { return a.tk().ControlRadius }),
							stCenter, s.Margin(-20, 0, 24, 0),
							s.Background(func() s.Color { return a.tk().PrimaryBg }),
							s.TextColor(func() s.Color { return a.tk().PrimaryText }),
							s.Hover(s.Background(s.Palette.AccentHover)),
						).Children(func() {
							ui.Text(func() string {
								return fmt.Sprintf("在扩展库中查看 (%s)", formatInt(a.extHitCntSig.Get()))
							}).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
						})
					})
				}, s.Grow(1), stCenter)
			}, func() {
				ui.Show(a.compactModeSig.Get, a.compactList, a.comfortList)
				ui.Effect(func() {
					if a.selectedIDSig.Get() != 0 {
						a.detailScroll.ScrollTo(0, 0)
					}
				})
			})
		}, s.Grow(1), s.MinHeight(0), a.paneAttr())
		a.applyPaneOpticalMaterial(masterCard)
	}, s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8))
}

// searchBarBox renders a crisp 34px-tall search input strictly height-matched with
// adjacent toolbar controls (筛选 / 排序 / + 新增).
func (a *app) searchBarBox() {
	hrow(func() {
		if ic := icon("search"); ic != nil {
			ui.Icon(ic).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
		ui.TextInputBase(a.querySig).Placeholder("搜索零件号、名称、型号、品牌…").Label("搜索器件").
			OnChange(func() { a.query = a.querySig.Peek(); a.refreshResults(0); a.detailScroll.ScrollTo(0, 0) }).
			OnKey(func(k ui.KeyEvent) bool {
				if k.Key == ui.KeyEscape && k.Mods == 0 && a.querySig.Peek() != "" {
					a.query = ""
					a.querySig.Set("")
					a.refreshResults(0)
					return true
				}
				return false
			}).
			Ref(&a.searchEl).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(s.Palette.Text), s.Background(s.Transparent))
		ui.Show(func() bool { return a.querySig.Get() != "" }, func() {
			ui.ButtonBase().Label("清空搜索").Tooltip("清空搜索").OnClick(func() {
				a.query = ""
				a.querySig.Set("")
				a.refreshResults(0)
				if a.searchEl.Valid() {
					a.searchEl.Focus()
				}
			}).Style(
				stSize(18, 18), s.Radius(9), stCenter, s.NoShrink(true),
				s.Background(func() s.Color { return a.tk().Pill }),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			).Children(func() {
				if ic := icon("x"); ic != nil {
					ui.Icon(ic).Style(s.FontSize(10))
				}
			})
		})
	}, s.Grow(1), s.MinWidth(120), s.Height(34), s.Padding(0, 10), s.Gap(7), s.Align(s.Center),
		s.Radius(func() float32 { return a.tk().ControlRadius }),
		s.Background(func() s.Color {
			tk := a.tk()
			if a.surfaceFrostSig.Get() && tk.UsesGlass {
				return tk.PaneFrost
			}
			return tk.Pane
		}),
		s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().Border }),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
		s.FocusWithin(s.BorderColor(s.Palette.Accent)),
	).Label("搜索框")
}

// tableHeader renders crisp, clickable-to-sort column headers aligned 1:1 with the rows below.
func (a *app) tableHeader() {
	sortHdr := func(title string, mode SortMode, justify s.Alignment, extra ...s.Attr) {
		st := []s.Attr{
			s.Height(24), s.Radius(5), s.Align(s.Center), s.Justify(justify), s.Gap(3),
			s.TextColor(func() s.Color {
				if sortModeFromLabel(a.sortLabelSig.Get()) == mode {
					return a.tk().Text
				}
				return a.tk().TextMuted
			}),
			s.Hover(s.TextColor(s.Palette.Text)),
		}
		st = append(st, extra...)
		ui.ButtonBase().Label("按" + title + "排序").OnClick(func() {
			a.toggleSortByMode(mode)
		}).Style(st...).Children(func() {
			ui.Text(func() string {
				if sortModeFromLabel(a.sortLabelSig.Get()) == mode {
					if a.sortDescSig.Get() {
						return title + " ↓"
					}
					return title + " ↑"
				}
				return title
			}).Style(s.FontSize(11), s.FontWeight(func() s.Weight {
				if sortModeFromLabel(a.sortLabelSig.Get()) == mode {
					return 600
				}
				return 500
			}), s.LetterSpacing(0.3), s.SingleLine(true))
		})
	}

	ui.Show(a.compactModeSig.Get, func() {
		hrow(func() {
			sortHdr("零件号", SortBHS, s.Start, s.Width(a.cw(0)), s.NoShrink(true), s.Padding(0, 4), s.Margin(0, 10, 0, 0))
			sortHdr("元件名称", SortName, s.Start, s.Width(a.cw(1)), s.NoShrink(true), s.Margin(0, 10, 0, 0))
			sortHdr("型号", SortSpec, s.End, s.Width(a.cw(2)), s.NoShrink(true))
			ui.Text("·").Style(s.Width(12), s.NoShrink(true), s.Margin(0, 2), s.FontSize(11), s.FontWeight(600),
				s.TextColor(func() s.Color { return a.tk().TextFaint }), s.TextAlign(s.Center), s.SingleLine(true))
			sortHdr("品牌", SortManufacturer, s.Start, s.Width(a.cw(3)), s.NoShrink(true))
			hrow(func() {
				ui.Text("手册").Style(stColHdr)
			}, s.Width(86), s.NoShrink(true), s.Margin(0, 0, 0, 10), s.Align(s.Center), s.Justify(s.End))
		}, s.Height(32), s.NoShrink(true), s.Padding(0, 18), s.Align(s.Center),
			s.Background(func() s.Color { return a.tk().Subtle }),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))
	}, func() {
		hrow(func() {
			sortHdr("零件号", SortBHS, s.Start, s.Width(94), s.NoShrink(true), s.Padding(0, 4))
			sortHdr("元件名称 · 型号 · 品牌", SortName, s.Start, s.Grow(1), s.MinWidth(0))
			hrow(func() {
				ui.Text("手册").Style(stColHdr)
			}, s.Width(86), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End))
		}, s.Height(32), s.NoShrink(true), s.Padding(0, 18), s.Gap(12), s.Align(s.Center),
			s.Background(func() s.Color { return a.tk().Subtle }),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))
	})
}

func (a *app) compactList() {
	a.resultListEl = ui.List(a.resultsSig, func(p *Part) int64 { return p.ID }, a.compactRow).
		Select(a.selectedIDSig).SelectionColor(s.Transparent).RowHeight(36).
		RowLabel(func(p *Part) string { return p.BHSNo + " " + p.Name() }).
		OnActivate(func(_ *Part) { a.openEdit() }).Label("器件列表").Style(s.Grow(1), s.Padding(4, 0))
}

func (a *app) comfortList() {
	a.resultListEl = ui.List(a.resultsSig, func(p *Part) int64 { return p.ID }, a.comfortRow).
		Select(a.selectedIDSig).SelectionColor(s.Transparent).RowHeight(54).
		RowLabel(func(p *Part) string { return p.BHSNo + " " + p.Name() }).
		OnActivate(func(_ *Part) { a.openEdit() }).Label("器件列表").Style(s.Grow(1), s.Padding(4, 0))
}

func (a *app) cw(idx int) func() s.Length {
	return func() s.Length { return s.Px(a.compactWidthsSig.Get()[idx]) }
}

func (a *app) rowFrameStyle(h float32, selectedFn func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		tk := a.tk()
		if selectedFn() {
			return s.Of(
				s.Height(h-2), s.Margin(1, 8), s.Padding(0, 10), s.Radius(8),
				s.Align(s.Center), s.Background(tk.RowSelected),
			)
		}
		return s.Of(
			s.Height(h-2), s.Margin(1, 8), s.Padding(0, 10), s.Radius(8),
			s.Align(s.Center), s.Background(s.Transparent),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	})
}

// compactRow renders an aligned single-row item with a serene borderless inset pill
// selection and a strictly aligned center-dot spine (Spec -> · <- Brand).
func (a *app) compactRow(p *Part, row ui.ListRow) {
	ui.Row().Group().Style(a.rowFrameStyle(36, row.Selected)).Children(func() {
		bhsColorFn := func() s.Color {
			if row.Selected() {
				return a.tk().Accent
			}
			if p.Status == "obsolete" {
				return a.tk().TextMuted
			}
			return a.tk().Text
		}
		bhsWeightFn := func() s.Weight {
			if row.Selected() {
				return 600
			}
			return 500
		}
		nameColorFn := func() s.Color {
			if p.Discontinued {
				return a.tk().TextMuted
			}
			return a.tk().Text
		}
		nameWeightFn := func() s.Weight {
			if row.Selected() {
				return 550
			}
			return 450
		}

		// 1. Part No (optically matched 11.5px Maple Mono next to 13px UI text)
		ui.ButtonBase().Label(valueOr(p.BHSNo, "未编号")).OnClick(func() {
			if p.BHSNo != "" {
				a.copyText(p.BHSNo)
			}
		}).Style(
			s.Width(a.cw(0)), s.NoShrink(true), s.Height(24), s.Padding(0, 4), s.Margin(0, 10, 0, 0),
			s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Hover(s.Background(s.Palette.Selection)),
		).Children(func() {
			ui.Spans(a.matchFieldSpans(p.ID, p.BHSNo, "—")).Style(stMono, s.FontSize(12.5), s.FontWeight(bhsWeightFn), s.LetterSpacing(-0.15), s.TextColor(bhsColorFn), s.SingleLine(true)).TooltipTruncated()
		})

		// 2. Name + optional SAP risk / fuzzy match pill
		hrow(func() {
			ui.Spans(a.matchSpans(p.ID, p.Name())).Style(s.FontSize(13), s.FontWeight(nameWeightFn), s.TextColor(nameColorFn), s.Shrink(1), s.SingleLine(true)).TooltipTruncated()
			a.rowBadges(p)
		}, s.Width(a.cw(1)), s.NoShrink(true), s.Margin(0, 10, 0, 0), s.Gap(6), s.Align(s.Center), s.Overflow(s.Clip))

		// 3. Spec (right-aligned flush to center dot, middle-ellipsis preserving head & tail)
		ui.Spans(func() []ui.Span {
			specTrim := strings.TrimSpace(p.Spec)
			if specTrim == "" {
				return []ui.Span{{Text: ""}}
			}
			disp, _ := truncateMiddleToPx(specTrim, max(a.compactWidthsSig.Get()[2]-4, 64), 11.5, false)
			return a.matchSpans(p.ID, disp)()
		}).Tooltip(func() string {
			specTrim := strings.TrimSpace(p.Spec)
			if _, trunc := truncateMiddleToPx(specTrim, max(a.compactWidthsSig.Get()[2]-4, 64), 11.5, false); trunc {
				return specTrim
			}
			return ""
		}).Style(
			stMono, s.FontSize(11.5), s.FontWeight(400), s.TextColor(s.Palette.TextMuted),
			s.Width(a.cw(2)), s.NoShrink(true), s.TextAlign(s.End), s.SingleLine(true),
		)

		// 4. Center dot spine (only when both Spec and Manufacturer are present)
		dotTxt := "·"
		if strings.TrimSpace(p.Spec) == "" || strings.TrimSpace(p.Manufacturer) == "" {
			dotTxt = ""
		}
		ui.Text(dotTxt).Style(
			s.Width(12), s.NoShrink(true), s.Margin(0, 2), s.FontSize(12), s.FontWeight(600),
			s.TextColor(func() s.Color { return a.tk().TextFaint }), s.TextAlign(s.Center), s.SingleLine(true),
		)

		// 5. Brand (left-aligned outward from center dot)
		ui.Spans(a.matchFieldSpans(p.ID, p.Manufacturer, "")).Style(
			s.FontSize(12), s.FontWeight(400), s.TextColor(s.Palette.TextMuted),
			s.Width(a.cw(3)), s.NoShrink(true), s.TextAlign(s.Start), s.SingleLine(true),
		).TooltipTruncated()

		// 6. Hover copy + direct PDF button
		a.rowQuickActions(p, true)
	})
}

// comfortRow renders a relaxed 2-line item with serene borderless inset pill selection.
func (a *app) comfortRow(p *Part, row ui.ListRow) {
	ui.Row().Group().Style(a.rowFrameStyle(54, row.Selected), s.Gap(12)).Children(func() {
		bhsColorFn := func() s.Color {
			if row.Selected() {
				return a.tk().Accent
			}
			if p.Status == "obsolete" {
				return a.tk().TextMuted
			}
			return a.tk().Text
		}
		bhsWeightFn := func() s.Weight {
			if row.Selected() {
				return 600
			}
			return 500
		}
		nameColorFn := func() s.Color {
			if p.Discontinued {
				return a.tk().TextMuted
			}
			return a.tk().Text
		}
		nameWeightFn := func() s.Weight {
			if row.Selected() {
				return 600
			}
			return 450
		}

		ui.ButtonBase().Label(valueOr(p.BHSNo, "未编号")).OnClick(func() {
			if p.BHSNo != "" {
				a.copyText(p.BHSNo)
			}
		}).Style(
			s.Width(94), s.NoShrink(true), s.Height(26), s.Padding(0, 4),
			s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Hover(s.Background(s.Palette.Selection)),
		).Children(func() {
			ui.Spans(a.matchFieldSpans(p.ID, p.BHSNo, "—")).Style(stMono, s.FontSize(12.5), s.FontWeight(bhsWeightFn), s.LetterSpacing(-0.15), s.TextColor(bhsColorFn), s.SingleLine(true)).TooltipTruncated()
		})

		vcol(func() {
			hrow(func() {
				ui.Spans(a.matchSpans(p.ID, p.Name())).Style(s.FontSize(13.5), s.FontWeight(nameWeightFn), s.TextColor(nameColorFn), s.Shrink(1), s.SingleLine(true)).TooltipTruncated()
				a.rowBadges(p)
			}, s.Gap(6), s.Align(s.Center), s.Overflow(s.Clip))
			hrow(func() {
				if strings.TrimSpace(p.Spec) != "" {
					ui.Spans(a.matchSpans(p.ID, p.Spec)).Style(stMono, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Shrink(1), s.SingleLine(true)).TooltipTruncated()
				}
				if strings.TrimSpace(p.Spec) != "" && strings.TrimSpace(p.Manufacturer) != "" {
					ui.Text("·").Style(s.FontSize(11), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.NoShrink(true))
				}
				if strings.TrimSpace(p.Manufacturer) != "" {
					ui.Spans(a.matchSpans(p.ID, p.Manufacturer)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true), s.SingleLine(true)).TooltipTruncated()
				}
			}, s.Gap(6), s.Align(s.Center), s.Overflow(s.Clip))
		}, s.Grow(1), s.MinWidth(0), s.Gap(3), s.Justify(s.Center))

		a.rowQuickActions(p, false)
	})
}

func (a *app) rowBadges(p *Part) {
	if warn := sapRiskWarning(p); warn != "" {
		tip := sapStatusLabel(p.Enrich.SAPStatus)
		if p.Enrich.SAPFollowUp != "" {
			tip += " → " + p.Enrich.SAPFollowUp
		}
		ui.Row().Tooltip(tip).Style(
			s.Height(18), s.Padding(0.5, 5.5, 0, 5.5), s.Margin(1.5, 0, 0, 0), s.Radius(5),
			stCenter, s.NoShrink(true),
			s.Background(func() s.Color { return a.tk().DangerBg }),
		).Children(func() {
			ui.Text(warn).Style(stMono, s.FontSize(10), s.FontWeight(600), s.LineHeight(1), s.TextColor(func() s.Color { return a.tk().DangerText }), s.SingleLine(true))
		})
	}
	ui.Show(func() bool {
		_ = a.searchVerSig.Get()
		return a.matchInfo != nil && a.matchInfo[p.ID].badgeLabel != ""
	}, func() {
		ui.Row().Tooltip(func() string {
			_ = a.searchVerSig.Get()
			if a.matchInfo == nil {
				return ""
			}
			return a.matchInfo[p.ID].badgeTip
		}).Style(
			s.Height(18), s.Padding(0, 5.5), s.Margin(1.5, 0, 0, 0), s.Radius(5),
			stCenter, s.NoShrink(true),
			s.Background(func() s.Color { return a.tk().AccentSoft }),
		).Children(func() {
			ui.Text(func() string {
				_ = a.searchVerSig.Get()
				if a.matchInfo == nil {
					return ""
				}
				return a.matchInfo[p.ID].badgeLabel
			}).Style(s.FontSize(10), s.FontWeight(500), s.LineHeight(1), s.TextColor(s.Palette.Accent), s.SingleLine(true))
		})
	})
}

func (a *app) rowQuickActions(p *Part, compact bool) {
	marginLeft := float32(0)
	if compact {
		marginLeft = 10
	}
	hrow(func() {
		copyHov := ui.NewSignal(false)
		ui.ButtonBase().Label("复制").Tooltip("复制零件号").OnClick(func() {
			if p.BHSNo != "" {
				a.copyText(p.BHSNo)
			}
		}).OnHover(func(in bool) { copyHov.Set(in) }).Style(stCopyHover).Children(func() {
			line.Copy().View(line.Options{Size: 12, Color: s.Palette.TextMuted, Hovered: copyHov.Get})
		})
		ui.Dynamic(func() {
			_ = a.pdfVerSig.Get()
			pdfs := a.pdfScanner.FindForBHS(p.BHSNo)
			if len(pdfs) == 0 {
				ui.Box().Style(s.Width(52), s.NoShrink(true))
				return
			}
			ui.ButtonBase().Label("打开 PDF").OnClick(func() {
				a.selectedIDSig.Set(p.ID)
				a.openPDFInDefault(pdfs[0].FullPath)
			}).Style(
				s.Height(24), s.MinWidth(52), s.Padding(0, 8), s.Radius(7), stCenter,
				s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().Border }),
				s.Background(func() s.Color { return a.tk().Subtle }),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent)),
			).Children(func() {
				ui.Textf("PDF %d", len(pdfs)).Style(stMono, s.FontSize(10.5), s.FontWeight(500), s.SingleLine(true))
			})
		})
	}, s.Width(86), s.NoShrink(true), s.Margin(0, 0, 0, marginLeft), s.Gap(6), s.Align(s.Center), s.Justify(s.End))
}

func (a *app) filterMenuBtn() {
	activeCnt := func() int {
		_ = a.filterVerSig.Get()
		n := 0
		for _, on := range []bool{a.filterStatus > 0, a.filterCategory != "", a.filterMfr != "", a.filterTypes > 0, a.filterEnrich > 0} {
			if on {
				n++
			}
		}
		return n
	}
	a.toolMenuBtn("sliders-horizontal", func() string {
		if n := activeCnt(); n > 0 {
			return fmt.Sprintf("筛选 · %d", n)
		}
		return "筛选"
	}, func() bool { return activeCnt() > 0 }, func(m *ui.Menu) {
		m.Submenu("状态", func(sm *ui.Menu) {
			for i, opt := range filterStatusOptions {
				idx := i
				sm.Item(opt).Checked(a.filterStatus == idx).OnClick(func() { a.filterStatus = idx; a.refreshResults(0) })
			}
		})
		m.Submenu("SAP / EPLAN", func(sm *ui.Menu) {
			for i, opt := range filterEnrichOptions {
				idx := i
				sm.Item(opt).Checked(a.filterEnrich == idx).OnClick(func() { a.filterEnrich = idx; a.refreshResults(0) })
			}
		})
		m.Submenu("类别", func(sm *ui.Menu) {
			sm.Item("全部类别").Checked(a.filterCategory == "").OnClick(func() { a.setFilter(&a.filterCategory, &a.cfg.CategoryFilter, "") })
			for _, cat := range a.categoryList() {
				c := cat
				sm.Item(categoryName(c)).Checked(a.filterCategory == c).OnClick(func() { a.setFilter(&a.filterCategory, &a.cfg.CategoryFilter, c) })
			}
		})
		m.Submenu("数据手册", func(sm *ui.Menu) {
			for i, opt := range filterTypeOptions {
				idx := i
				sm.Item(opt).Checked(a.filterTypes == idx).OnClick(func() {
					a.filterTypes, a.cfg.DatasheetOnly = idx, idx == 1
					_ = saveConfig(a.exeDir, a.cfg)
					a.refreshResults(0)
				})
			}
		})
		m.Submenu("品牌", func(sm *ui.Menu) {
			sm.Item("全部品牌").Checked(a.filterMfr == "").OnClick(func() { a.setFilter(&a.filterMfr, &a.cfg.ManufacturerFilter, "") })
			for _, mfr := range a.manufacturerList() {
				mf := mfr
				sm.Item(mf).Checked(strings.EqualFold(a.filterMfr, mf)).OnClick(func() { a.setFilter(&a.filterMfr, &a.cfg.ManufacturerFilter, mf) })
			}
		})
		if a.filterActive() {
			m.Separator()
			m.Item("清除筛选").OnClick(a.clearFilters)
		}
	})
}

func (a *app) setFilter(dst, cfgDst *string, val string) {
	*dst, *cfgDst = val, val
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
}

func (a *app) sortMenuBtn() {
	a.toolMenuBtn("arrow-up-down", func() string {
		if a.sortDescSig.Get() {
			return a.sortLabelSig.Get() + " ↓"
		}
		return a.sortLabelSig.Get() + " ↑"
	}, func() bool { return sortModeFromLabel(a.sortLabelSig.Get()) != SortBHS || !a.sortDescSig.Get() }, func(m *ui.Menu) {
		for _, opt := range sortModeOptions() {
			o := opt
			m.Item(o).Checked(a.sortLabel == o).OnClick(func() { a.setSort(o) })
		}
		m.Separator()
		m.Item("升序").Checked(!a.sortDesc).OnClick(func() { a.setSortDesc(false) })
		m.Item("降序").Checked(a.sortDesc).OnClick(func() { a.setSortDesc(true) })
	})
}

func (a *app) toolMenuBtn(iconName string, labelFn func() string, activeFn func() bool, build func(*ui.Menu)) {
	hov := ui.NewSignal(false)
	ui.ButtonBase().Label(labelFn).Menu(build).OnHover(func(in bool) { hov.Set(in) }).Style(s.Dynamic(func() s.Attr {
		tk := a.tk()
		bg, bd, tx := tk.Pane, tk.Border, tk.Text
		if activeFn() {
			bg, bd, tx = tk.AccentSoft, tk.AccentBorder, tk.Accent
		}
		return s.Of(
			s.Height(34), s.Padding(0, 10), s.Gap(5), s.Radius(tk.ControlRadius), s.Align(s.Center),
			s.Background(bg), stBorder(1, bd), s.TextColor(tx),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	})).Children(func() {
		if ic := kubaiLineIcon(iconName); ic != nil {
			ui.Dynamic(func() {
				col := s.Palette.Text
				if activeFn() {
					col = s.Palette.Accent
				}
				ic.View(line.Options{Size: 12, Color: col, Hovered: hov.Get})
			})
		} else if ic := icon(iconName); ic != nil {
			ui.Icon(ic).Style(s.FontSize(12))
		}
		ui.Text(labelFn).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
	})
}

func (a *app) matchSpans(partID int64, text string) func() []ui.Span {
	return func() []ui.Span {
		_ = a.searchVerSig.Get()
		if len(a.activeTokens) == 0 {
			return []ui.Span{{Text: text}}
		}
		var extra []string
		if a.matchInfo != nil {
			extra = a.matchInfo[partID].extraTerms
		}
		return highlightSpans(text, a.activeTokens, extra, stMatchExact, stMatchFuzzy)
	}
}

func (a *app) matchFieldSpans(partID int64, val, fallback string) func() []ui.Span {
	if strings.TrimSpace(val) == "" {
		return func() []ui.Span { return []ui.Span{{Text: fallback}} }
	}
	return a.matchSpans(partID, val)
}
