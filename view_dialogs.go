package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) formDialog(panel ui.Element) {
	panel.Selectable().Style(a.modalAttr(), stDialogAnim, s.Width(640))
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
	modalHeader(func() string { return title }, closeForm)
	ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))
	ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(14), s.GapY(7)).Children(func() {
		ui.Field("零件号 *", func() { ui.TextInput(fBHS).AutoFocus() }).Style(s.Grow(1))
		for _, pair := range []struct {
			lbl string
			sig *ui.Signal[string]
		}{
			{"类别 *", fCat}, {"中文名称", fCN}, {"英文名称", fEN}, {"型号 / 规格", fSpec}, {"品牌", fMfr},
			{"订货号", fOrd}, {"单位", fUnit}, {"属性", fDispo}, {"认证", fCert}, {"机型", fMach},
		} {
			p := pair
			ui.Field(p.lbl, func() { ui.TextInput(p.sig) }).Style(s.Grow(1))
		}
		ui.Field("状态", func() { ui.Select(fStatus, []string{"有效", "停用", "历史"}) }).Style(s.Grow(1))
		ui.Field("备注", func() { ui.TextArea(fRem).Style(s.Height(56)) }).Style(s.ColumnSpan(2))
	})
	ui.Show(func() bool { return a.duplicateDraftCount(fBHS.Get()) > 0 }, func() {
		ui.Text(func() string {
			return fmt.Sprintf("另有 %d 条相同零件号记录", a.duplicateDraftCount(fBHS.Get()))
		}).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().WarningText }))
	})
	ui.Show(func() bool { return errSig.Get() != "" }, func() {
		ui.Text(errSig).Style(s.FontSize(11), s.TextColor(func() s.Color { return a.tk().DangerText }), s.Padding(6, 10), s.Radius(7), s.Background(func() s.Color { return a.tk().DangerBg }))
	})
	hrow(func() {
		a.secondaryBtn("取消", closeForm, 30)
		a.primaryBtn("保存", func() {
			p := d
			p.BHSNo, p.Category, p.DescriptionCN, p.DescriptionEN = fBHS.Peek(), fCat.Peek(), fCN.Peek(), fEN.Peek()
			p.Spec, p.Manufacturer, p.OrderNo, p.Unit = fSpec.Peek(), fMfr.Peek(), fOrd.Peek(), fUnit.Peek()
			p.Dispo, p.Cert, p.Machine, p.Status, p.Remark = fDispo.Peek(), fCert.Peek(), fMach.Peek(), statusValue(fStatus.Peek()), fRem.Peek()
			if msg := a.savePartDraft(p); msg != "" {
				errSig.Set(msg)
			}
		}, 30)
	}, s.Justify(s.End), s.Gap(8), s.Margin(6, 0, 0, 0))
}

func (a *app) settingsDialog(panel ui.Element) {
	panel.Style(a.modalAttr(), stDialogAnim, s.Width(720), s.Height(s.Percent(86)))
	tabSig := ui.NewSignal(0)
	dsSig, mlSig, exSig := ui.NewSignal(strings.Join(a.cfg.DatasheetPaths, "\n")), ui.NewSignal(strings.Join(a.cfg.MasterlistPaths, "\n")), ui.NewSignal(strings.Join(a.cfg.ExcludedWorkbooks, "\n"))
	epSig, sapSig := ui.NewSignal(a.cfg.EplanExcelPath), ui.NewSignal(a.cfg.SAPExcelPath)
	errSig, readerSig := ui.NewSignal(""), ui.NewSignal(a.cfg.PDFReaderPath)
	closeSet := func() { a.datasheetModalOpen = false; a.settingsOpenSig.Set(false) }

	hrow(func() {
		ui.Text("设置").Style(stTitle)
		ui.Spacer()
		a.segPill(tabSig, []string{"外观与常规", "原表与增强库", "数据手册"}, nil)
		ui.Spacer()
		iconBtn("x", "关闭", closeSet)
	}, s.Align(s.Center), s.Gap(10))
	ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))

	ui.ScrollView().Selectable().Style(s.Grow(1), s.Padding(4, 2, 4, 2)).Children(func() {
		ui.TabPanels(tabSig,
			func() { a.settingsGeneralTab(readerSig) },
			func() { a.settingsExcelTab(mlSig, exSig, epSig, sapSig) },
			func() { a.settingsDatasheetTab(dsSig) },
		)
	})
	ui.Show(func() bool { return errSig.Get() != "" }, func() {
		ui.Text(errSig).Style(s.FontSize(11), s.TextColor(func() s.Color { return a.tk().DangerText }), s.Padding(6, 10), s.Radius(7), s.Background(func() s.Color { return a.tk().DangerBg }))
	})
	hrow(func() {
		ui.Show(func() bool { return tabSig.Get() == 2 }, func() { a.secondaryBtn("同步手册列表", a.syncFileListAsync, 30) })
		ui.Show(func() bool { return tabSig.Get() != 0 }, func() {
			a.primaryBtn("保存路径", func() {
				enrChanged := a.saveEnrichmentSettings(epSig.Peek(), sapSig.Peek(), "")
				if msg := a.savePathsSettings(dsSig.Peek(), mlSig.Peek(), exSig.Peek(), readerSig.Peek()); msg != "" {
					errSig.Set(msg)
					return
				}
				if enrChanged && (a.cfg.EplanExcelPath != "" || a.cfg.SAPExcelPath != "") {
					a.toast("已保存 EPLAN/SAP 路径")
				}
			}, 30)
		})
		a.secondaryBtn("关闭", closeSet, 30)
	}, s.Justify(s.End), s.Gap(8), s.Margin(4, 0, 0, 0))
}

func (a *app) settingsGeneralTab(readerSig *ui.Signal[string]) {
	traySig, closeTraySig := ui.NewSignal(a.cfg.TrayEnabled), ui.NewSignal(a.cfg.CloseToTray)
	pwdOnSig, pwdSig := ui.NewSignal(a.cfg.OpenExcelPassword), ui.NewSignal(a.cfg.ExcelPassword)
	autoSyncSig, roSig, ageSig := ui.NewSignal(float64(a.cfg.AutoSyncMinutes)), ui.NewSignal(a.cfg.ReadOnlyPDF), ui.NewSignal(float64(a.cfg.PDFIndexMaxAgeMinutes))

	sRow := func(title string, ctrl func()) {
		hrow(func() {
			ui.Text(title).Style(stSetTitle, s.Grow(1))
			ctrl()
		}, s.Align(s.Center), s.Gap(10), s.Padding(10, 0))
	}
	sSwitch := func(title string, sig *ui.Signal[bool], onChange func()) {
		sRow(title, func() { ui.Switch(sig, "").Label(title).OnChange(onChange) })
	}

	vcol(func() {
		// 1. Visual Theme Gallery (Built-in + External JSON themes)
		vcol(func() {
			hrow(func() {
				ui.Text("配色主题").Style(stSecLabel)
				ui.Spacer()
				accentLink("导出 JSON 模板", func() {
					if p, err := ExportThemeTemplate(a.exeDir); err == nil {
						a.reloadExternalThemes()
						a.toast("已导出模板：" + p)
					}
				})
				accentLink("打开主题目录", func() {
					dir := themesDir(a.exeDir)
					_ = os.MkdirAll(dir, 0o755)
					_ = shellOpenPath(dir)
				})
				accentLink("刷新", a.reloadExternalThemes)
			}, s.Align(s.Center), s.Gap(10), s.Padding(0, 4))

			ui.Dynamic(func() {
				_ = a.themesVerSig.Get()
				themes := ListThemes()
				ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.GapX(8), s.GapY(8)).Children(func() {
					for _, prov := range themes {
						a.themeSwatchCard(prov)
					}
				})
			})
		}, s.Gap(7))

		// 2. Appearance & Layout Controls
		a.settingsGroup("界面与排版", func() {
			sRow("深浅模式", func() {
				a.segPill(a.themeModeSig, []string{"跟随系统", "浅色", "深色"}, func(idx int) {
					a.cfg.Theme = []string{"auto", "light", "dark"}[idx]
					a.applyTheme()
					_ = saveConfig(a.exeDir, a.cfg)
				})
			})
			sRow("界面材质", func() {
				a.segPill(a.surfaceModeSig, []string{"柔光玻璃", "纯净纸面"}, func(idx int) {
					if idx == 0 {
						a.setSurfaceStyle("frost")
					} else {
						a.setSurfaceStyle("clean")
					}
				})
			})
			sRow("列表密度", func() {
				a.segPill(a.densityModeSig, []string{"紧凑单行", "舒展双行"}, func(idx int) {
					if idx == 0 {
						a.setListDensity("compact")
					} else {
						a.setListDensity("comfort")
					}
				})
			})
			sRow("文字缩放", func() {
				hrow(func() {
					a.secondaryBtn("−", func() { a.setFontScale(a.cfg.FontScale - 0.05) }, 26).Style(s.Width(28), s.Padding(0))
					a.scaleSlider(a.fontScaleSig, 0.8, 1.5, 0.05, "文字缩放", func() {
						a.setFontScale(a.fontScaleSig.Peek())
					})
					a.secondaryBtn("+", func() { a.setFontScale(a.cfg.FontScale + 0.05) }, 26).Style(s.Width(28), s.Padding(0))
					ui.Text(func() string { return fmt.Sprintf("%d%%", int(clampFontScale(a.fontScaleSig.Get())*100)) }).Style(a.stMeta(), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Width(38), s.TextAlign(s.End))
				}, s.Width(232), s.NoShrink(true), s.Gap(8), s.Align(s.Center))
			})
			sSwitch("详情栏常驻", a.detailPinnedSig, func() {
				on := a.detailPinnedSig.Peek()
				a.cfg.DetailPinned, a.inspectorOpen = on, on
				a.inspectorSig.Set(on)
				_ = saveConfig(a.exeDir, a.cfg)
			})
			sSwitch("技术参数按逗号分行", a.splitTechSig, func() {
				a.cfg.SplitTechParams = a.splitTechSig.Peek()
				_ = saveConfig(a.exeDir, a.cfg)
			})
		})

		// 3. System Tray
		a.settingsGroup("系统托盘", func() {
			sSwitch("常驻系统托盘", traySig, func() {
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
			sRow("关闭时隐藏到托盘", func() {
				ui.Switch(closeTraySig, "").Label("关闭时隐藏到托盘").Disabled(func() bool { return !traySig.Get() }).OnChange(func() {
					a.cfg.CloseToTray = closeTraySig.Peek()
					a.trayStatusSig.Set(a.trayStatusLine())
					_ = saveConfig(a.exeDir, a.cfg)
				})
			})
		})

		// 4. Original Excel & Auto Sync
		a.settingsGroup("原始表格", func() {
			sSwitch("带密码打开源文件", pwdOnSig, func() {
				a.cfg.OpenExcelPassword = pwdOnSig.Peek()
				_ = saveConfig(a.exeDir, a.cfg)
			})
			hrow(func() {
				ui.TextInput(pwdSig).Password(true).Placeholder("原表编辑密码").Label("原表编辑密码").Style(s.Grow(1))
				a.secondaryBtn("保存密码", func() {
					a.cfg.ExcelPassword = strings.TrimSpace(pwdSig.Peek())
					_ = saveConfig(a.exeDir, a.cfg)
					a.toast("已保存密码")
				}, 28)
			}, s.Gap(8), s.Padding(8, 0))
			sRow("自动同步间隔（分钟）", func() {
				ui.NumberInput(autoSyncSig, 0, 1440, 15).Label("自动同步间隔").OnChange(func() {
					a.cfg.AutoSyncMinutes = int(autoSyncSig.Peek())
					_ = saveConfig(a.exeDir, a.cfg)
					a.restartAutoSync()
				}).Style(s.Width(130), s.NoShrink(true))
			})
		})

		// 5. PDF Datasheet
		a.settingsGroup("数据手册", func() {
			sSwitch("只读副本打开 PDF", roSig, func() {
				a.cfg.ReadOnlyPDF = roSig.Peek()
				_ = saveConfig(a.exeDir, a.cfg)
			})
			hrow(func() {
				ui.TextInput(readerSig).Placeholder("PDF 阅读器路径（留空使用系统默认）").Label("PDF 阅读器").Style(s.Grow(1))
				a.secondaryBtn("浏览", func() {
					if a.win == nil {
						return
					}
					if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择 PDF 阅读器", Filters: []mygo.FileFilter{{Name: "程序 (*.exe)", Extensions: []string{"exe"}}}}); err == nil && len(paths) > 0 {
						a.cfg.PDFReaderPath = paths[0]
						readerSig.Set(paths[0])
						_ = saveConfig(a.exeDir, a.cfg)
					}
				}, 28)
			}, s.Gap(8), s.Padding(8, 0))
			sRow("索引缓存（分钟）", func() {
				ui.NumberInput(ageSig, 0, 1440, 5).Label("索引缓存").OnChange(func() {
					a.cfg.PDFIndexMaxAgeMinutes = int(ageSig.Peek())
					_ = saveConfig(a.exeDir, a.cfg)
				}).Style(s.Width(130), s.NoShrink(true))
			})
			hrow(func() {
				ui.Text(func() string { _ = a.pdfVerSig.Get(); return a.fileLibraryMeta() }).Style(a.stMeta())
				ui.Spacer()
				a.secondaryBtn("重建索引", func() { a.scanDatasheetsAsync(true) }, 26)
			}, s.Align(s.Center), s.Gap(8), s.Padding(8, 0))
		})
	}, s.Gap(16))
}

// scaleSlider renders a custom-painted ui.SliderBase whose track and circular knob
// are mathematically centered at r.Y + r.H/2 so it aligns dead-center with sibling controls.
func (a *app) scaleSlider(sig *ui.Signal[float64], lo, hi, step float64, label string, onChange func()) ui.Element {
	sl := ui.SliderBase(sig, lo, hi, ui.SliderOptions{Step: step}).
		Label(label).
		OnChange(onChange).
		Style(s.Grow(1), s.Height(26), s.Padding(0, 7))
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		tk := a.tokensSig.Peek()
		frac := float32((sig.Peek() - lo) / max(hi-lo, 0.0001))
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		const knobR float32 = 7
		const trackH float32 = 4
		tx := r.X + knobR
		tw := max(r.W-knobR*2, 1)
		cy := r.Y + r.H/2
		kx := tx + tw*frac

		p.Fill(ui.Rect{X: tx, Y: cy - trackH/2, W: tw, H: trackH}, tk.BorderStrong, trackH/2)
		if fw := kx - tx; fw > 0 {
			p.Fill(ui.Rect{X: tx, Y: cy - trackH/2, W: fw, H: trackH}, tk.Accent, trackH/2)
		}
		knob := ui.Rect{X: kx - knobR, Y: cy - knobR, W: knobR * 2, H: knobR * 2}
		p.Shadow(knob, knobR, 0, 1.5, 5, 0, s.RGBA(0, 0, 0, 0.16))
		knobFill := s.RGB(255, 255, 255)
		if tk.Dark {
			knobFill = s.Hex("#EDF2FA")
		}
		p.Fill(knob, knobFill, knobR)
		p.Border(knob, tk.Accent.Alpha(0.35), 1, knobR)
	})
	ui.Effect(func() {
		_ = sig.Get()
		_ = a.tokensSig.Get()
		sl.Repaint()
	})
	return sl
}

func (a *app) settingsDatasheetTab(dsSig *ui.Signal[string]) {
	vcol(func() {
		ui.Field("手册根目录（每行一条）", func() { ui.TextArea(dsSig).Style(s.Height(90)) })
		ui.Dynamic(func() {
			_ = a.pdfVerSig.Get()
			a.settingsGroup("目录状态", func() {
				statuses := a.pdfScanner.Status()
				for _, st := range statuses {
					dot := a.tk().Danger
					desc := st.ResolvedPath + " · 不可用"
					if st.Exists {
						dot = a.tk().Success
						desc = fmt.Sprintf("%s · %s 份 PDF", st.ResolvedPath, formatInt(st.Count))
					}
					hrow(func() {
						ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(dot), s.Margin(4, 0, 0, 0))
						vcol(func() {
							ui.Text(st.ConfiguredPath).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true))
							ui.Text(desc).Style(a.stMeta())
						}, s.Grow(1), s.Gap(2))
					}, s.Align(s.Start), s.Gap(9), s.Padding(8, 0))
				}
			})
		})
	}, s.Gap(12))
}

func (a *app) settingsExcelTab(mlSig, exSig, epSig, sapSig *ui.Signal[string]) {
	fileStatusRow := func(label string, sig *ui.Signal[string]) {
		ui.Dynamic(func() {
			raw := cleanPathEntry(sig.Get())
			if raw == "" {
				return
			}
			resolved := resolveConfiguredFile(a.exeDir, raw)
			ok := fileExists(resolved)
			dot, desc := a.tk().Danger, label+"：未找到"
			if ok {
				dot, desc = a.tk().Success, label+"：已就绪"
			}
			hrow(func() {
				ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(dot), s.NoShrink(true))
				ui.Text(desc).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}, s.Align(s.Center), s.Gap(6))
		})
	}
	vcol(func() {
		ui.Field("原表目录（每行一条）", func() { ui.TextArea(mlSig).Style(s.Height(76)) })
		ui.Field("排除的原表（文件名或完整路径）", func() { ui.TextArea(exSig).Style(s.Height(60)) })
		ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))
		ui.Text("EPLAN / SAP 增强源").Style(stSecLabel)
		ui.Field("EPLAN 部件库导出表 (.xlsx)", func() {
			ui.TextInput(epSig).Placeholder(`D:\Download\...\EPLAN.xlsx`).Label("EPLAN 部件库导出表")
		})
		fileStatusRow("EPLAN", epSig)
		ui.Field("SAP 物料主数据表 (.xlsx)", func() {
			ui.TextInput(sapSig).Placeholder(`D:\Download\...\SAP.xlsx`).Label("SAP 物料主数据表")
		})
		fileStatusRow("SAP", sapSig)
		a.settingsGroup("EPLAN 类别中英文词典", func() {
			hrow(func() {
				ui.Text(func() string {
					_ = a.headingVerSig.Get()
					defN, custN := globalHeadingDict.Counts()
					if custN > 0 {
						return fmt.Sprintf("默认内置 %s 条 · 自定义 %s 条", formatInt(defN), formatInt(custN))
					}
					return fmt.Sprintf("默认内置 %s 条（未自定义时自动使用默认索引）", formatInt(defN))
				}).Style(a.stMeta(), s.Grow(1))
				accentLink("编辑词典", func() {
					if p, err := globalHeadingDict.EnsureUserFile(a.exeDir); err == nil {
						a.headingVerSig.Set(a.headingVerSig.Peek() + 1)
						_ = shellOpenPath(p)
					}
				})
				accentLink("刷新", func() {
					n := globalHeadingDict.LoadUserFile(a.exeDir)
					a.headingVerSig.Set(a.headingVerSig.Peek() + 1)
					a.toast(fmt.Sprintf("已加载中英文类别词典（自定义 %d 条）", n))
				})
			}, s.Align(s.Center), s.Gap(8), s.Padding(9, 0))
		})

		ui.Dynamic(func() {
			statuses := checkExcelDirStatuses(a.exeDir, strings.Split(mlSig.Get(), "\n"))
			if len(statuses) == 0 {
				return
			}
			a.settingsGroup("目录检测", func() {
				for _, st := range statuses {
					dot, desc := a.tk().Danger, st.ResolvedPath+" (不存在)"
					if st.Exists {
						dot, desc = a.tk().Success, fmt.Sprintf("%s (%d 份)", st.ResolvedPath, st.FileCount)
					}
					hrow(func() {
						ui.Box().Style(stSize(6, 6), s.Radius(3), s.Background(dot))
						vcol(func() {
							ui.Text(st.ConfiguredPath).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true))
							ui.Text(desc).Style(a.stMeta())
						}, s.Grow(1), s.Gap(1))
					}, s.Align(s.Center), s.Gap(8), s.Padding(7, 0))
				}
			})
		})
	}, s.Gap(10))
}

func (a *app) syncDialog(panel ui.Element) {
	panel.Selectable().Style(a.modalAttr(), stDialogAnim, s.Width(560))
	closeSync := func() { a.syncModalOpen = false; a.syncOpenSig.Set(false) }
	modalHeader(func() string {
		if a.syncDryRunSig.Get() {
			return "预览同步"
		}
		return "同步原表"
	}, closeSync)
	ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))

	ui.Dynamic(func() {
		if a.syncRunningSig.Get() {
			vcol(func() {
				ui.Spinner()
				ui.Text("正在同步…").Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.TextMuted))
			}, stCenter, s.Gap(10), s.Padding(28))
			return
		}
		if errMsg := a.syncErrSig.Get(); errMsg != "" {
			vcol(func() {
				ui.Text(errMsg).Style(s.FontSize(11.5), s.TextColor(func() s.Color { return a.tk().DangerText }), s.Wrap(true))
			}, s.Padding(10), s.Radius(8), s.Background(func() s.Color { return a.tk().DangerBg }))
			return
		}
		if res := a.syncResultSig.Get(); res != nil {
			vcol(func() {
				hrow(func() {
					if ic := icon("circle-check"); ic != nil {
						ui.Icon(ic).Style(s.FontSize(15), s.TextColor(s.Palette.Success))
					}
					ui.Text(res.SummaryMessage).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(s.Palette.Text), s.Wrap(true))
				}, s.Padding(9, 12), s.Gap(8), s.Radius(9), s.Background(func() s.Color { return a.tk().Subtle }), s.Align(s.Center))
				ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.GapX(8), s.GapY(8)).Children(func() {
					for _, st := range [][2]string{
						{"原表", fmt.Sprintf("%d", res.FilesScanned)}, {"工作表", fmt.Sprintf("%d", res.SheetsScanned)},
						{"新增", fmt.Sprintf("+%d", res.NewPartsAdded)}, {"更新", fmt.Sprintf("%d", res.UpdatedParts)},
						{"无变化", fmt.Sprintf("%d", res.UnchangedParts)}, {"手工保留", fmt.Sprintf("%d", res.ManualPreserved)},
					} {
						vcol(func() {
							ui.Text(st[0]).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.SingleLine(true))
							ui.Text(st[1]).Style(stMono, s.FontSize(14), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true))
						}, s.Padding(9, 12), s.Gap(2), s.Radius(9), s.Background(func() s.Color { return a.tk().Subtle }))
					}
				})
				if res.EnrichEplanRows > 0 || res.EnrichSAPRows > 0 {
					ui.Textf("EPLAN %s · SAP %s · 合并 %s",
						formatInt(res.EnrichEplanRows), formatInt(res.EnrichSAPRows), formatInt(res.EnrichMerged)).
						Style(stMono, s.FontSize(11), s.TextColor(s.Palette.Accent), s.Padding(6, 10), s.Radius(8), s.Background(func() s.Color { return a.tk().AccentSoft }))
				}
				if len(res.Errors) > 0 {
					vcol(func() {
						for _, e := range res.Errors {
							ui.Text("· "+e).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().WarningText }), s.Wrap(true))
						}
					}, s.Padding(8), s.Gap(3), s.Radius(8), s.Background(func() s.Color { return a.tk().WarningBg }))
				}
			}, s.Gap(10))
		}
	})
	hrow(func() {
		ui.Show(func() bool { return !a.syncRunningSig.Get() }, func() {
			a.secondaryBtn("预览", func() { a.triggerSync(true) }, 30)
			a.primaryBtn("执行同步", func() { a.triggerSync(false) }, 30)
		})
		a.secondaryBtn("关闭", closeSync, 30)
	}, s.Justify(s.End), s.Gap(8), s.Margin(4, 0, 0, 0))
}

func (a *app) fileListDialog(panel ui.Element) {
	panel.Style(a.modalAttr(), stDialogAnim, s.Width(860), s.MaxHeight(s.Percent(88)), s.Gap(10))
	qSig, onlySig, selSig := ui.NewSignal(a.fileListQuery), ui.NewSignal(a.fileListOnlyPart), ui.NewSignal("")
	modalHeader(func() string { return "数据手册" }, func() { a.fileListOpenSig.Set(false) })
	ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))
	hrow(func() {
		ui.SearchField(qSig).Placeholder("搜索文件名、零件号或目录…").Label("搜索手册").OnChange(func() { a.fileListQuery = qSig.Peek(); a.refreshFileListDisplay() }).Style(s.Grow(1))
		ui.Checkbox(onlySig, "仅当前器件").OnChange(func() { a.fileListOnlyPart = onlySig.Peek(); a.refreshFileListDisplay() })
		a.secondaryBtn("重建索引", func() { a.scanDatasheetsAsync(true) }, 30).Disabled(func() bool { _ = a.pdfVerSig.Get(); return a.pdfScanner.Scanning() })
	}, s.Gap(8), s.Align(s.Center))
	ui.Show(func() bool { return a.fileListStatusSig.Get() != "" }, func() {
		ui.Text(a.fileListStatusSig).Style(s.FontSize(10.5), s.Padding(5, 9), s.Radius(7), s.Wrap(true),
			s.TextColor(func() s.Color {
				if strings.Contains(a.fileListStatusSig.Get(), "失败") {
					return a.tk().DangerText
				}
				return a.tk().TextMuted
			}),
			s.Background(func() s.Color {
				if strings.Contains(a.fileListStatusSig.Get(), "失败") {
					return a.tk().DangerBg
				}
				return a.tk().Subtle
			}))
	})
	ui.Show(func() bool { return len(a.fileListRowsSig.Get()) == 0 }, func() {
		emptyState("search", "无匹配手册")
	}, func() {
		ui.List(a.fileListRowsSig, func(r fileRow) string {
			if r.header {
				return "h:" + r.dir
			}
			return "f:" + r.file.FullPath
		}, a.fileListRowView).Select(selSig).SelectionColor(s.Transparent).Header(func(r fileRow) bool { return r.header }).
			RowLabel(func(r fileRow) string {
				if r.header {
					return r.dir
				}
				return r.file.Name
			}).OnActivate(func(r fileRow) {
			if !r.header {
				a.openPDFInDefault(r.file.FullPath)
			}
		}).Label("数据手册").Style(s.Grow(1), s.MinHeight(340))
	})
}

func (a *app) fileListRowView(r fileRow, row ui.ListRow) {
	if r.header {
		hrow(func() {
			ui.Text(r.dir).Style(stMono, s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.Grow(1), s.SingleLine(true))
			ui.Textf("%d", r.count).Style(a.stMeta())
		}, s.Height(28), s.Padding(0, 12), s.Gap(8), s.Align(s.Center),
			s.Background(func() s.Color { return a.tk().Subtle }),
			s.BorderWidth(1, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }))
		return
	}
	f := r.file
	hrow(func() {
		ui.Text(f.Name).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true)).TooltipTruncated()
		ui.Text(formatFileSize(f.Size)).Style(a.stMeta(), s.Width(70), s.TextAlign(s.End))
		ui.Text(formatModTime(f.ModTime)).Style(a.stMeta(), s.Width(116), s.TextAlign(s.End))
		hrow(func() {
			accentLink("打开", func() { a.openPDFInDefault(f.FullPath) })
			accentLink("定位", func() { revealPDF(f.FullPath) })
		}, s.Width(86), s.Gap(10), s.Align(s.Center), s.Justify(s.End))
	}, s.Height(34), s.Padding(0, 12), s.Gap(10), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(func() s.Color { return a.tk().BorderSubtle }),
		s.Background(func() s.Color {
			if row.Selected() {
				return a.tk().RowSelected
			}
			return s.Transparent
		}), s.Hover(s.Background(s.Palette.SurfaceHover)))
}
