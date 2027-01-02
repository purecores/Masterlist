package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kubai087/kubai-icons/packages/mygo/line"
)

func (a *app) view() {
	c := ui.Current()
	a.uiCtx = c
	ui.Effect(func() {
		tok := a.tokensSig.Get()
		c.SetTheme(tok.BuildUITheme())
	})
	ui.Effect(func() { c.SetZoom(float32(clampFontScale(a.fontScaleSig.Get()))) })

	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if a.surfaceFrostSig.Get() && vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	ui.Watch(func() [5]float32 {
		_ = a.searchVerSig.Get()
		avail := c.Size().Get().Width - 36
		if a.detailPinnedSig.Get() || (a.inspectorSig.Get() && a.selectedIDSig.Get() != 0) {
			avail -= 344
		}
		return computeCompactWidths(avail, a.resultsSig.Get())
	}, func(w, _ [5]float32) {
		a.compactWidthsSig.Set(w)
	})

	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if a.bom.activeSig.Peek() {
			if a.bom.searchEl.Valid() {
				a.bom.searchEl.Focus()
			}
			return
		}
		if a.searchEl.Valid() {
			a.searchEl.Focus()
		}
	})
	ui.Show(a.loadingSig.Get, a.loadingView, func() {
		ui.Show(func() bool { return a.loadErrSig.Get() != "" }, a.errorView, a.mainShell)
	})
	ui.Dialog(a.formOpenSig, a.formDialog)
	ui.Dialog(a.settingsOpenSig, a.settingsDialog)
	ui.Dialog(a.syncOpenSig, a.syncDialog)
	ui.Dialog(a.pdfSyncOpenSig, a.pdfSyncDialog)
	ui.Dialog(a.fileListOpenSig, a.fileListDialog)
}

func (a *app) loadingView() {
	ui.Column().DragWindow().Style(stFill, a.shellCanvasStyle(), stCenter, s.Gap(10)).Children(func() {
		ui.Spinner()
		ui.Text("正在加载").Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) errorView() {
	ui.Column().DragWindow().Style(stFill, a.shellCanvasStyle(), stCenter, s.Gap(10), s.Padding(40)).Children(func() {
		if ic := icon("circle-alert"); ic != nil {
			ui.Icon(ic).Style(s.FontSize(26), s.TextColor(s.Palette.Danger))
		}
		ui.Text("无法打开数据库").Style(stTitle)
		ui.Text(a.loadErrSig).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxWidth(580), s.Wrap(true), s.TextAlign(s.Center))
		a.primaryBtn("重试", func() { a.loadErrSig.Set(""); a.loading = true; a.loadingSig.Set(true); go a.loadData(a.win) }, 30)
	})
}

func (a *app) mainShell() {
	shell := vcol(func() {
		a.topNavBar()
		hrow(func() {
			ui.Show(a.bom.activeSig.Get, a.bomWorkspaceView, a.masterColumn)
			ui.Show(func() bool {
				if a.detailPinnedSig.Get() {
					return true
				}
				if !a.inspectorSig.Get() {
					return false
				}
				if a.bom.activeSig.Get() {
					return a.bom.selectedCompSig.Get() != ""
				}
				return a.selectedIDSig.Get() != 0
			}, a.detailPanel)
		}, s.Grow(1), s.MinHeight(0), s.Padding(0, 12, 12, 12), s.Gap(10), s.Align(s.Stretch))
	}, stFill, a.shellCanvasStyle())
	a.attachLightFieldBackdrop(shell)
}

// topNavBar renders the single-line navigation bar with a clean recessed switcher
// and optically centerline-aligned labels and tabular counts.
func (a *app) topNavBar() {
	c := ui.Current()
	navTabStyle := func(activeFn func() bool) s.Attr {
		return s.Dynamic(func() s.Attr {
			tk := a.tk()
			if activeFn() {
				return s.Of(
					s.Height(26), s.Padding(0, 11), s.Gap(6), s.Radius(8), s.Align(s.Center),
					s.Background(tk.SegThumb), s.TextColor(tk.Text),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: tk.PaneShadow}),
				)
			}
			return s.Of(
				s.Height(26), s.Padding(0, 11), s.Gap(6), s.Radius(8), s.Align(s.Center),
				s.Background(s.Transparent), s.TextColor(tk.TextMuted),
				s.Hover(s.TextColor(s.Palette.Text)),
			)
		})
	}
	navTabWeight := func(activeFn func() bool) func() s.Weight {
		return func() s.Weight {
			if activeFn() {
				return 600
			}
			return 450
		}
	}
	navLabelStyle := func(activeFn func() bool) s.Attr {
		return s.Of(s.FontSize(12.5), s.LineHeight(1), s.FontWeight(navTabWeight(activeFn)), s.SingleLine(true))
	}
	// Optically align tabular digits (cap-height box, ignoring comma descenders) to the
	// exact horizontal visual centerline of 12.5px CJK labels.
	navCountStyle := func() s.Attr {
		return s.Of(stMono, s.FontSize(11), s.FontWeight(500), s.LineHeight(1), s.PaddingTop(1.5),
			s.TextColor(func() s.Color { return a.tk().TextFaint }), s.SingleLine(true))
	}
	navTab := func(label string, activeFn func() bool, onClick func(), body func()) ui.Element {
		return ui.ButtonBase().Label(label).OnClick(onClick).Style(navTabStyle(activeFn)).Children(body)
	}

	ui.Row().DragWindow().Style(
		s.Height(48), s.NoShrink(true), s.Align(s.Center), s.Gap(10),
		s.PaddingLeft(14),
		s.PaddingTop(func() float32 { return max(c.TitleBar().Get().Height-38, 4) }),
		s.PaddingRight(func() float32 { return max(c.TitleBar().Get().Right+10, 144) }),
	).Children(func() {
		hrow(func() {
			line.LayoutDashboard().View(line.Options{Size: 15, Color: s.Palette.Accent})
			ui.Text("Masterlist").Style(s.FontSize(13.5), s.FontWeight(600), s.LetterSpacing(-0.25), s.TextColor(s.Palette.Text), s.SingleLine(true))
		}, s.Gap(7), s.Align(s.Center), s.NoShrink(true))

		ui.Spacer()

		// Enclosed recessed switcher frame so unselected tabs sit clearly distinct from the canvas.
		hrow(func() {
			allActive := func() bool { return !a.bom.activeSig.Get() && a.workbookSelSig.Get() == -1 }
			navTab("全部", allActive, func() {
				a.closeBomWorkspace()
				a.wbPopOpenSig.Set(false)
				a.selectWorkbook(-1)
			}, func() {
				ui.Text("全部").Style(navLabelStyle(allActive))
				ui.Text(func() string { return formatInt(a.summarySig.Get().Total) }).Style(navCountStyle())
			})

			wbActive := func() bool { return !a.bom.activeSig.Get() && a.workbookSelSig.Get() >= 0 }
			wbHov := ui.NewSignal(false)
			wbBtn := navTab("原表", wbActive, func() {
				a.closeBomWorkspace()
				a.wbFilterSig.Set("")
				a.wbPopOpenSig.Set(!a.wbPopOpenSig.Peek())
			}, func() {
				ui.Text(func() string {
					if idx := a.workbookSelSig.Get(); idx >= 0 && idx < len(a.books) {
						return originalTableName(a.books[idx].SourceFile)
					}
					return "原表"
				}).Style(navLabelStyle(wbActive), s.MaxWidth(180))
				ui.Text(func() string {
					if idx := a.workbookSelSig.Get(); idx >= 0 && idx < len(a.books) {
						return formatInt(a.books[idx].Count)
					}
					return formatInt(len(a.booksSig.Get()))
				}).Style(navCountStyle())
				line.ChevronDown().View(line.Options{Size: 10.5, Color: s.Palette.TextMuted, Hovered: wbHov.Get})
			}).OnHover(func(in bool) { wbHov.Set(in) })
			ui.Popover(wbBtn, a.wbPopOpenSig, a.workbookPopover, ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6})

			ui.Show(func() bool { return a.extCountSig.Get() > 0 }, func() {
				extActive := func() bool { return !a.bom.activeSig.Get() && a.workbookSelSig.Get() == extWorkbookSel }
				navTab("扩展库", extActive, func() {
					a.closeBomWorkspace()
					a.wbPopOpenSig.Set(false)
					a.selectWorkbook(extWorkbookSel)
				}, func() {
					ui.Text("扩展库").Style(navLabelStyle(extActive))
					ui.Text(func() string { return formatInt(a.extCountSig.Get()) }).Style(navCountStyle())
				})
			})

			bomActive := func() bool { return a.bom.activeSig.Get() }
			navTab("BOM 对比", bomActive, func() {
				a.openBomWorkspace()
			}, func() {
				ui.Text("BOM 对比").Style(navLabelStyle(bomActive))
				ui.Show(a.bom.hasDataSig.Get, func() {
					ui.Text(func() string {
						_ = a.bom.verSig.Get()
						if a.bom.comparison != nil {
							return formatInt(a.bom.comparison.Summary.CoreDiffCount)
						}
						return ""
					}).Style(navCountStyle())
				})
			})
		}, s.Padding(3), s.Gap(2), s.Radius(11), s.Align(s.Center),
			s.Background(func() s.Color { return a.tk().SegTrack }),
			s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().Border }))

		ui.Spacer()

		hrow(func() {
			iconBtn("rotate-cw", "同步原表", func() { a.triggerSync(false) })
			detailHov := ui.NewSignal(false)
			ui.ButtonBase().Label("详情栏").Tooltip("详情栏").OnClick(func() {
				on := !a.inspectorOpen
				a.inspectorOpen, a.cfg.DetailPinned = on, on
				a.inspectorSig.Set(on)
				a.detailPinnedSig.Set(on)
				_ = saveConfig(a.exeDir, a.cfg)
			}).OnHover(func(in bool) { detailHov.Set(in) }).Style(stIconBtn, s.Background(func() s.Color {
				if a.detailPinnedSig.Get() || (a.inspectorSig.Get() && a.selectedIDSig.Get() != 0) {
					return a.tk().Pill
				}
				return s.Transparent
			})).Children(func() {
				line.Columns().View(line.Options{Size: 14, Color: s.Palette.TextMuted, Hovered: detailHov.Get})
			})
			iconBtn("settings", "设置", a.openDatasheetSettings)
		}, s.Gap(2), s.Align(s.Center), s.NoShrink(true))
	})
}

func (a *app) workbookPopover(panel ui.Element) {
	panel.Style(a.popAttr(), s.Width(480), s.MaxHeight(360))
	ui.SearchField(a.wbFilterSig).Placeholder("筛选原表…").Label("筛选原表").AutoFocus().Style(s.Width(s.Fill))
	ui.ScrollView().Style(s.Grow(1), s.MaxHeight(296), s.Padding(2, 0, 6, 0)).Children(func() {
		ui.Dynamic(func() {
			fq := strings.ToLower(strings.TrimSpace(a.wbFilterSig.Get()))
			books := a.booksSig.Get()
			selIdx := a.workbookSelSig.Get()
			total := a.summarySig.Get().Total
			ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(6), s.GapY(2)).Children(func() {
				if fq == "" {
					a.wbOptionRow("全部原表", total, selIdx == -1, func() {
						a.wbPopOpenSig.Set(false)
						a.selectWorkbook(-1)
					})
				}
				for i, b := range books {
					idx, book := i, b
					name := originalTableName(book.SourceFile)
					if fq != "" && !strings.Contains(strings.ToLower(name), fq) && !strings.Contains(strings.ToLower(book.SourceFile), fq) {
						continue
					}
					a.wbOptionRow(name, book.Count, selIdx == idx, func() {
						a.wbPopOpenSig.Set(false)
						a.selectWorkbook(idx)
					})
				}
			})
		})
	})
}

func (a *app) wbOptionRow(label string, count int, active bool, onClick func()) {
	ui.ButtonBase().Label(label).OnClick(onClick).Style(s.Dynamic(func() s.Attr {
		tk := a.tk()
		bg, tx := s.Transparent, tk.TextMuted
		if active {
			bg, tx = tk.AccentSoft, tk.Accent
		}
		return s.Of(
			s.Height(28), s.Padding(0, 9), s.Gap(6), s.Radius(7), s.Align(s.Center),
			s.Background(bg), s.TextColor(tx), s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	})).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.Grow(1), s.SingleLine(true))
		ui.Text(formatInt(count)).Style(a.stMeta())
	})
}

// compactSheetStrip renders a single-line, ultra-compact worksheet bar (28px height,
// never wraps into multiple rows). Shows "全部" + up to 5 inline pills + searchable
// "+N ▾" popover for workbooks with many sheets, plus ‹ / › step buttons.
func (a *app) compactSheetStrip() {
	ui.Dynamic(func() {
		_, _ = a.workbookSelSig.Get(), a.sheetSelSig.Get()
		b := a.selectedBook()
		if b == nil || len(b.Sheets) == 0 {
			return
		}
		const maxInline = 5
		shown := make([]int, 0, min(len(b.Sheets), maxInline))
		for i := 0; i < len(b.Sheets) && len(shown) < maxInline; i++ {
			shown = append(shown, i)
		}
		// Keep currently selected sheet visible inline even if its index >= maxInline.
		if a.sheetSel >= maxInline && a.sheetSel < len(b.Sheets) {
			shown[len(shown)-1] = a.sheetSel
		}
		hidden := len(b.Sheets) - len(shown)

		hrow(func() {
			// Compact recessed strip container
			hrow(func() {
				a.sheetPillBtn("全部", b.Count, -1, a.sheetSel == -1)
				for _, idx := range shown {
					sh := b.Sheets[idx]
					a.sheetPillBtn(sh.Name, sh.Count, idx, a.sheetSel == idx)
				}
				if hidden > 0 {
					moreHov := ui.NewSignal(false)
					moreBtn := ui.ButtonBase().Label("更多工作表").OnClick(func() {
						a.sheetFilterSig.Set("")
						a.sheetPopOpenSig.Set(!a.sheetPopOpenSig.Peek())
					}).OnHover(func(in bool) { moreHov.Set(in) }).Style(
						s.Height(22), s.Padding(0, 8), s.Gap(3), s.Radius(6), s.Align(s.Center),
						s.TextColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.SurfaceHover)),
					).Children(func() {
						ui.Textf("+%d", hidden).Style(stMono, s.FontSize(10.5), s.FontWeight(600), s.SingleLine(true))
						line.ChevronDown().View(line.Options{Size: 9.5, Color: s.Palette.Accent, Hovered: moreHov.Get})
					})
					ui.Popover(moreBtn, a.sheetPopOpenSig, a.sheetPopover, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
				}
			}, s.Padding(3), s.Gap(2), s.Radius(9), s.Align(s.Center), s.Overflow(s.Clip), s.Shrink(1),
				s.Background(func() s.Color { return a.tk().SegTrack }),
				s.BorderWidth(1), s.BorderColor(func() s.Color { return a.tk().Border }))

			ui.Spacer()

			if len(b.Sheets) > 1 {
				hrow(func() {
					stepBtn := func(icName, lbl string, delta int) {
						hov := ui.NewSignal(false)
						ui.ButtonBase().Label(lbl).Tooltip(lbl).OnClick(func() { a.stepSheet(delta) }).
							OnHover(func(in bool) { hov.Set(in) }).Style(
							stSize(24, 24), s.Radius(6), stCenter, s.TextColor(s.Palette.TextMuted),
							s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
						).Children(func() {
							if ic := kubaiLineIcon(icName); ic != nil {
								ic.View(line.Options{Size: 12, Color: s.Palette.TextMuted, Hovered: hov.Get})
							} else if ic := icon(icName); ic != nil {
								ui.Icon(ic).Style(s.FontSize(12))
							}
						})
					}
					stepBtn("chevron-left", "上一个工作表", -1)
					stepBtn("chevron-right", "下一个工作表", 1)
				}, s.Gap(2), s.Align(s.Center), s.NoShrink(true))
			}
		}, s.Height(28), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
	})
}

func (a *app) sheetPillBtn(label string, count, idx int, active bool) {
	ui.ButtonBase().Label(label).Tooltip(fmt.Sprintf("%s (%s)", label, formatInt(count))).OnClick(func() {
		a.sheetSel = idx
		a.sheetSelSig.Set(idx)
		a.syncSheetChoices()
		a.refreshResults(0)
		if a.resultListEl != nil && len(a.results) > 0 {
			a.resultListEl.ScrollTo(0, s.Start)
		}
		a.detailScroll.ScrollTo(0, 0)
	}).Style(s.Dynamic(func() s.Attr {
		tk := a.tk()
		if active {
			return s.Of(
				s.Height(22), s.Padding(0, 9), s.Gap(5), s.Radius(6), s.Align(s.Center), s.NoShrink(true),
				s.Background(tk.SegThumb), s.TextColor(tk.Text),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: tk.PaneShadow}),
			)
		}
		return s.Of(
			s.Height(22), s.Padding(0, 8), s.Gap(5), s.Radius(6), s.Align(s.Center), s.NoShrink(true),
			s.Background(s.Transparent), s.TextColor(tk.TextMuted),
			s.Hover(s.TextColor(s.Palette.Text)),
		)
	})).Children(func() {
		w := 450
		if active {
			w = 600
		}
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(w), s.SingleLine(true), s.MaxWidth(118))
		ui.Text(formatInt(count)).Style(a.stMeta())
	})
}

func (a *app) sheetPopover(panel ui.Element) {
	panel.Style(a.popAttr(), s.Width(320), s.MaxHeight(340))
	ui.SearchField(a.sheetFilterSig).Placeholder("筛选工作表…").Label("筛选工作表").AutoFocus().Style(s.Width(s.Fill))
	ui.ScrollView().Style(s.Grow(1), s.MaxHeight(276), s.Padding(2, 0, 4, 0)).Children(func() {
		ui.Dynamic(func() {
			fq := strings.ToLower(strings.TrimSpace(a.sheetFilterSig.Get()))
			b := a.selectedBook()
			if b == nil {
				return
			}
			vcol(func() {
				if fq == "" {
					a.wbOptionRow("全部工作表", b.Count, a.sheetSel == -1, func() {
						a.sheetPopOpenSig.Set(false)
						a.sheetSel = -1
						a.sheetSelSig.Set(-1)
						a.syncSheetChoices()
						a.refreshResults(0)
					})
				}
				for i, sh := range b.Sheets {
					idx, sheet := i, sh
					if fq != "" && !strings.Contains(strings.ToLower(sheet.Name), fq) {
						continue
					}
					a.wbOptionRow(sheet.Name, sheet.Count, a.sheetSel == idx, func() {
						a.sheetPopOpenSig.Set(false)
						a.sheetSel = idx
						a.sheetSelSig.Set(idx)
						a.syncSheetChoices()
						a.refreshResults(0)
					})
				}
			}, s.Gap(2))
		})
	})
}

func (a *app) copyText(val string) {
	if a.uiCtx != nil {
		a.uiCtx.WriteClipboard(val)
		a.uiCtx.Toast("已复制 " + val)
	}
}

func (a *app) copyOnDbl(el ui.Element, val string) {
	if val != "" {
		el.OnPointer(func(e ui.PointerEvent) {
			if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
				a.copyText(val)
			}
		})
	}
}

func (a *app) categoryList() []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range a.parts {
		if p.Category != "" && !seen[p.Category] {
			seen[p.Category] = true
			out = append(out, p.Category)
		}
	}
	slices.SortFunc(out, func(x, y string) int {
		return strings.Compare(strings.ToLower(categoryName(x)), strings.ToLower(categoryName(y)))
	})
	return out
}

func (a *app) manufacturerList() []string {
	counts := map[string]int{}
	for _, p := range a.parts {
		if p.Manufacturer != "" {
			counts[p.Manufacturer]++
		}
	}
	out := make([]string, 0, len(counts))
	for m := range counts {
		out = append(out, m)
	}
	slices.SortFunc(out, func(x, y string) int {
		if counts[x] != counts[y] {
			return counts[y] - counts[x]
		}
		return strings.Compare(strings.ToLower(x), strings.ToLower(y))
	})
	return out
}
