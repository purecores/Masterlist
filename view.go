package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func stBorder(w float32, c s.Color) s.Attr { return s.Of(s.BorderWidth(w), s.BorderColor(c)) }
func stSize(w, h float32) s.Attr           { return s.Of(s.Width(w), s.Height(h)) }

var (
	stCenter     = s.Of(s.Align(s.Center), s.Justify(s.Center))
	stFill       = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	stFillH      = s.Height(s.Fill)
	stModalCard  = s.Of(s.Padding(20, 24), s.Gap(14), s.Radius(10), s.Background(cMainBg), stBorder(1, cBorderStrong), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: cModalShadow}))
	stIconBtn    = s.Of(stSize(28, 28), s.Radius(6), stCenter, s.TextColor(cTextMuted), s.Hover(s.Background(cSurfaceHover), s.TextColor(cText)))
	stQuietBtn   = s.Of(s.Height(30), s.Padding(0, 8), s.Gap(6), s.Radius(6), s.Align(s.Center), s.TextColor(cTextMuted), s.Hover(s.Background(cSurfaceHover), s.TextColor(cText)))
	stLink       = s.Of(s.Height(22), s.Padding(0, 3), s.Radius(4), s.Align(s.Center), s.TextColor(cAccent), s.Hover(s.TextColor(cAccentHover)))
	stSecLabel   = s.Of(s.FontSize(11.5), s.FontWeight(600), s.TextColor(cTextMuted), s.SingleLine(true))
	stMeta       = s.Of(s.FontSize(10), s.TextColor(cTextFaint), s.SingleLine(true))
	stColHdr     = s.Of(s.FontSize(10.5), s.FontWeight(600), s.TextColor(cTextFaint), s.SingleLine(true))
	stRowBase    = s.Of(s.Height(32), s.Padding(0, 12), s.Gap(8), s.Align(s.Center))
	stDiv        = s.Rule{Width: 1, Color: cBorderSubtle}
	stTitle      = s.Of(s.FontSize(17), s.FontWeight(600), s.TextColor(cText))
	stSub        = s.Of(s.FontSize(11.5), s.TextColor(cTextMuted))
	stErrBox     = s.Of(s.FontSize(11), s.TextColor(cDangerText), s.Padding(5, 8), s.Radius(4), s.Background(cDangerBg))
	stSetTitle   = s.Of(s.FontSize(12), s.FontWeight(600), s.TextColor(cText))
	stSetDesc    = s.Of(s.FontSize(10.5), s.TextColor(cTextMuted), s.Wrap(true))
	stMatchExact = s.Of(s.Background(cMatchBg), s.TextColor(cMatchText), s.FontWeight(600), s.Padding(0, 1.5), s.Radius(2.5))
	stMatchFuzzy = s.Of(s.Background(cMatchFuzzyBg), s.TextColor(cMatchFuzzyTx), s.FontWeight(600), s.DottedUnderline(true), s.DecorationColor(cMatchFuzzyTx), s.Padding(0, 1.5), s.Radius(2.5))
	stMatchPill  = s.Of(s.Height(17), s.Padding(0, 5), s.Radius(8.5), s.Background(cMatchFuzzyBg), s.Align(s.Center), s.NoShrink(true))
	stRiskPill   = s.Of(s.Height(17), s.Padding(0, 5), s.Radius(8.5), s.Background(cDangerBg), stBorder(1, cDangerBorder), s.Align(s.Center), s.NoShrink(true))
	stCommonPill = s.Of(s.Height(17), s.Padding(0, 5), s.Radius(8.5), s.Background(cSuccessBg), s.Align(s.Center), s.NoShrink(true))
)

var resultColumns = []struct {
	label string
	mode  SortMode
}{
	{"零件号", SortBHS}, {"元件名称", SortName}, {"型号 / 规格", SortSpec},
	{"品牌 / 供应商", SortManufacturer}, {"工作表", SortSourceOrder}, {"手册", ""}, {"状态", ""},
}

func hrow(fn func(), st ...s.Attr) ui.Element { return ui.Row().Style(st...).Children(fn) }
func vcol(fn func(), st ...s.Attr) ui.Element { return ui.Column().Style(st...).Children(fn) }
func btn(label string, fn func(), h float32)  { ui.Button(label).OnClick(fn).Style(s.Height(h)) }
func pbtn(label string, fn func(), h float32) { ui.PrimaryButton(label).OnClick(fn).Style(s.Height(h)) }

func iconBtn(name, label string, onClick func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(stIconBtn).Children(func() {
		if ic := icon(name); ic != nil {
			ui.Icon(ic).Style(s.FontSize(14))
		}
	})
}

func accentLink(label string, onClick func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(stLink).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.SingleLine(true))
	})
}

func statusDot(status string) {
	dot, txt, name := cSuccess, cSuccessText, "有效"
	if status == "inactive" {
		dot, txt, name = cTextFaint, cTextMuted, "停用"
	} else if status == "obsolete" {
		dot, txt, name = cWarning, cWarningText, "历史"
	}
	hrow(func() {
		ui.Box().Style(stSize(5, 5), s.Radius(2.5), s.Background(dot))
		ui.Text(name).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(txt), s.SingleLine(true))
	}, s.Height(20), s.Gap(6), s.Align(s.Center))
}

func emptyState(iconName, title, detail string) {
	vcol(func() {
		if ic := icon(iconName); ic != nil {
			ui.Icon(ic).Style(s.FontSize(26), s.TextColor(cTextFaint), s.Margin(0, 0, 2, 0))
		}
		ui.Text(title).Style(s.FontSize(14.5), s.FontWeight(600), s.TextColor(cText), s.TextAlign(s.Center))
		ui.Text(detail).Style(stSub, s.TextAlign(s.Center), s.MaxWidth(420), s.LineHeight(1.5), s.Wrap(true))
	}, s.Grow(1), stCenter, s.Gap(8), s.Padding(40))
}

func modalHeader(titleFn func() string, subtitle string, onClose func()) {
	hrow(func() {
		vcol(func() {
			ui.Text(titleFn).Style(stTitle)
			ui.Text(subtitle).Selectable().Style(stSub)
		}, s.Gap(2), s.Grow(1))
		iconBtn("x", "关闭", onClose)
	}, s.Align(s.Center))
}

func (a *app) view() {
	c := ui.Current()
	a.uiCtx = c
	c.SetThemes(themeLight, themeDark)
	ui.Effect(func() {
		if a.lightThemeSig.Get() {
			c.SetTheme(themeLight)
		} else {
			c.SetTheme(themeDark)
		}
	})
	ui.Effect(func() { c.SetZoom(float32(clampFontScale(a.fontScaleSig.Get()))) })
	ui.Watch(func() [7]float32 {
		_ = a.searchVerSig.Get()
		avail := c.Size().Get().Width - 228
		if a.detailPinnedSig.Get() || (a.inspectorSig.Get() && a.selectedIDSig.Get() != 0) {
			avail -= 336
		}
		return computeColumnWidths(avail, a.resultsSig.Get())
	}, func(w, _ [7]float32) {
		a.colWidthsSig.Set(w)
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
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
	ui.Dialog(a.fileListOpenSig, a.fileListDialog)
}

func (a *app) loadingView() {
	c := ui.Current()
	ui.Column().DragWindow().Style(stFill, s.Background(cAppBg), s.PaddingTop(func() float32 { return max(c.TitleBar().Get().Height-16, 16) })).Children(func() {
		vcol(func() {
			ui.Spinner()
			ui.Text("正在打开器件库").Style(s.FontSize(16), s.FontWeight(600), s.TextColor(cText))
			ui.Text("读取原表结构与器件记录").Style(stSub)
		}, s.Grow(1), stCenter, s.Gap(10))
	})
}

func (a *app) errorView() {
	c := ui.Current()
	ui.Column().DragWindow().Style(stFill, s.Background(cAppBg), s.PaddingTop(func() float32 { return max(c.TitleBar().Get().Height-16, 16) })).Children(func() {
		vcol(func() {
			if ic := icon("circle-alert"); ic != nil {
				ui.Icon(ic).Style(s.FontSize(28), s.TextColor(cDanger))
			}
			ui.Text("无法打开器件库").Style(stTitle)
			ui.Text(a.loadErrSig).Style(s.FontSize(12), s.TextColor(cTextMuted), s.MaxWidth(620), s.Wrap(true), s.TextAlign(s.Center))
			if a.dbPath != "" {
				ui.Text(a.dbPath).Style(stMeta)
			}
			ui.PrimaryButton("重试").OnClick(func() { a.loadErrSig.Set(""); a.loading = true; a.loadingSig.Set(true); go a.loadData(a.win) }).Style(s.Height(30), s.Margin(6, 0, 0, 0))
		}, s.Grow(1), stCenter, s.Gap(10), s.Padding(40))
	})
}

func (a *app) mainShell() {
	hrow(func() {
		a.sidebar()
		vcol(func() {
			a.pageHeader()
			a.scopeStrip()
			hrow(func() {
				a.catalogBody()
				ui.Show(func() bool { return a.detailPinnedSig.Get() || (a.inspectorSig.Get() && a.selectedIDSig.Get() != 0) }, a.detailPanel)
			}, s.Grow(1), s.MinHeight(0), s.Align(s.Stretch))
			a.statusBar()
		}, s.Grow(1), s.MinWidth(0), s.Background(cMainBg))
	}, stFill, s.Background(cAppBg), s.Align(s.Stretch))
}

func (a *app) sidebar() {
	c := ui.Current()
	ui.Column().DragWindow().Style(
		s.Width(228), s.NoShrink(true), stFillH, s.Background(cSidebarBg),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(cBorder), s.Padding(0, 12, 10, 12),
		s.PaddingTop(func() float32 { return max(c.TitleBar().Get().Height, 20) + 2 }), s.Gap(2),
	).Children(func() {
		vcol(func() {
			hrow(func() {
				if appIconBitmap != nil {
					ui.Image(appIconBitmap).Style(stSize(26, 26), s.Radius(uiRadius))
				} else {
					ui.Box().Style(stSize(26, 26), stCenter, s.Radius(uiRadius), s.Background(cAccent)).Children(func() {
						ui.Text("ML").Style(s.FontSize(9.5), s.FontWeight(700), s.TextColor(cAccentText))
					})
				}
				ui.Text("电气柜元件库").Style(s.FontSize(14.5), s.FontWeight(600), s.LetterSpacing(-0.2), s.TextColor(cText), s.SingleLine(true))
			}, s.Height(34), s.Padding(0, 2), s.Gap(10), s.Align(s.Center))
			ui.Divider().Style(s.Background(cBorderSubtle))
		}, s.Gap(10))
		ui.Box().Style(s.Height(8))
		a.navItem("00", "全部器件", func() int { return a.summarySig.Get().Total }, func() bool { return a.workbookSelSig.Get() == -1 }, func() { a.selectWorkbook(-1) })
		ui.Show(func() bool { return a.extCountSig.Get() > 0 }, func() {
			a.navItem("EX", "EPLAN / SAP 扩展库", func() int { return a.extCountSig.Get() }, func() bool { return a.workbookSelSig.Get() == extWorkbookSel }, func() { a.selectWorkbook(extWorkbookSel) })
		})
		hrow(func() {
			ui.Text("原表目录").Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(cTextMuted))
			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf("%d 份", len(a.booksSig.Get())) }).Style(stMeta, s.FontFeatures("tnum"))
		}, s.Padding(2, 6, 10, 8), s.Margin(6, 0, 0, 0), s.Align(s.Center))
		ui.ScrollView().Style(s.Grow(1), s.Gap(1)).Children(func() {
			ui.Dynamic(func() {
				for i, b := range a.booksSig.Get() {
					idx, book := i, b
					a.navItem(fmt.Sprintf("%02d", idx+1), originalTableName(book.SourceFile),
						func() int { return book.Count }, func() bool { return a.workbookSelSig.Get() == idx }, func() { a.selectWorkbook(idx) })
				}
			})
		})
		ui.Divider().Style(s.Background(cBorderSubtle), s.Margin(6, 4))
		vcol(func() {
			ui.Text(func() string {
				sm := a.summarySig.Get()
				return fmt.Sprintf("%d 份原表 · %d 个工作表", sm.Files, sm.Sheets)
			}).Style(stMeta, s.FontFeatures("tnum"))
			ui.Text(func() string {
				return "上次同步 " + valueOr(formatImportedAt(a.summarySig.Get().ImportDate), "—")
			}).Style(stMeta, s.FontFeatures("tnum"))
			hrow(func() {
				accentLink("同步原表", func() { a.triggerSync(false) })
				accentLink("手册文件", a.openFileList)
			}, s.Gap(14), s.Align(s.Center), s.Margin(4, 0, 0, 0))
		}, s.Padding(2, 8, 2, 10), s.Gap(4))
	})
}

func (a *app) navItem(ordinal, label string, countFn func() int, selFn func() bool, onClick func()) {
	pick := func(x, y s.Color) func() s.Color {
		return func() s.Color {
			if selFn() {
				return x
			}
			return y
		}
	}
	ui.ButtonBase().Label(label).OnClick(onClick).Style(
		s.Height(30), s.Padding(0, 10, 0, 8), s.Gap(9), s.Radius(uiRadius), s.Align(s.Center),
		s.Background(pick(cAccentBg, s.Transparent)), s.Hover(s.Background(cSurfaceHover)),
	).Children(func() {
		ui.Box().Style(s.Width(2), s.Height(14), s.Background(pick(cAccent, cBorder)))
		ui.Text(ordinal).Style(s.FontSize(10), s.FontFeatures("tnum"), s.Width(20), s.NoShrink(true), s.SingleLine(true), s.TextColor(pick(cAccent, cTextFaint)))
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.Grow(1), s.SingleLine(true), s.TextColor(pick(cText, cTextMuted)))
		ui.Text(func() string { return formatInt(countFn()) }).Style(s.FontSize(10), s.FontFeatures("tnum"), s.SingleLine(true), s.TextColor(pick(cTextMuted, cTextFaint)))
	})
}

func (a *app) pageHeader() {
	c := ui.Current()
	ui.Row().DragWindow().Style(
		s.Height(58), s.Gap(10), s.Align(s.Center), s.Background(cMainBg), s.PaddingLeft(20),
		s.PaddingTop(func() float32 { return max(c.TitleBar().Get().Height-30, 10) }),
		s.PaddingRight(func() float32 { return max(c.TitleBar().Get().Right+16, 148) }),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(cBorder),
	).Children(func() {
		vcol(func() {
			ui.Text(func() string {
				_, _ = a.workbookSelSig.Get(), a.sheetSelSig.Get()
				if sh := a.selectedSheet(); sh != "" {
					return sh
				}
				if b := a.selectedBook(); b != nil {
					if b.SourceFile == virtualEplanSAPFile {
						return b.Category
					}
					return originalTableName(b.SourceFile)
				}
				return "全部器件"
			}).Selectable().Style(stTitle, s.SingleLine(true), s.NoShrink(true))
			ui.Text(func() string {
				_, _ = a.workbookSelSig.Get(), a.sheetSelSig.Get()
				cnt := formatInt(len(a.resultsSig.Get())) + " 件"
				if b := a.selectedBook(); b != nil {
					trail := originalTableName(b.SourceFile)
					if b.SourceFile == virtualEplanSAPFile {
						trail = b.Category
					}
					if sh := a.selectedSheet(); sh != "" {
						trail += " / " + sh
					}
					return trail + " · " + cnt
				}
				return "共 " + cnt + "，来自 " + formatInt(len(a.booksSig.Get())) + " 份原表"
			}).Selectable().Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.SingleLine(true))
		}, s.NoShrink(true), s.Gap(1), s.Justify(s.Center))
		ui.Spacer()
		ui.SearchField(a.querySig).Placeholder("搜索零件号、型号、订货号...").Label("搜索器件").
			OnChange(func() { a.query = a.querySig.Peek(); a.refreshResults(0); a.detailScroll.ScrollTo(0, 0) }).
			Ref(&a.searchEl).Style(s.Width(210))
		a.filterMenuBtn()
		a.sortMenuBtn()
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(cBorderSubtle), s.NoShrink(true))

		ui.ButtonBase().Label("切换外观").Tooltip(func() string {
			_, _ = a.lightThemeSig.Get(), a.themeModeSig.Get()
			_, tip := a.themeButton()
			return tip
		}).OnClick(a.toggleTheme).Style(stIconBtn).Children(func() {
			ui.Dynamic(func() {
				_, _ = a.lightThemeSig.Get(), a.themeModeSig.Get()
				if name, _ := a.themeButton(); icon(name) != nil {
					ui.Icon(icon(name)).Style(s.FontSize(14))
				}
			})
		})
		ui.ButtonBase().Label("详情栏").Tooltip("详情栏").OnClick(func() {
			on := !a.inspectorOpen
			a.inspectorOpen, a.cfg.DetailPinned = on, on
			a.inspectorSig.Set(on)
			a.detailPinnedSig.Set(on)
			_ = saveConfig(a.exeDir, a.cfg)
		}).Style(stIconBtn, s.Background(func() s.Color {
			if a.detailPinnedSig.Get() || (a.inspectorSig.Get() && a.selectedIDSig.Get() != 0) {
				return cAccentBg
			}
			return s.Transparent
		})).Children(func() {
			if ic := icon("columns-3"); ic != nil {
				ui.Icon(ic).Style(s.FontSize(14))
			}
		})
		iconBtn("settings", "目录与设置", a.openDatasheetSettings)
		pbtn("+ 新增器件", a.openAdd, 30)
	})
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
	toolMenuBtn("sliders-horizontal", func() string {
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
			m.Item("清除全部筛选").OnClick(a.clearFilters)
		}
	})
}

func (a *app) setFilter(dst, cfgDst *string, val string) {
	*dst, *cfgDst = val, val
	_ = saveConfig(a.exeDir, a.cfg)
	a.refreshResults(0)
}

func (a *app) sortMenuBtn() {
	toolMenuBtn("arrow-up-down", func() string {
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

func toolMenuBtn(iconName string, labelFn func() string, activeFn func() bool, build func(*ui.Menu)) {
	pick := func(x, y s.Color) func() s.Color {
		return func() s.Color {
			if activeFn() {
				return x
			}
			return y
		}
	}
	ui.ButtonBase().Label(labelFn).Tooltip(labelFn).Menu(build).Style(
		s.Height(30), s.Padding(0, 9), s.Gap(6), s.Radius(6), s.Align(s.Center), s.BorderWidth(1),
		s.BorderColor(pick(cAccent, cBorder)), s.Background(pick(cAccentBg, cSurface)), s.Hover(s.Background(cSurfaceHover)),
	).Children(func() {
		if ic := icon(iconName); ic != nil {
			ui.Icon(ic).Style(s.FontSize(12), s.TextColor(pick(cAccent, cTextMuted)))
		}
		ui.Text(labelFn).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true), s.TextColor(pick(cAccent, cText)))
		if ic := icon("chevron-down"); ic != nil {
			ui.Icon(ic).Style(s.FontSize(10), s.TextColor(cTextFaint))
		}
	})
}

func (a *app) scopeStrip() {
	ui.Show(func() bool {
		_, _ = a.filterVerSig.Get(), a.searchVerSig.Get()
		return a.workbookSelSig.Get() != -1 || a.filterActive() || len(a.activeTokens) > 0
	}, func() {
		hrow(func() {
			ui.Show(func() bool { return a.workbookSelSig.Get() != -1 }, func() {
				ui.Text("工作表").Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(cTextMuted), s.NoShrink(true))
				iconBtn("chevron-left", "上一个工作表", func() { a.stepSheet(-1) })
				ui.Combobox(a.sheetChoiceSig, a.sheetChoicesSig).Label("工作表").OnChange(func() { a.chooseSheet(a.sheetChoiceSig.Peek()) }).Style(s.Width(250))
				iconBtn("chevron-right", "下一个工作表", func() { a.stepSheet(1) })
				ui.Text(func() string {
					_, _ = a.workbookSelSig.Get(), a.sheetSelSig.Get()
					b := a.selectedBook()
					if b == nil {
						return ""
					}
					sh := a.selectedSheet()
					if sh == "" {
						return fmt.Sprintf("显示全部 %s 件器件", formatInt(b.Count))
					}
					for _, si := range b.Sheets {
						if si.Name == sh {
							return fmt.Sprintf("当前工作表 %s · %s 件", sh, formatInt(si.Count))
						}
					}
					return sh
				}).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.SingleLine(true))
			})
			ui.Show(func() bool { _ = a.searchVerSig.Get(); return len(a.activeTokens) > 0 }, func() {
				hrow(func() {
					ui.ButtonBase().Label("清除搜索").Tooltip("点击清除搜索关键词").OnClick(func() {
						a.query = ""
						a.querySig.Set("")
						a.refreshResults(0)
						a.detailScroll.ScrollTo(0, 0)
					}).Style(s.Height(22), s.Padding(0, 8), s.Gap(5), s.Radius(11), s.Background(cMatchBg), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Box().Style(stSize(5, 5), s.Radius(2.5), s.Background(cWarning))
						ui.Text(func() string {
							_, _ = a.searchVerSig.Get(), a.resultsSig.Get()
							return fmt.Sprintf("搜索 \"%s\" · 命中 %s 件 · 按相关度排序", truncateSnippet(a.query, 24), formatInt(len(a.results)))
						}).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(cMatchText), s.SingleLine(true))
						if ic := icon("x"); ic != nil {
							ui.Icon(ic).Style(s.FontSize(9), s.TextColor(cMatchText))
						}
					})
					ui.Spans([]ui.Span{
						{Text: "全字", Style: stMatchExact},
						{Text: "  "},
						{Text: "模糊", Style: stMatchFuzzy},
					}).Style(s.FontSize(10), s.TextColor(cTextFaint), s.NoShrink(true), s.SingleLine(true))
				}, s.Align(s.Center), s.Gap(8), s.NoShrink(true))
			})
			ui.Spacer()
			ui.Dynamic(func() {
				_ = a.filterVerSig.Get()
				if !a.filterActive() {
					return
				}
				chip := func(label string, fn func()) {
					ui.ButtonBase().Label(label).OnClick(func() { fn(); _ = saveConfig(a.exeDir, a.cfg); a.refreshResults(0) }).
						Style(s.Height(22), s.Padding(0, 8), s.Gap(5), s.Radius(11), s.Background(cAccentBg), s.Align(s.Center)).Children(func() {
						ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(cAccent), s.SingleLine(true))
						if ic := icon("x"); ic != nil {
							ui.Icon(ic).Style(s.FontSize(9), s.TextColor(cAccent))
						}
					})
				}
				if a.filterStatus > 0 {
					chip("状态: "+filterStatusOptions[a.filterStatus], func() { a.filterStatus = 0 })
				}
				if a.filterCategory != "" {
					chip("类别: "+categoryName(a.filterCategory), func() { a.filterCategory, a.cfg.CategoryFilter = "", "" })
				}
				if a.filterMfr != "" {
					chip("品牌: "+a.filterMfr, func() { a.filterMfr, a.cfg.ManufacturerFilter = "", "" })
				}
				if a.filterTypes > 0 {
					chip(filterTypeOptions[a.filterTypes], func() { a.filterTypes, a.cfg.DatasheetOnly = 0, false })
				}
				if a.filterEnrich > 0 {
					chip(filterEnrichOptions[a.filterEnrich], func() { a.filterEnrich = 0 })
				}
				accentLink("清除筛选", a.clearFilters)
			})
		}, s.Height(38), s.Padding(0, 20), s.Align(s.Center), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(cBorderSubtle), s.Background(cAppBg))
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

func (a *app) colWidth(idx int) func() s.Length {
	return func() s.Length { return s.Px(a.colWidthsSig.Get()[idx]) }
}

func (a *app) catalogBody() {
	vcol(func() {
		ui.Show(func() bool { return len(a.resultsSig.Get()) == 0 }, func() {
			vcol(func() {
				emptyState("search", "没有找到匹配的器件", "换个关键词试试，或从左侧选择其他原表分类。")
				ui.Show(func() bool { return a.extHitCntSig.Get() > 0 }, func() {
					ui.PrimaryButton(func() string {
						return fmt.Sprintf("在 EPLAN / SAP 扩展库中查看 (%s 件)", formatInt(a.extHitCntSig.Get()))
					}).OnClick(func() { a.selectWorkbook(extWorkbookSel) }).Style(s.Height(30), s.Padding(0, 14), s.Margin(-24, 0, 24, 0))
				})
			}, s.Grow(1), stCenter)
		}, func() {
			head := a.tableHeader()
			a.resultListEl = ui.List(a.resultsSig, func(p *Part) int64 { return p.ID }, a.resultRow).
				Select(a.selectedIDSig).RowHeight(32).RowWidth(func() float64 {
				w := a.colWidthsSig.Get()
				return float64(72 + w[0] + w[1] + w[2] + w[3] + w[4] + w[5] + w[6])
			}).
				RowLabel(func(p *Part) string { return p.BHSNo + " " + p.Name() }).
				OnActivate(func(_ *Part) { a.openEdit() }).ScrollWith(head).Label("器件列表").Style(s.Grow(1))
			ui.Effect(func() {
				if a.selectedIDSig.Get() != 0 {
					a.detailScroll.ScrollTo(0, 0)
				}
			})
		})
	}, s.Grow(1), s.MinWidth(0))
}

func (a *app) tableHeader() ui.Element {
	return hrow(func() {
		for i, col := range resultColumns {
			idx, col := i, col
			wFn := a.colWidth(idx)
			if col.mode == "" {
				ui.Text(col.label).Style(stColHdr, s.Width(wFn), s.NoShrink(true), s.TextAlign(s.Center))
				continue
			}
			active := func() bool { return sortModeFromLabel(a.sortLabelSig.Get()) == col.mode }
			ui.Row().Style(s.Height(26), s.Width(wFn), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ButtonBase().Label("按 "+col.label+" 排序").OnClick(func() {
					if a.sortLabel == col.label {
						a.setSortDesc(!a.sortDesc)
					} else {
						a.setSort(col.label)
					}
				}).Style(s.Height(24), s.Align(s.Center), s.Justify(s.Start), s.Gap(3)).Children(func() {
					ui.Text(col.label).Style(s.FontSize(10.5), s.FontWeight(600), s.SingleLine(true), s.TextColor(func() s.Color {
						if active() {
							return cText
						}
						return cTextFaint
					}))
					ui.Show(active, func() {
						ui.Dynamic(func() {
							name := "arrow-up"
							if a.sortDescSig.Get() {
								name = "arrow-down"
							}
							if ic := icon(name); ic != nil {
								ui.Icon(ic).Style(s.FontSize(9), s.TextColor(cText))
							}
						})
					})
				})
			})
		}
	}, s.Height(30), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Overflow(s.Clip), s.BorderWidth(1, 0, 1, 0), s.BorderColor(cBorderSubtle), s.Background(cMainBg))
}

func (a *app) resultRow(p *Part, row ui.ListRow) {
	r := ui.Row().Style(stRowBase, s.Background(func() s.Color {
		if row.Selected() {
			return cRowSelected
		}
		if row.Index()%2 == 1 {
			return cRowOdd
		}
		return cRowEven
	}), s.Hover(s.Background(cRowHover)))
	r.DrawOver(func(pt *ui.Painter, rect ui.Rect) {
		if a.selectedIDSig.Peek() == p.ID {
			pt.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: 2, H: rect.H}, a.uiCtx.Theme().Accent, 0)
		}
	})
	r.Children(func() {
		bhsCol, nameCol := cText, cText
		if p.Status == "obsolete" {
			bhsCol = cTextMuted
		}
		if p.Discontinued {
			nameCol = cTextMuted
		}
		ui.Spans(a.matchFieldSpans(p.ID, p.BHSNo, "未编号")).Style(s.FontFeatures("tnum"), s.FontSize(11.5), s.FontWeight(600), s.TextColor(bhsCol), s.Width(a.colWidth(0)), s.NoShrink(true), s.SingleLine(true)).TooltipTruncated()
		hrow(func() {
			ui.Spans(a.matchSpans(p.ID, p.Name())).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(nameCol), s.Shrink(1), s.SingleLine(true)).TooltipTruncated()
			if warn := sapRiskWarning(p); warn != "" {
				tip := "SAP 状态 " + sapStatusLabel(p.Enrich.SAPStatus) + "（原表仍标有效）"
				if p.Enrich.SAPFollowUp != "" {
					tip += " · 替代料：" + p.Enrich.SAPFollowUp
				}
				ui.Row().Tooltip(tip).Style(stRiskPill).Children(func() {
					ui.Text(warn).Style(s.FontSize(9.5), s.FontWeight(700), s.TextColor(cDangerText), s.SingleLine(true))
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
				}).Style(stMatchPill).Children(func() {
					ui.Text(func() string {
						_ = a.searchVerSig.Get()
						if a.matchInfo == nil {
							return ""
						}
						return a.matchInfo[p.ID].badgeLabel
					}).Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(cMatchFuzzyTx), s.SingleLine(true))
				})
			})
		}, s.Width(a.colWidth(1)), s.NoShrink(true), s.Gap(6), s.Align(s.Center), s.Overflow(s.Clip))
		ui.Spans(a.matchFieldSpans(p.ID, p.Spec, "—")).Style(stSub, s.Width(a.colWidth(2)), s.NoShrink(true), s.SingleLine(true)).TooltipTruncated()
		ui.Spans(a.matchFieldSpans(p.ID, p.Manufacturer, "—")).Style(stSub, s.Width(a.colWidth(3)), s.NoShrink(true), s.SingleLine(true)).TooltipTruncated()
		ui.Spans(a.matchSpans(p.ID, p.SourceLabel())).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(a.colWidth(4)), s.NoShrink(true), s.SingleLine(true)).TooltipTruncated()
		hrow(func() {
			ui.Dynamic(func() {
				_ = a.pdfVerSig.Get()
				pdfs := a.pdfScanner.FindForBHS(p.BHSNo)
				if len(pdfs) == 0 {
					ui.Text("—").Style(s.FontSize(10.5), s.TextColor(cTextFaint))
					return
				}
				ui.ButtonBase().Label("查看数据手册").OnClick(func() {
					a.selectedIDSig.Set(p.ID)
					a.inspectorOpen = true
					a.inspectorSig.Set(true)
					a.detailScroll.ScrollTo(0, 0)
					if len(pdfs) == 1 {
						a.openPDFInDefault(pdfs[0].FullPath)
					} else {
						a.toast(fmt.Sprintf("%s 有 %d 份数据手册，见右侧详情", p.BHSNo, len(pdfs)))
					}
				}).Style(s.Height(22), s.Padding(0, 4), s.Radius(uiRadius), s.Align(s.Center), s.Hover(s.Background(cAccentBg))).Children(func() {
					ui.Textf("%d", len(pdfs)).Style(s.FontSize(10.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(cAccent))
				})
			})
		}, s.Width(a.colWidth(5)), s.NoShrink(true), stCenter)
		hrow(func() { statusDot(p.Status) }, s.Width(a.colWidth(6)), s.NoShrink(true), s.Justify(s.Center))
	})
}

func (a *app) detailPanel() {
	vcol(func() {
		ui.Dynamic(func() {
			selID := a.selectedIDSig.Get()
			_, _ = a.resultsSig.Get(), a.searchVerSig.Get()
			var p *Part
			for _, item := range a.results {
				if item.ID == selID {
					p = item
					break
				}
			}
			if p == nil {
				hrow(func() {
					ui.Text("器件详情").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(cTextMuted))
					ui.Spacer()
					iconBtn("x", "隐藏详情栏", func() {
						a.inspectorOpen, a.cfg.DetailPinned = false, false
						a.inspectorSig.Set(false)
						a.detailPinnedSig.Set(false)
						_ = saveConfig(a.exeDir, a.cfg)
					})
				}, s.Padding(14, 18), s.Align(s.Center))
				emptyState("info", "选择一个器件", "点击列表中的任意一行，规格、来源与手册会显示在这里。")
				return
			}
			a.detailHeader(p)
			ui.Divider().Style(s.Background(cBorderSubtle))
			ui.ScrollView().TrackScroll(a.detailScroll).Selectable().Style(s.Grow(1), s.Padding(14, 18, 24, 18), s.Gap(14)).Children(func() {
				a.datasheetCard(p)
				a.sapCard(p)
				a.eplanCard(p)
				a.sourceCard(p)
				a.detailSection(p.ID, "规格", [][2]string{{"型号", p.Spec}, {"品牌", p.Manufacturer}, {"订货号", p.OrderNo}, {"单位", p.Unit}, {"属性", p.Dispo}})
				a.detailSection(p.ID, "分类与机型", [][2]string{{"类别", categoryName(p.Category)}, {"子类别", p.Subcategory}, {"机型 / 功能", p.Machine}, {"认证", p.Cert}, {"WHR 进口", p.ImportFlag}})
				a.detailSection(p.ID, "替代与关联", [][2]string{{"CN 零件号", p.CNPartNo}, {"DongAn 外包号", p.DonganPartNo}, {"S 零件号", p.SPartNo}})
				a.alternateLinks(p)
				a.detailSection(p.ID, "库存与供货", [][2]string{{"价格", p.Price}, {"备件级别", p.SpareLevel}, {"当前库存", p.Stock}, {"安全库存", p.SafetyStock}, {"协议库存", p.ProtocolStock}, {"起订量 MOQ", p.MOQ}, {"货期", p.Delivery}, {"SLOB", p.SLOB}})
				if p.Remark != "" {
					a.detailSection(p.ID, "备注", [][2]string{{"说明", p.Remark}})
				}
				if p.Origin == "eplan_sap" {
					ui.Text("来源：EPLAN / SAP 增强扩展库（未收录至 Masterlist 总表）").Style(stMeta, s.Wrap(true))
				} else {
					ui.Textf("记录 #%d · 更新于 %s", p.ID, valueOr(formatImportedAt(p.UpdatedAt), "—")).Style(stMeta, s.Wrap(true))
				}
			})
		})
	}, s.Width(336), s.NoShrink(true), stFillH, s.Background(cSidebarBg), s.BorderWidth(0, 0, 0, 1), s.BorderColor(cBorder))
}

func (a *app) detailHeader(p *Part) {
	vcol(func() {
		hrow(func() {
			statusDot(p.Status)
			if p.Enrich != nil && strings.EqualFold(p.Enrich.EplanGroup, "common") {
				ui.Row().Style(stCommonPill).Children(func() {
					ui.Text("EPLAN 常用").Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(cSuccessText), s.SingleLine(true))
				})
			}
			if p.Origin == "eplan_sap" {
				ui.Row().Style(stMatchPill).Children(func() {
					ui.Text("扩展库").Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(cMatchFuzzyTx), s.SingleLine(true))
				})
			}
			ui.Spacer()
			iconBtn("copy", "复制零件号", func() {
				if p.BHSNo != "" {
					a.copyText(p.BHSNo)
				}
			})
			iconBtn("x", "收起详情", func() { a.inspectorOpen = false; a.inspectorSig.Set(false) })
		}, s.Align(s.Center), s.Gap(6))
		ui.Column().Selectable().Style(s.Gap(2)).Children(func() {
			a.copyOnDbl(ui.Spans(a.matchFieldSpans(p.ID, p.BHSNo, "未编号")).Selectable().Style(s.FontSize(19), s.FontWeight(600), s.Font("monospace"), s.LetterSpacing(-0.3), s.TextColor(cText), s.SingleLine(true)), p.BHSNo)
			a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, p.Name())).Selectable().Style(s.FontSize(13), s.FontWeight(500), s.TextColor(cText), s.Wrap(true)), p.Name())
			if sec := p.SecondaryName(); sec != "" {
				ui.Spans(a.matchSpans(p.ID, sec)).Selectable().Style(s.FontSize(11), s.TextColor(cTextFaint), s.Wrap(true))
			}
			if line := strings.Trim(strings.Join([]string{p.Spec, p.Manufacturer}, " · "), " ·"); line != "" {
				ui.Spans(a.matchSpans(p.ID, line)).Selectable().Style(s.FontSize(11), s.TextColor(cTextMuted), s.SingleLine(true))
			}
		})
		if sapRiskWarning(p) != "" {
			vcol(func() {
				hrow(func() {
					ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(cDanger), s.NoShrink(true))
					ui.Text("SAP 状态 "+sapStatusLabel(p.Enrich.SAPStatus)+"（原表仍标有效）").Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(cDangerText), s.Wrap(true), s.Grow(1))
				}, s.Align(s.Center), s.Gap(6))
				if fu := strings.TrimSpace(p.Enrich.SAPFollowUp); fu != "" {
					hrow(func() {
						ui.Text("后续替代料:").Style(s.FontSize(10.5), s.TextColor(cDangerText), s.NoShrink(true))
						if looksLikePartNumber(fu) {
							accentLink("跳转 "+fu, func() {
								if !a.jumpToPart(fu) {
									a.copyText(fu)
									a.toast("库中未找到 " + fu + "，已复制")
								}
							})
						} else {
							ui.Text(fu).Selectable().Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(cDangerText), s.Wrap(true))
						}
					}, s.Align(s.Center), s.Gap(6))
				}
			}, s.Padding(6, 9), s.Gap(4), s.Radius(6), s.Background(cDangerBg), stBorder(1, cDangerBorder))
		}
		if a.matchInfo != nil {
			if mi := a.matchInfo[p.ID]; mi.badgeTip != "" {
				hrow(func() {
					ui.Box().Style(stSize(5, 5), s.Radius(2.5), s.Background(cMatchFuzzyTx), s.NoShrink(true))
					ui.Text(mi.badgeTip).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(cMatchFuzzyTx), s.Wrap(true), s.Grow(1))
				}, s.Padding(4, 8), s.Gap(6), s.Radius(6), s.Background(cMatchFuzzyBg), s.Align(s.Center))
			}
		}
		hrow(func() {
			editLbl := "修改器件"
			if p.Origin == "eplan_sap" {
				editLbl = "收入本地器件库"
			}
			ui.PrimaryButton(editLbl).OnClick(a.openEdit).Style(s.Height(28), s.Padding(0, 12))
			if p.SourceFile != "" && p.SourceFile != virtualEplanSAPFile {
				ui.ButtonBase().Label("在分类中定位").Tooltip("在分类中定位").OnClick(func() { a.showPartSource(p) }).Style(stQuietBtn).Children(func() {
					if ic := icon("folder-open"); ic != nil {
						ui.Icon(ic).Style(s.FontSize(13), s.TextColor(cTextMuted))
					}
					ui.Text("在分类中定位").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(cTextMuted), s.SingleLine(true))
				})
			}
		}, s.Gap(8), s.Margin(2, 0, 0, 0))
	}, s.Gap(8), s.Padding(14, 18))
}

func (a *app) sapCard(p *Part) {
	e := p.Enrich
	if !e.HasSAP() {
		return
	}
	vcol(func() {
		hrow(func() {
			ui.Text("SAP 物料主数据").Style(stSecLabel)
			if e.SAPPlant != "" {
				ui.Text("工厂 " + e.SAPPlant).Style(stMeta)
			}
			ui.Spacer()
			if e.SAPStatus != "" {
				stCol := cSuccessText
				if e.IsSAPBlocked() {
					stCol = cDangerText
				} else if e.SAPStatus != "50" {
					stCol = cWarningText
				}
				ui.Text(sapStatusLabel(e.SAPStatus)).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(stCol), s.SingleLine(true))
			}
		}, s.Align(s.Center), s.Gap(6))
		rows := [][2]string{
			{"SAP 净价", e.SAPPriceText()},
			{"备件标识", sapSpareLabel(e.SAPSpare)},
			{"采购类型", sapProcLabel(e.SAPProcType)},
			{"SAP 规格", e.SAPDims},
			{"SAP 描述", e.SAPDesc},
			{"SAP 品牌", e.SAPMfr},
		}
		for _, f := range rows {
			if strings.TrimSpace(f[1]) == "" {
				continue
			}
			val := f[1]
			hrow(func() {
				ui.Text(f[0]).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(96), s.NoShrink(true))
				a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, val)).Selectable().Style(s.FontSize(11.5), s.TextColor(cText), s.Grow(1), s.Wrap(true)), val)
			}, s.Align(s.Start), s.Gap(10), s.Padding(3, 0))
		}
		for _, linkRow := range [][2]string{{"后续替代料", e.SAPFollowUp}, {"SAP 旧料号", e.SAPOldNo}} {
			val := strings.TrimSpace(linkRow[1])
			if val == "" {
				continue
			}
			hrow(func() {
				ui.Text(linkRow[0]).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(96), s.NoShrink(true))
				hrow(func() {
					for _, tok := range splitPartNumbers(val) {
						t := tok
						if !looksLikePartNumber(t) {
							ui.Spans(a.matchSpans(p.ID, t)).Selectable().Style(s.FontSize(11.5), s.TextColor(cText), s.Wrap(true))
							continue
						}
						accentLink(t, func() {
							if !a.jumpToPart(t) {
								a.copyText(t)
								a.toast("库中未找到 " + t + "，已复制")
							}
						})
					}
				}, s.Grow(1), s.Gap(6), s.Wrap(true))
			}, s.Align(s.Center), s.Gap(10), s.Padding(3, 0))
		}
	}, s.Gap(4))
}

func (a *app) eplanCard(p *Part) {
	e := p.Enrich
	if !e.HasEplan() {
		return
	}
	vcol(func() {
		hrow(func() {
			ui.Text("EPLAN 部件库").Style(stSecLabel)
			ui.Spacer()
			if e.EplanGroup != "" {
				col := cTextFaint
				if strings.EqualFold(e.EplanGroup, "common") {
					col = cSuccessText
				}
				ui.Text(eplanGroupLabel(e.EplanGroup)).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(col), s.SingleLine(true))
			}
		}, s.Align(s.Center), s.Gap(6))
		rows := [][2]string{
			{"外形尺寸", e.DimsText()},
			{"技术参数", e.EplanTech},
			{"EPLAN 型号", e.EplanType},
			{"EPLAN 订货号", e.EplanOrder},
			{"英文全称", e.FullEplanDesc()},
			{"原理图宏", e.EplanSMacro},
			{"2D 图形宏", e.EplanGMacro},
			{"产品分组", e.EplanProduct},
		}
		for _, f := range rows {
			if strings.TrimSpace(f[1]) == "" {
				continue
			}
			val := f[1]
			hrow(func() {
				ui.Text(f[0]).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(96), s.NoShrink(true))
				a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, val)).Selectable().Style(s.FontSize(11.5), s.TextColor(cText), s.Grow(1), s.Wrap(true)), val)
			}, s.Align(s.Start), s.Gap(10), s.Padding(3, 0))
		}
		if e.EplanImage != "" {
			imgPath := e.ResolveImagePath(resolveConfiguredDir(a.exeDir, a.cfg.EplanImageDir))
			hrow(func() {
				ui.Text("器件图片").Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(96), s.NoShrink(true))
				vcol(func() {
					ui.Text(e.EplanImage).Selectable().Style(stMeta, s.Wrap(true))
					if imgPath != "" {
						accentLink("打开图片", func() { _ = shellOpenPath(imgPath) })
					}
				}, s.Grow(1), s.Gap(2))
			}, s.Align(s.Start), s.Gap(10), s.Padding(3, 0))
		}
	}, s.Gap(4))
}

func (a *app) datasheetCard(p *Part) {
	ui.Dynamic(func() {
		_ = a.pdfVerSig.Get()
		matched, hidden := a.pdfScanner.FindForBHS(p.BHSNo), a.pdfScanner.DedupedGroupCount(p.BHSNo)
		vcol(func() {
			hrow(func() {
				ui.Text("数据手册").Style(stSecLabel)
				if len(matched) > 0 {
					ui.Textf("%d 份", len(matched)).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(cAccent))
				}
				ui.Spacer()
				if a.pdfScanner.Scanning() {
					ui.Text("同步中…").Style(stMeta)
				}
				accentLink("文件列表", a.openFileList)
			}, s.Align(s.Center), s.Gap(6))
			if len(matched) == 0 {
				ui.Text("没有匹配的手册").Style(stSub)
				ui.Text("文件名需包含零件号 " + valueOr(p.BHSNo, "-")).Style(stMeta)
				hrow(func() {
					accentLink("配置目录", a.openDatasheetSettings)
					accentLink("同步索引", func() { a.scanDatasheetsAsync(true) })
				}, s.Gap(14), s.Margin(2, 0, 0, 0))
				return
			}
			ui.Column().Dividers(stDiv).Children(func() {
				for _, pdf := range matched {
					pdf := pdf
					ui.Column().Selectable().Style(s.Padding(7, 0), s.Gap(4)).Children(func() {
						a.copyOnDbl(ui.Text(pdf.Name).Selectable().Style(s.FontSize(11), s.FontWeight(500), s.TextColor(cText), s.Wrap(true)), pdf.Name)
						hrow(func() {
							ui.Text(formatFileSize(pdf.Size) + " · " + formatModTime(pdf.ModTime)).Style(stMeta)
							ui.Spacer()
							accentLink("打开", func() { a.openPDFInDefault(pdf.FullPath) })
							accentLink("定位", func() { revealPDF(pdf.FullPath) })
						}, s.Align(s.Center), s.Gap(8))
					})
				}
			})
			if hidden > 0 {
				ui.Textf("另有 %d 份同名同大小的文件按重复处理，未显示。", hidden).Style(stMeta, s.Wrap(true))
			}
		}, s.Gap(6))
	})
}

func (a *app) sourceCard(p *Part) {
	if p.SourceFile == virtualEplanSAPFile {
		vcol(func() {
			ui.Text("来源").Style(stSecLabel)
			ui.Text("EPLAN / SAP 增强扩展库（尚未收录到 Masterlist 人工总表）").Style(s.FontSize(11), s.TextColor(cTextMuted), s.Wrap(true))
		}, s.Gap(4))
		return
	}
	if p.SourceFile == "" {
		vcol(func() {
			ui.Text("来源").Style(stSecLabel)
			ui.Text("手动维护记录（未关联原表）").Style(s.FontSize(11), s.TextColor(cTextMuted), s.Wrap(true))
		}, s.Gap(4))
		return
	}
	multiSheet := slices.ContainsFunc(a.books, func(b WorkbookInfo) bool { return b.SourceFile == p.SourceFile && len(b.Sheets) > 1 })
	vcol(func() {
		ui.Text("来源").Style(stSecLabel)
		ui.Column().Selectable().Style(s.Gap(3)).Children(func() {
			a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, p.SourceFile)).Selectable().Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(cText), s.Wrap(true)), p.SourceFile)
			sh := valueOr(p.SourceSheet, p.Subcategory)
			if p.SourceRow > 0 {
				sh = fmt.Sprintf("%s · 第 %d 行", sh, p.SourceRow)
			}
			ui.Spans(a.matchSpans(p.ID, sh)).Style(stMeta)
		})
		hrow(func() {
			accentLink("打开原表", func() { a.openExcelFile(p.SourceFile) })
			accentLink("定位原表", func() { a.locateExcelFile(p.SourceFile) })
			if multiSheet {
				accentLink("下一个工作表", func() { a.stepSheet(1) })
			}
		}, s.Gap(10), s.Margin(2, 0, 0, 0))
	}, s.Gap(6))
}

func (a *app) detailSection(partID int64, title string, fields [][2]string) {
	if !slices.ContainsFunc(fields, func(f [2]string) bool { return strings.TrimSpace(f[1]) != "" }) {
		return
	}
	vcol(func() {
		ui.Text(title).Style(stSecLabel)
		for _, f := range fields {
			if strings.TrimSpace(f[1]) == "" {
				continue
			}
			val := f[1]
			hrow(func() {
				ui.Text(f[0]).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(96), s.NoShrink(true))
				a.copyOnDbl(ui.Spans(a.matchSpans(partID, val)).Selectable().Style(s.FontSize(11.5), s.TextColor(cText), s.Grow(1), s.Wrap(true)), val)
			}, s.Align(s.Start), s.Gap(10), s.Padding(4, 0))
		}
	}, s.Gap(6))
}

func (a *app) alternateLinks(p *Part) {
	if strings.TrimSpace(p.AlternateNo) == "" && strings.TrimSpace(p.RelatedPart) == "" {
		return
	}
	vcol(func() {
		ui.Text("替代零件").Style(stSecLabel)
		for _, l := range [][2]string{{"旧零件号 / G No.", p.AlternateNo}, {"二手 / 关联零件号", p.RelatedPart}} {
			val := strings.TrimSpace(l[1])
			if val == "" {
				continue
			}
			hrow(func() {
				ui.Text(l[0]).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Width(96), s.NoShrink(true))
				hrow(func() {
					for _, tok := range splitPartNumbers(val) {
						t := tok
						if !looksLikePartNumber(t) {
							ui.Text(t).Selectable().Style(s.FontSize(11.5), s.TextColor(cText), s.Wrap(true))
							continue
						}
						accentLink(t, func() {
							if !a.jumpToPart(t) {
								a.copyText(t)
								a.toast("库中没有 " + t + "，已复制该零件号")
							}
						})
					}
				}, s.Grow(1), s.Gap(8), s.Wrap(true))
			}, s.Align(s.Start), s.Gap(10), s.Padding(4, 0))
		}
	}, s.Gap(6))
}

func (a *app) statusBar() {
	hrow(func() {
		ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(cSuccess))
		ui.Text("已连接数据库").Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.SingleLine(true))
		ui.Text(func() string { return "共 " + formatInt(a.summarySig.Get().Total) + " 件器件" }).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.SingleLine(true))
		ui.Show(func() bool { _ = a.pdfVerSig.Get(); return a.pdfScanner.Count() > 0 }, func() {
			ui.Text(func() string {
				_ = a.pdfVerSig.Get()
				return fmt.Sprintf("手册库 %s 份", formatInt(a.pdfScanner.Count()))
			}).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.SingleLine(true))
		})
		ui.Show(func() bool { _ = a.filterVerSig.Get(); return a.filterActive() }, func() {
			ui.Text(func() string { return fmt.Sprintf("当前筛选显示 %s 件", formatInt(len(a.resultsSig.Get()))) }).Style(s.FontSize(10.5), s.TextColor(cAccent), s.SingleLine(true))
		})
		ui.Spacer()
		ui.Text("Ctrl+F 搜索 · 双击行修改").Selectable().Style(stMeta)
	}, s.Height(28), s.Padding(0, 20), s.Gap(10), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(cBorderSubtle), s.Background(cStatusBarBg))
}

// Dialogs.
func (a *app) formDialog(panel ui.Element) {
	panel.Selectable().Style(stModalCard, s.Width(660))
	d := a.draft
	fBHS, fCat, fCN, fEN := ui.NewSignal(d.BHSNo), ui.NewSignal(d.Category), ui.NewSignal(d.DescriptionCN), ui.NewSignal(d.DescriptionEN)
	fSpec, fMfr, fOrd, fUnit := ui.NewSignal(d.Spec), ui.NewSignal(d.Manufacturer), ui.NewSignal(d.OrderNo), ui.NewSignal(d.Unit)
	fDispo, fCert, fMach, fStatus, fRem := ui.NewSignal(d.Dispo), ui.NewSignal(d.Cert), ui.NewSignal(d.Machine), ui.NewSignal(statusLabel(d.Status)), ui.NewSignal(d.Remark)
	errSig := ui.NewSignal("")
	closeForm := func() { a.formOpen = false; a.formOpenSig.Set(false) }

	title := "新增器件"
	if a.editing {
		title = "修改器件"
	}
	modalHeader(func() string { return title }, "填写参数并保存到本地器件库。", closeForm)
	ui.Divider().Style(s.Background(cBorderSubtle))
	ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(14), s.GapY(7)).Children(func() {
		ui.Field("零件号 *", func() { ui.TextInput(fBHS).AutoFocus() }).Style(s.Grow(1))
		for _, pair := range []struct {
			lbl string
			sig *ui.Signal[string]
		}{
			{"类别 *", fCat}, {"中文名称", fCN}, {"英文名称", fEN}, {"型号 / 规格", fSpec}, {"品牌 / 供应商", fMfr},
			{"订货号", fOrd}, {"单位", fUnit}, {"属性 / Dispo", fDispo}, {"认证", fCert}, {"机型 / 功能", fMach},
		} {
			p := pair
			ui.Field(p.lbl, func() { ui.TextInput(p.sig) }).Style(s.Grow(1))
		}
		ui.Field("状态", func() { ui.Select(fStatus, []string{"有效", "停用", "历史"}) }).Style(s.Grow(1))
		ui.Field("备注", func() { ui.TextArea(fRem).Style(s.Height(56)) }).Style(s.ColumnSpan(2))
	})
	ui.Show(func() bool { return a.duplicateDraftCount(fBHS.Get()) > 0 }, func() {
		ui.Text(func() string {
			return fmt.Sprintf("另有 %d 条相同零件号的记录；保存后它们都会保留。", a.duplicateDraftCount(fBHS.Get()))
		}).Style(s.FontSize(10.5), s.TextColor(cWarningText))
	})
	ui.Show(func() bool { return errSig.Get() != "" }, func() { ui.Text(errSig).Style(stErrBox) })
	hrow(func() {
		btn("取消", closeForm, 30)
		pbtn("保存", func() {
			p := d
			p.BHSNo, p.Category, p.DescriptionCN, p.DescriptionEN = fBHS.Peek(), fCat.Peek(), fCN.Peek(), fEN.Peek()
			p.Spec, p.Manufacturer, p.OrderNo, p.Unit = fSpec.Peek(), fMfr.Peek(), fOrd.Peek(), fUnit.Peek()
			p.Dispo, p.Cert, p.Machine, p.Status, p.Remark = fDispo.Peek(), fCert.Peek(), fMach.Peek(), statusValue(fStatus.Peek()), fRem.Peek()
			if msg := a.savePartDraft(p); msg != "" {
				errSig.Set(msg)
			}
		}, 30)
	}, s.Justify(s.End), s.Gap(8), s.Margin(8, 0, 0, 0))
}

func (a *app) settingsDialog(panel ui.Element) {
	panel.Style(stModalCard, s.Width(700), s.Height(s.Percent(86)))
	tabSig := ui.NewSignal(0)
	dsSig, mlSig, exSig := ui.NewSignal(strings.Join(a.cfg.DatasheetPaths, "\n")), ui.NewSignal(strings.Join(a.cfg.MasterlistPaths, "\n")), ui.NewSignal(strings.Join(a.cfg.ExcludedWorkbooks, "\n"))
	epSig, sapSig, imgSig := ui.NewSignal(a.cfg.EplanExcelPath), ui.NewSignal(a.cfg.SAPExcelPath), ui.NewSignal(a.cfg.EplanImageDir)
	errSig, readerSig := ui.NewSignal(""), ui.NewSignal(a.cfg.PDFReaderPath)
	closeSet := func() { a.datasheetModalOpen = false; a.settingsOpenSig.Set(false) }

	modalHeader(func() string { return "设置" }, "手册、原表、EPLAN/SAP 增强数据源及常规设置。", closeSet)
	ui.Divider().Style(s.Background(cBorderSubtle))
	ui.Tabs(tabSig, "数据手册目录", "原表与增强库", "常规")
	ui.ScrollView().Selectable().Style(s.Grow(1), s.Padding(0, 2, 2, 2)).Children(func() {
		ui.TabPanels(tabSig,
			func() { a.settingsDatasheetTab(dsSig) },
			func() { a.settingsExcelTab(mlSig, exSig, epSig, sapSig, imgSig) },
			func() { a.settingsGeneralTab(readerSig) },
		)
	})
	ui.Show(func() bool { return errSig.Get() != "" }, func() { ui.Text(errSig).Style(stErrBox) })
	hrow(func() {
		ui.Show(func() bool { return tabSig.Get() == 0 }, func() { btn("同步手册文件列表", a.syncFileListAsync, 30) })
		ui.Show(func() bool { return tabSig.Get() != 2 }, func() {
			pbtn("保存路径设置", func() {
				enrChanged := a.saveEnrichmentSettings(epSig.Peek(), sapSig.Peek(), imgSig.Peek())
				if msg := a.savePathsSettings(dsSig.Peek(), mlSig.Peek(), exSig.Peek(), readerSig.Peek()); msg != "" {
					errSig.Set(msg)
					return
				}
				if enrChanged && (a.cfg.EplanExcelPath != "" || a.cfg.SAPExcelPath != "") {
					a.toast("已保存 EPLAN/SAP 路径，点击「同步原表」即可导入增强数据")
				}
			}, 30)
		})
		btn("关闭", closeSet, 30)
	}, s.Justify(s.End), s.Gap(8), s.Margin(6, 0, 0, 0))
}

func (a *app) settingsDatasheetTab(dsSig *ui.Signal[string]) {
	vcol(func() {
		ui.Field("手册根目录（每行一条，含子文件夹）", func() { ui.TextArea(dsSig).Style(s.Height(90)) })
		ui.Text(`可填写本地文件夹、映射网络盘（Z:\手册）或 UNC 路径（\\server\share\pdf）。网络盘不可达时沿用上次索引。`).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Wrap(true))
		ui.Dynamic(func() {
			_ = a.pdfVerSig.Get()
			hrow(func() {
				ui.Text("扫描状态").Style(stSecLabel)
				ui.Spacer()
				if a.pdfScanner.Scanning() {
					ui.Text("正在扫描…").Style(s.FontSize(10), s.TextColor(cAccent))
				}
			}, s.Align(s.Center))
			ui.Column().Dividers(stDiv).Children(func() {
				statuses := a.pdfScanner.Status()
				if len(statuses) == 0 {
					ui.Text("暂无已配置路径").Style(s.FontSize(11), s.TextColor(cTextMuted), s.Padding(8, 10))
				}
				for _, st := range statuses {
					dot, desc := cDanger, fmt.Sprintf("%s · 目录或网络盘不可用", st.ResolvedPath)
					if st.Exists {
						dot, desc = cSuccess, fmt.Sprintf("%s · 含子文件夹 %s 份 PDF", st.ResolvedPath, formatInt(st.Count))
					}
					hrow(func() {
						ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(dot), s.Margin(4, 0, 0, 0))
						vcol(func() {
							ui.Text(st.ConfiguredPath).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(cText), s.SingleLine(true))
							ui.Text(desc).Style(stMeta)
							if st.Error != "" {
								ui.Text(st.Error).Style(s.FontSize(10), s.TextColor(cWarningText), s.Wrap(true))
							}
						}, s.Grow(1), s.Gap(2))
					}, s.Align(s.Start), s.Gap(9), s.Padding(7, 2))
				}
			})
			hrow(func() {
				ui.Textf("共索引 %s 份 PDF", formatInt(a.pdfScanner.Count())).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(cText))
				ui.Spacer()
				if a.pdfScanner.FromCache() {
					ui.Text("来自本地缓存").Style(stMeta)
				}
				if at := a.pdfScanner.ScannedAt(); !at.IsZero() {
					ui.Text(at.Format("2006.01.02 15:04")).Style(stMeta)
				}
			}, s.Align(s.Center), s.Gap(8))
		})
	}, s.Gap(12))
}

func (a *app) settingsExcelTab(mlSig, exSig, epSig, sapSig, imgSig *ui.Signal[string]) {
	fileStatusRow := func(label string, sig *ui.Signal[string], isDir bool) {
		ui.Dynamic(func() {
			raw := cleanPathEntry(sig.Get())
			if raw == "" {
				return
			}
			resolved := resolveConfiguredFile(a.exeDir, raw)
			ok := fileExists(resolved)
			if isDir {
				fi, err := os.Stat(resolved)
				ok = err == nil && fi.IsDir()
			}
			dot, desc := cDanger, label+"：路径不存在 ("+resolved+")"
			if ok {
				dot, desc = cSuccess, label+"：已找到 ("+resolved+")"
			}
			hrow(func() {
				ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(dot), s.NoShrink(true))
				ui.Text(desc).Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.SingleLine(true))
			}, s.Align(s.Center), s.Gap(6))
		})
	}
	vcol(func() {
		ui.Field("原表目录（每行一条）", func() { ui.TextArea(mlSig).Style(s.Height(78)) })
		ui.Field("排除的原表（每行一个文件名或完整路径，也可填目录排除其下全部原表）", func() { ui.TextArea(exSig).Style(s.Height(62)) })
		ui.Text("排除项立即从左侧列表隐藏，不参与导入，同步时也会清理已导入的对应记录。").Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Wrap(true))

		ui.Divider().Style(s.Background(cBorderSubtle))
		ui.Text("EPLAN / SAP 增强数据源（按零件号自动关联补全价格、备件、尺寸、宏、SAP 状态与替代料）").Style(stSecLabel)
		ui.Field("EPLAN 部件库导出表 (.xlsx 完整路径)", func() {
			ui.TextInput(epSig).Placeholder(`例如 D:\Download\1218\1217EPALNSQLrw_Tpye_ALL_complete.xlsx`).Label("EPLAN 部件库导出表")
		})
		fileStatusRow("EPLAN 表", epSig, false)
		ui.Field("SAP 物料主数据表 (.xlsx 完整路径)", func() {
			ui.TextInput(sapSig).Placeholder(`例如 D:\Download\1218\SAP.xlsx`).Label("SAP 物料主数据表")
		})
		fileStatusRow("SAP 表", sapSig, false)
		ui.Field("EPLAN 图片目录 ($(MD_IMG) 根目录，可选)", func() {
			ui.TextInput(imgSig).Placeholder(`可选，用于打开 EPLAN 器件实物图片`).Label("EPLAN 图片目录")
		})
		fileStatusRow("图片目录", imgSig, true)

		ui.Divider().Style(s.Background(cBorderSubtle))
		ui.Text("当前原表路径检测与 Excel 文件数:").Style(s.FontSize(10.5), s.FontWeight(700), s.TextColor(cTextFaint))
		ui.Dynamic(func() {
			statuses := checkExcelDirStatuses(a.exeDir, strings.Split(mlSig.Get(), "\n"))
			ui.Column().Dividers(stDiv).Style(stBorder(1, cBorder), s.Radius(6), s.Background(cSurface)).Children(func() {
				if len(statuses) == 0 {
					ui.Text("暂无已配置路径").Style(s.FontSize(11), s.TextColor(cTextMuted), s.Padding(8, 10))
				}
				for _, st := range statuses {
					dot, desc := cDanger, fmt.Sprintf("-> %s (目录不存在)", st.ResolvedPath)
					if st.Exists {
						dot, desc = cSuccess, fmt.Sprintf("-> %s (已检索到 %d 份 Excel 表格)", st.ResolvedPath, st.FileCount)
					}
					hrow(func() {
						ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(dot))
						vcol(func() {
							ui.Text(st.ConfiguredPath).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(cText), s.SingleLine(true))
							ui.Text(desc).Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.SingleLine(true))
						}, s.Grow(1), s.Gap(1))
					}, s.Align(s.Center), s.Gap(8), s.Padding(6, 10))
				}
			})
		})
	}, s.Gap(12))
}

func (a *app) settingsGeneralTab(readerSig *ui.Signal[string]) {
	traySig, closeTraySig := ui.NewSignal(a.cfg.TrayEnabled), ui.NewSignal(a.cfg.CloseToTray)
	pwdOnSig, pwdSig := ui.NewSignal(a.cfg.OpenExcelPassword), ui.NewSignal(a.cfg.ExcelPassword)
	autoSyncSig, roSig, ageSig := ui.NewSignal(float64(a.cfg.AutoSyncMinutes)), ui.NewSignal(a.cfg.ReadOnlyPDF), ui.NewSignal(float64(a.cfg.PDFIndexMaxAgeMinutes))

	sRow := func(title, desc string, ctrl func()) {
		hrow(func() {
			vcol(func() { ui.Text(title).Style(stSetTitle); ui.Text(desc).Style(stSetDesc) }, s.Grow(1), s.Gap(2))
			ctrl()
		}, s.Align(s.Center), s.Gap(10), s.Padding(9, 2))
	}
	sSwitch := func(title, desc string, sig *ui.Signal[bool], onChange func()) {
		sRow(title, desc, func() { ui.Switch(sig, "").Label(title).OnChange(onChange) })
	}
	vcol(func() {
		ui.Text("外观与界面").Style(stSecLabel)
		ui.Column().Dividers(stDiv).Children(func() {
			sRow("外观", "跟随系统时随 Windows 的浅色/深色设置变化，也可以固定为浅色或深色。", func() {
				ui.Segmented(a.themeModeSig, "跟随系统", "浅色", "深色").Label("外观").OnChange(func() {
					a.cfg.Theme = []string{"auto", "light", "dark"}[a.themeModeSig.Peek()]
					a.applyTheme()
					_ = saveConfig(a.exeDir, a.cfg)
				})
			})
			hrow(func() {
				vcol(func() {
					ui.Text("文字大小").Style(stSetTitle)
					ui.Text(func() string {
						return fmt.Sprintf("当前 %d%%；拖动滑块或点 − / + 调整，新的字号立即生效。", int(clampFontScale(a.fontScaleSig.Get())*100))
					}).Style(stSetDesc)
				}, s.Grow(1), s.Gap(2))
				hrow(func() {
					ui.Button("−").OnClick(func() { a.setFontScale(a.cfg.FontScale - 0.05) }).Style(s.Height(26), s.Width(28))
					ui.Slider(a.fontScaleSig, 0.8, 1.5).Label("文字大小").OnChange(func() { a.setFontScale(a.fontScaleSig.Peek()) }).Style(s.Grow(1))
					ui.Button("+").OnClick(func() { a.setFontScale(a.cfg.FontScale + 0.05) }).Style(s.Height(26), s.Width(28))
				}, s.Width(200), s.NoShrink(true), s.Gap(6), s.Align(s.Center))
			}, s.Align(s.Center), s.Gap(10), s.Padding(9, 2))
			sSwitch("详情栏常驻", "没有选中器件时也保留右侧详情栏，列表宽度保持不变。", a.detailPinnedSig, func() {
				on := a.detailPinnedSig.Peek()
				a.cfg.DetailPinned, a.inspectorOpen = on, on
				a.inspectorSig.Set(on)
				_ = saveConfig(a.exeDir, a.cfg)
			})
		})

		ui.Text("状态栏").Style(stSecLabel, s.Margin(6, 0, 0, 0))
		ui.Column().Dividers(stDiv).Children(func() {
			sSwitch("常驻状态栏", "在 Windows 通知区域显示程序图标，并可从那里唤起窗口。", traySig, func() {
				a.cfg.TrayEnabled = traySig.Peek()
				if !a.cfg.TrayEnabled {
					a.cfg.CloseToTray = false
					closeTraySig.Set(false)
					if a.win != nil {
						a.win.SetSkipTaskbar(false)
					}
				}
				_ = saveConfig(a.exeDir, a.cfg)
				a.applyTraySetting()
			})
			sRow("关闭窗口时隐藏到状态栏", "关闭窗口不退出程序，改从状态栏图标恢复；退出请用图标菜单的“退出”。", func() {
				ui.Switch(closeTraySig, "").Label("关闭窗口时隐藏到状态栏").Disabled(func() bool { return !traySig.Get() }).OnChange(func() {
					a.cfg.CloseToTray = closeTraySig.Peek()
					a.trayStatusSig.Set(a.trayStatusLine())
					_ = saveConfig(a.exeDir, a.cfg)
				})
			})
			ui.Text(a.trayStatusSig).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.Padding(4, 2, 9, 2), s.SingleLine(true))
		})

		ui.Text("原始表格").Style(stSecLabel, s.Margin(6, 0, 0, 0))
		ui.Column().Dividers(stDiv).Children(func() {
			sSwitch("使用密码打开原表", "原表设置了打开/编辑密码时，用已保存的密码通过 Excel 直接打开原表源文件，不再弹密码框。", pwdOnSig, func() {
				a.cfg.OpenExcelPassword = pwdOnSig.Peek()
				_ = saveConfig(a.exeDir, a.cfg)
			})
			hrow(func() {
				ui.TextInput(pwdSig).Password(true).Placeholder("原表的编辑密码").Label("原表编辑密码").Style(s.Grow(1))
				btn("保存", func() {
					a.cfg.ExcelPassword = strings.TrimSpace(pwdSig.Peek())
					_ = saveConfig(a.exeDir, a.cfg)
					a.toast("已保存原表密码")
				}, 28)
			}, s.Gap(8), s.Padding(4, 2, 9, 2))
			hrow(func() {
				vcol(func() {
					ui.Text("自动同步原表").Style(stSetTitle)
					ui.Text(func() string {
						return fmt.Sprintf("每 %d 分钟把原表的最新版本下载到本地副本并导入；0 表示只在手动同步时进行。", int(autoSyncSig.Get()))
					}).Style(stSetDesc)
				}, s.Grow(1), s.Gap(2))
				ui.NumberInput(autoSyncSig, 0, 1440, 15).Label("自动同步间隔（分钟）").OnChange(func() {
					a.cfg.AutoSyncMinutes = int(autoSyncSig.Peek())
					_ = saveConfig(a.exeDir, a.cfg)
					a.restartAutoSync()
				}).Style(s.Width(140), s.NoShrink(true))
			}, s.Align(s.Center), s.Gap(10), s.Padding(9, 2))
			hrow(func() {
				ui.Text("本地副本目录：" + localWorkbookDir(a.exeDir)).Selectable().Style(stMeta)
				ui.Spacer()
				btn("打开副本目录", func() { _ = shellOpenPath(localWorkbookDir(a.exeDir)) }, 26)
			}, s.Align(s.Center), s.Gap(8), s.Padding(4, 2, 9, 2))
		})

		ui.Text("数据手册").Style(stSecLabel, s.Margin(6, 0, 0, 0))
		ui.Column().Dividers(stDiv).Children(func() {
			sSwitch("以只读方式打开 PDF", "打开数据手册时使用只读副本，避免误编辑或占用网络盘上的原文件。", roSig, func() {
				a.cfg.ReadOnlyPDF = roSig.Peek()
				_ = saveConfig(a.exeDir, a.cfg)
			})
			hrow(func() {
				ui.TextInput(readerSig).Placeholder(`C:\Program Files\SumatraPDF\SumatraPDF.exe`).Label("PDF 阅读器路径").Style(s.Grow(1))
				btn("浏览...", func() {
					if a.win == nil {
						return
					}
					if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择 PDF 阅读器", Filters: []mygo.FileFilter{{Name: "程序 (*.exe)", Extensions: []string{"exe"}}}}); err == nil && len(paths) > 0 {
						a.cfg.PDFReaderPath = paths[0]
						readerSig.Set(paths[0])
						_ = saveConfig(a.exeDir, a.cfg)
					}
				}, 28)
			}, s.Gap(8), s.Padding(4, 2, 9, 2))
			hrow(func() {
				vcol(func() {
					ui.Text("索引过期时间").Style(stSetTitle)
					ui.Text(func() string {
						return fmt.Sprintf("当前 %d 分钟；索引保存在 data\\pdf-index.json，下次启动秒开。", int(ageSig.Get()))
					}).Style(stSetDesc)
				}, s.Grow(1), s.Gap(2))
				ui.NumberInput(ageSig, 0, 1440, 5).Label("索引过期时间（分钟）").OnChange(func() { a.cfg.PDFIndexMaxAgeMinutes = int(ageSig.Peek()); _ = saveConfig(a.exeDir, a.cfg) }).Style(s.Width(140), s.NoShrink(true))
			}, s.Align(s.Center), s.Gap(10), s.Padding(9, 2))
			hrow(func() {
				ui.Text(func() string { _ = a.pdfVerSig.Get(); return a.fileLibraryMeta() }).Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.SingleLine(true))
				ui.Spacer()
				btn("重建索引", func() { a.scanDatasheetsAsync(true) }, 26)
				btn("手册文件列表", a.openFileList, 26)
			}, s.Align(s.Center), s.Gap(8), s.Padding(4, 2, 9, 2))
		})
	}, s.Gap(10))
}

func (a *app) syncDialog(panel ui.Element) {
	panel.Selectable().Style(stModalCard, s.Width(580))
	closeSync := func() { a.syncModalOpen = false; a.syncOpenSig.Set(false) }
	modalHeader(func() string {
		if a.syncDryRunSig.Get() {
			return "预览同步结果"
		}
		return "同步原表"
	}, "只读取原表，增量更新器件库；手工维护的记录不会被覆盖。", closeSync)
	ui.Divider().Style(s.Background(cBorder))

	ui.Dynamic(func() {
		if a.syncRunningSig.Get() {
			vcol(func() {
				ui.Spinner()
				ui.Text("正在读取原表并比对器件库").Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(cText))
				ui.Text("识别每个工作表的表头与零件号").Style(s.FontSize(11), s.TextColor(cTextMuted))
			}, stCenter, s.Gap(10), s.Padding(30))
			return
		}
		if errMsg := a.syncErrSig.Get(); errMsg != "" {
			vcol(func() {
				ui.Text("同步过程中出现错误").Style(s.FontSize(13), s.FontWeight(700), s.TextColor(cDangerText))
				ui.Text(errMsg).Style(s.FontSize(11.5), s.TextColor(cText), s.Wrap(true))
			}, s.Padding(12), s.Gap(6), s.Radius(6), s.Background(cDangerBg), stBorder(1, cDangerBorder))
			return
		}
		if res := a.syncResultSig.Get(); res != nil {
			vcol(func() {
				hrow(func() {
					if ic := icon("circle-check"); ic != nil {
						ui.Icon(ic).Style(s.FontSize(16), s.TextColor(cSuccess))
					}
					ui.Text(res.SummaryMessage).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(cText), s.Wrap(true))
				}, s.Padding(10, 14), s.Gap(6), s.Radius(7), s.Background(cSurface), stBorder(1, cBorderSubtle), s.Align(s.Center))
				ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.GapX(10), s.GapY(8)).Children(func() {
					for _, st := range [][2]string{
						{"扫描表格", fmt.Sprintf("%d 份", res.FilesScanned)}, {"扫描工作表", fmt.Sprintf("%d 个", res.SheetsScanned)},
						{"新增器件", fmt.Sprintf("+%d", res.NewPartsAdded)}, {"更新器件", fmt.Sprintf("%d", res.UpdatedParts)},
						{"无变化", fmt.Sprintf("%d", res.UnchangedParts)}, {"手工保护", fmt.Sprintf("%d", res.ManualPreserved)},
					} {
						vcol(func() {
							ui.Text(st[0]).Style(s.FontSize(10.5), s.TextColor(cTextFaint), s.SingleLine(true))
							ui.Text(st[1]).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(cText), s.SingleLine(true))
						}, s.Padding(9, 12), s.Gap(3), s.Radius(7), s.Background(cSurface))
					}
				})
				if res.EnrichEplanRows > 0 || res.EnrichSAPRows > 0 {
					hrow(func() {
						ui.Textf("EPLAN/SAP 增强库已更新：EPLAN %s 条 · SAP %s 条 · 合并覆盖 %s 件",
							formatInt(res.EnrichEplanRows), formatInt(res.EnrichSAPRows), formatInt(res.EnrichMerged)).
							Style(s.FontSize(11), s.FontWeight(500), s.TextColor(cAccent), s.Wrap(true))
					}, s.Padding(7, 10), s.Radius(6), s.Background(cAccentBg))
				}
				if len(res.Errors) > 0 {
					vcol(func() {
						ui.Text("部分文件读取提示:").Style(s.FontSize(11), s.FontWeight(700), s.TextColor(cWarningText))
						for _, e := range res.Errors {
							ui.Text("· "+e).Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.Wrap(true))
						}
					}, s.Padding(8), s.Gap(3), s.Radius(6), s.Background(cWarningBg))
				}
			}, s.Gap(10))
		}
	})
	hrow(func() {
		ui.Show(func() bool { return !a.syncRunningSig.Get() }, func() {
			btn("检测同步 (预览)", func() { a.triggerSync(true) }, 30)
			pbtn("立即执行同步", func() { a.triggerSync(false) }, 30)
		})
		btn("关闭", closeSync, 30)
	}, s.Justify(s.End), s.Gap(8), s.Margin(6, 0, 0, 0))
}

func (a *app) fileListDialog(panel ui.Element) {
	panel.Style(stModalCard, s.Width(900), s.MaxHeight(s.Percent(88)), s.Gap(12))
	qSig, onlySig, selSig := ui.NewSignal(a.fileListQuery), ui.NewSignal(a.fileListOnlyPart), ui.NewSignal("")
	hrow(func() {
		vcol(func() {
			ui.Text("数据手册文件列表").Style(stTitle)
			ui.Text(func() string { _ = a.pdfVerSig.Get(); return a.fileLibraryMeta() }).Style(stSub, s.SingleLine(true))
		}, s.Gap(2), s.Grow(1))
		iconBtn("x", "关闭", func() { a.fileListOpenSig.Set(false) })
	}, s.Align(s.Center))
	ui.Divider().Style(s.Background(cBorderSubtle))
	hrow(func() {
		ui.SearchField(qSig).Placeholder("按文件名、零件号或目录搜索").Label("搜索手册文件").OnChange(func() { a.fileListQuery = qSig.Peek(); a.refreshFileListDisplay() }).Style(s.Grow(1))
		ui.Checkbox(onlySig, "仅当前器件").OnChange(func() { a.fileListOnlyPart = onlySig.Peek(); a.refreshFileListDisplay() })
		ui.PrimaryButton("同步文件列表").Disabled(func() bool { _ = a.pdfVerSig.Get(); return a.fileListSyncingSig.Get() || a.pdfScanner.Scanning() }).OnClick(a.syncFileListAsync).Style(s.Height(30))
		ui.Button("重建索引").Disabled(func() bool { _ = a.pdfVerSig.Get(); return a.pdfScanner.Scanning() }).OnClick(func() { a.scanDatasheetsAsync(true) }).Style(s.Height(30))
	}, s.Gap(8), s.Align(s.Center))
	ui.Show(func() bool { return a.fileListStatusSig.Get() != "" }, func() {
		ui.Text(a.fileListStatusSig).Style(s.FontSize(10.5), s.Padding(5, 9), s.Radius(4), s.Wrap(true),
			s.TextColor(func() s.Color {
				if strings.Contains(a.fileListStatusSig.Get(), "失败") {
					return cDangerText
				}
				return cTextFaint
			}),
			s.Background(func() s.Color {
				if strings.Contains(a.fileListStatusSig.Get(), "失败") {
					return cDangerBg
				}
				return cSurface
			}))
	})
	hrow(func() {
		ui.Text("文件名").Style(stColHdr, s.Grow(1))
		ui.Text("大小").Style(stColHdr, s.Width(74))
		ui.Text("修改时间").Style(stColHdr, s.Width(126))
		ui.Text("操作").Style(stColHdr, s.Width(96))
	}, s.Height(30), s.Padding(0, 12), s.Gap(10), s.Align(s.Center), s.Background(cMainBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(cBorder))
	ui.Show(func() bool { return len(a.fileListRowsSig.Get()) == 0 }, func() {
		emptyState("search", "没有匹配的手册文件", "检查手册根目录设置，或点击“重建索引”重新扫描本地与网络共享目录。")
	}, func() {
		ui.List(a.fileListRowsSig, func(r fileRow) string {
			if r.header {
				return "h:" + r.dir
			}
			return "f:" + r.file.FullPath
		}, a.fileListRowView).Select(selSig).Header(func(r fileRow) bool { return r.header }).
			RowLabel(func(r fileRow) string {
				if r.header {
					return r.dir
				}
				return r.file.Name
			}).OnActivate(func(r fileRow) {
			if !r.header {
				a.openPDFInDefault(r.file.FullPath)
			}
		}).RowWidth(812).Label("数据手册文件列表").Style(s.Grow(1), s.MinHeight(320))
	})
	hrow(func() {
		ui.Text(func() string {
			return fmt.Sprintf("共 %s 份文件 · %d 个文件夹", formatInt(a.fileListCountSig.Get()), a.fileListDirCntSig.Get())
		}).Style(s.FontSize(10.5), s.TextColor(cTextFaint))
		ui.Spacer()
		ui.Text("按文件大小去重的相同手册仅显示一份；此列表包含全部物理文件。").Style(stMeta)
	}, s.Align(s.Center), s.Gap(8))
}

func (a *app) fileListRowView(r fileRow, row ui.ListRow) {
	if r.header {
		hrow(func() {
			if ic := icon("folder-open"); ic != nil {
				ui.Icon(ic).Style(s.FontSize(12), s.TextColor(cTextFaint))
			}
			ui.Text(r.dir).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(cTextFaint), s.Grow(1), s.SingleLine(true))
			ui.Textf("%d 份", r.count).Style(stMeta)
		}, s.Height(30), s.Padding(0, 12), s.Gap(7), s.Align(s.Center), s.Background(cSurface), s.BorderWidth(1, 0, 1, 0), s.BorderColor(cBorderSubtle))
		return
	}
	f := r.file
	hrow(func() {
		vcol(func() {
			ui.Text(f.Name).Style(s.FontSize(11.5), s.TextColor(cText), s.SingleLine(true))
			ui.Text(f.Dir).Style(stMeta)
		}, s.Grow(1), s.MinWidth(0), s.Gap(1), s.Justify(s.Center))
		ui.Text(formatFileSize(f.Size)).Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.Width(74), s.SingleLine(true))
		ui.Text(formatModTime(f.ModTime)).Style(s.FontSize(10.5), s.TextColor(cTextMuted), s.Width(126), s.SingleLine(true))
		hrow(func() {
			accentLink("打开", func() { a.openPDFInDefault(f.FullPath) })
			accentLink("定位", func() { revealPDF(f.FullPath) })
		}, s.Width(96), s.Gap(10), s.Align(s.Center))
	}, s.Height(36), s.Padding(0, 12), s.Gap(10), s.Align(s.Center), s.Background(func() s.Color {
		if row.Selected() {
			return cRowSelected
		}
		if row.Index()%2 == 0 {
			return cRowOdd
		}
		return cRowEven
	}), s.Hover(s.Background(cRowHover)))
}

func (a *app) copyText(val string) {
	if a.uiCtx != nil {
		a.uiCtx.WriteClipboard(val)
		a.uiCtx.Toast("已复制：" + val)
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
