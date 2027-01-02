package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kubai087/kubai-icons/packages/mygo/line"
)

// detailPanel renders the unified right detail sidebar organized into at most 4
// clear, zero-duplication blocks: Datasheet, SAP, EPLAN, and Original Excel Info.
func (a *app) detailPanel() {
	panel := vcol(func() {
		ui.Dynamic(func() {
			bomMode := a.bom.activeSig.Get()
			selID := a.selectedIDSig.Get()
			bomComp := a.bom.selectedCompSig.Get()
			_, _, _, _, _ = a.resultsSig.Get(), a.searchVerSig.Get(), a.splitTechSig.Get(), a.headingVerSig.Get(), a.bom.verSig.Get()
			var p *Part
			if bomMode {
				p = a.bomSelectedPart()
			} else {
				for _, item := range a.results {
					if item.ID == selID {
						p = item
						break
					}
				}
			}
			if p == nil {
				if bomMode {
					emptyState("info", "点击左侧 BOM 物料查看溯源与主库详情")
				} else {
					emptyState("info", "未选择器件")
				}
				return
			}
			a.detailHeader(p)
			ui.Divider().Style(s.Background(func() s.Color { return a.tk().BorderSubtle }))
			ui.ScrollView().TrackScroll(a.detailScroll).Selectable().Style(s.Grow(1), s.Padding(4, 16, 16, 16)).Children(func() {
				ui.Column().Dividers(a.stDiv()).Children(func() {
					if bomMode {
						a.bomTraceDetailSection(bomComp)
					}
					a.datasheetSection(p)
					a.sapSection(p)
					a.eplanSection(p)
					a.excelInfoSection(p)
				})
			})
		})
	}, s.Width(332), s.NoShrink(true), stFillH, a.paneAttr())
	a.applyPaneOpticalMaterial(panel)
}

func (a *app) detailHeader(p *Part) {
	hasExcel := p.SourceFile != "" && p.SourceFile != virtualEplanSAPFile
	excelLoc := p.SourceFile
	if sh := valueOr(p.SourceSheet, p.Subcategory); sh != "" {
		excelLoc += " · " + sh
	}
	if p.SourceRow > 0 {
		excelLoc += fmt.Sprintf(" · #%d", p.SourceRow)
	}

	vcol(func() {
		// Row 1: Hero Part No (double-click to copy) + compact top-right actions (打开原表 + 定位 + 修改)
		hrow(func() {
			bhsBox := ui.Row().Label("零件号 "+valueOr(p.BHSNo, "未编号")).Tooltip("双击复制零件号").Style(
				s.Radius(6), s.Padding(1, 5), s.Margin(0, 0, 0, -5), s.Align(s.Center),
				s.Hover(s.Background(s.Palette.Selection)),
			).Children(func() {
				ui.Spans(a.matchFieldSpans(p.ID, p.BHSNo, "—")).Style(
					stMono, s.FontSize(19), s.FontWeight(600), s.LetterSpacing(-0.4), s.LineHeight(1.15),
					s.TextColor(s.Palette.Text), s.SingleLine(true),
				)
			})
			a.copyOnDbl(bhsBox, p.BHSNo)

			ui.Spacer()

			hrow(func() {
				if hasExcel {
					ui.ButtonBase().Label("打开原表").Tooltip("打开原表：" + excelLoc).OnClick(func() {
						a.openExcelFile(p.SourceFile)
					}).Style(stLink).Children(func() {
						ui.Text("打开原表").Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
					})
					locHov := ui.NewSignal(false)
					ui.ButtonBase().Label("定位原表").Tooltip("在文件夹中定位："+p.SourceFile).OnClick(func() {
						a.locateExcelFile(p.SourceFile)
					}).OnHover(func(in bool) { locHov.Set(in) }).Style(
						stSize(22, 22), s.Radius(5), stCenter, s.TextColor(s.Palette.TextMuted),
						s.Hover(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent)),
					).Children(func() {
						line.FolderOpen().View(line.Options{Size: 12, Color: s.Palette.TextMuted, Hovered: locHov.Get})
					})
				}
				editLbl := "修改"
				if p.Origin == "eplan_sap" {
					editLbl = "收入库"
				}
				accentLink(editLbl, a.openEdit)
			}, s.Gap(2), s.Align(s.Center), s.NoShrink(true))
		}, s.Align(s.Center), s.Gap(6))

		// Row 2: Primary Name + optional non-normal Masterlist status badge
		hrow(func() {
			a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, p.Name())).Selectable().Style(
				s.FontSize(14.5), s.FontWeight(600), s.LetterSpacing(-0.1), s.LineHeight(1.36),
				s.TextColor(s.Palette.Text), s.Wrap(true), s.Shrink(1),
			), p.Name())
			if p.Status == "inactive" || p.Status == "obsolete" {
				bg, fg := func() s.Color { return a.tk().WarningBg }, func() s.Color { return a.tk().WarningText }
				if p.Status == "obsolete" {
					bg, fg = func() s.Color { return a.tk().DangerBg }, func() s.Color { return a.tk().DangerText }
				}
				ui.Row().Style(s.Height(18), s.Padding(0, 6), s.Margin(1.5, 0, 0, 0), s.Radius(5), stCenter, s.NoShrink(true), s.Background(bg)).Children(func() {
					ui.Text(statusLabel(p.Status)).Style(s.FontSize(10), s.FontWeight(600), s.LineHeight(1), s.TextColor(fg), s.SingleLine(true))
				})
			}
		}, s.Align(s.Center), s.Gap(6), s.Margin(2, 0, 0, 0))

		// Row 3: Secondary / English name
		if sec := p.SecondaryName(); sec != "" {
			a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, sec)).Selectable().Style(
				s.FontSize(11.5), s.FontWeight(400), s.LineHeight(1.38),
				s.TextColor(s.Palette.TextMuted), s.Wrap(true),
			), sec)
		}

		// Row 4: Model/Spec on the LEFT (middle-ellipsis keeping head+tail) + Brand pinned FAR RIGHT
		specTrim, mfrTrim := strings.TrimSpace(p.Spec), strings.TrimSpace(p.Manufacturer)
		if specTrim != "" || mfrTrim != "" {
			const headerInnerW float32 = 300
			brandReserve := float32(0)
			if mfrTrim != "" {
				brandReserve = min(visualTextPx(mfrTrim, 11)+18, 116) + 10
			}
			specMaxPx := max(headerInnerW-brandReserve, 100)
			specDisp, specTrunc := truncateMiddleToPx(specTrim, specMaxPx, 11.5, false)

			hrow(func() {
				if specTrim != "" {
					specTip := "双击复制型号"
					if specTrunc {
						specTip = specTrim + "\n双击复制"
					}
					specEl := ui.Row().Tooltip(specTip).Style(
						s.Grow(1), s.MinWidth(0), s.Radius(5), s.Padding(2, 4), s.Margin(0, 0, 0, -4),
						s.Align(s.Center), s.Overflow(s.Clip), s.Hover(s.Background(s.Palette.Selection)),
					).Children(func() {
						ui.Spans(a.matchSpans(p.ID, specDisp)).Style(
							stMono, s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.SingleLine(true),
						)
					})
					a.copyOnDbl(specEl, specTrim)
				} else {
					ui.Spacer()
				}
				if mfrTrim != "" {
					brandEl := ui.Row().Tooltip(mfrTrim).Style(
						s.NoShrink(true), s.MaxWidth(116), s.Padding(2, 8), s.Radius(6),
						s.Background(func() s.Color { return a.tk().Pill }), s.Align(s.Center), s.Overflow(s.Clip),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					).Children(func() {
						ui.Spans(a.matchSpans(p.ID, mfrTrim)).Style(
							s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.SingleLine(true),
						).TooltipTruncated()
					})
					a.copyOnDbl(brandEl, mfrTrim)
				}
			}, s.Align(s.Center), s.Gap(8), s.Margin(4, 0, 0, 0))
		}

		// Row 5: High-signal top status strip (SAP 状态 50/标红99 + 备件等级 A/B/C/V + 净价)
		sapCode := ""
		spareGrade := ""
		spareTip := ""
		priceTxt := strings.TrimSpace(p.Price)
		sapBlocked := false
		if p.Enrich != nil {
			sapCode = strings.TrimSpace(p.Enrich.SAPStatus)
			sapBlocked = p.Enrich.IsSAPBlocked()
			if g := sapSpareGrade(p.Enrich.SAPSpare); g != "" {
				spareGrade = g
				spareTip = "SAP 备件等级：" + sapSpareLabel(p.Enrich.SAPSpare)
			}
			if pr := p.Enrich.SAPPriceText(); pr != "" {
				priceTxt = pr
			}
		} else if g := sapSpareGrade(p.SpareLevel); g != "" {
			spareGrade = g
			spareTip = "备件等级：" + sapSpareLabel(p.SpareLevel)
		}
		validFollowUp := ""
		if p.Enrich != nil {
			validFollowUp = p.Enrich.ValidFollowUp()
		}
		if sapCode != "" || spareGrade != "" || priceTxt != "" {
			hrow(func() {
				if sapCode != "" {
					bgFn := func() s.Color { return a.tk().SuccessBg }
					fgFn := func() s.Color { return a.tk().SuccessText }
					if sapBlocked {
						bgFn = func() s.Color { return a.tk().DangerBg }
						fgFn = func() s.Color { return a.tk().DangerText }
					} else if sapCode != "50" {
						bgFn = func() s.Color { return a.tk().WarningBg }
						fgFn = func() s.Color { return a.tk().WarningText }
					}
					ui.Row().Tooltip("SAP 状态 "+sapStatusLabel(sapCode)).Style(
						s.Height(20), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.NoShrink(true),
						s.Background(bgFn),
					).Children(func() {
						ui.Text(sapCode).Style(stMono, s.FontSize(11), s.FontWeight(600), s.TextColor(fgFn), s.SingleLine(true))
					})
				}
				if spareGrade != "" {
					ui.Row().Tooltip(spareTip).Style(
						s.Height(20), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.NoShrink(true),
						s.Background(func() s.Color { return a.tk().Pill }),
					).Children(func() {
						ui.Text(spareGrade).Style(stMono, s.FontSize(11), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
				}
				if priceTxt != "" {
					ui.Row().Style(
						s.Height(20), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.NoShrink(true),
						s.Background(func() s.Color { return a.tk().Pill }),
					).Children(func() {
						ui.Text("¥"+priceTxt).Style(stMono, s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true))
					})
				}
				if sapBlocked && validFollowUp != "" {
					fu := splitPartNumbers(validFollowUp)[0]
					ui.Spacer()
					ui.ButtonBase().Label("跳转 "+fu).Tooltip("跳转到替代料 "+fu).OnClick(func() {
						if !a.jumpToPart(fu) {
							a.copyText(fu)
						}
					}).Style(
						s.Height(20), s.Padding(0, 6), s.Radius(6), s.Align(s.Center),
						s.Background(func() s.Color { return a.tk().DangerBg }),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					).Children(func() {
						ui.Text("→ "+fu).Style(stMono, s.FontSize(11), s.FontWeight(600), s.TextColor(func() s.Color { return a.tk().DangerText }), s.SingleLine(true))
					})
				}
			}, s.Gap(6), s.Align(s.Center), s.Wrap(true), s.Margin(6, 0, 0, 0))
		}

		if a.matchInfo != nil {
			if mi := a.matchInfo[p.ID]; mi.badgeTip != "" {
				hrow(func() {
					ui.Text(mi.badgeTip).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.Accent), s.Wrap(true), s.Grow(1))
				}, s.Padding(5, 9), s.Margin(5, 0, 0, 0), s.Radius(8), s.Background(func() s.Color { return a.tk().AccentSoft }), s.Align(s.Center))
			}
		}
	}, s.Gap(3), s.Padding(15, 16, 13, 16))
}

func (a *app) datasheetSection(p *Part) {
	ui.Dynamic(func() {
		_ = a.pdfVerSig.Get()
		matched := a.pdfScanner.FindForBHS(p.BHSNo)
		if len(matched) == 0 {
			return
		}
		vcol(func() {
			hrow(func() {
				ui.Text("数据手册").Style(stSecLabel)
				ui.Spacer()
				ui.Textf("%d", len(matched)).Style(a.stMeta())
			}, s.Align(s.Center))
			for _, pdf := range matched {
				pdf := pdf
				hrow(func() {
					vcol(func() {
						a.copyOnDbl(ui.Text(pdf.Name).Selectable().Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true)).TooltipTruncated(), pdf.Name)
						ui.Text(formatFileSize(pdf.Size) + " · " + formatModTime(pdf.ModTime)).Style(a.stMeta())
					}, s.Grow(1), s.MinWidth(0), s.Gap(1))
					accentLink("打开", func() { a.openPDFInDefault(pdf.FullPath) })
					accentLink("定位", func() { revealPDF(pdf.FullPath) })
				}, s.Align(s.Center), s.Gap(8), s.Padding(2, 0))
			}
		}, s.Padding(11, 0), s.Gap(6))
	})
}

func (a *app) sapSection(p *Part) {
	e := p.Enrich
	if !e.HasSAP() {
		return
	}
	sapMfr := normalizeBrand(e.SAPMfr)
	sapDims := e.SAPFormattedDims()
	cleanDesc := e.SAPCleanDesc()
	validFollowUp := e.ValidFollowUp()
	// Skip empty SAP card if every non-header field is empty.
	if sapMfr == "" && sapDims == "" && cleanDesc == "" && validFollowUp == "" && e.SAPOldNo == "" {
		return
	}
	vcol(func() {
		hrow(func() {
			ui.Text("SAP").Style(stSecLabel)
			ui.Spacer()
			if e.SAPPlant != "" {
				ui.Text(e.SAPPlant).Style(a.stMeta())
			}
		}, s.Align(s.Center))

		// Row 1: 品牌 + 规格 on one row; Row 2: 描述 (stripped, full width)
		sapDimsKind := "mono"
		if a.splitTechSig.Peek() && len(splitCommaParams(sapDims)) > 1 {
			sapDimsKind = "split-mono"
		}
		fields := [][3]string{
			{"品牌", sapMfr, ""},
			{"规格", sapDims, sapDimsKind},
			{"描述", cleanDesc, "full"},
		}
		a.kvGrid(p.ID, fields, e.IsSAPBlocked())

		for _, linkRow := range [][2]string{{"替代料", validFollowUp}, {"旧料号", e.SAPOldNo}} {
			val := strings.TrimSpace(linkRow[1])
			if val == "" {
				continue
			}
			hrow(func() {
				ui.Text(linkRow[0]).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.Width(48), s.NoShrink(true))
				hrow(func() {
					for _, tok := range splitPartNumbers(val) {
						t := tok
						if !looksLikePartNumber(t) {
							ui.Spans(a.matchSpans(p.ID, t)).Selectable().Style(s.FontSize(11.5), s.TextColor(s.Palette.Text), s.Wrap(true))
							continue
						}
						accentLink(t, func() {
							if !a.jumpToPart(t) {
								a.copyText(t)
							}
						})
					}
				}, s.Grow(1), s.Gap(6), s.Wrap(true))
			}, s.Align(s.Center), s.Gap(6))
		}
	}, s.Padding(11, 0), s.Gap(7))
}

func (a *app) eplanSection(p *Part) {
	e := p.Enrich
	if !e.HasEplan() {
		return
	}
	heading := globalHeadingDict.FormatBilingual(e.EplanHeading())
	tech := e.EplanAllTech()
	techKind := "full"
	if a.splitTechSig.Peek() && len(splitCommaParams(tech)) > 1 {
		techKind = "full-split"
	}
	vcol(func() {
		hrow(func() {
			ui.Text("EPLAN").Style(stSecLabel)
			ui.Spacer()
			if e.EplanGroup != "" {
				ui.Text(e.EplanGroup).Style(a.stMeta())
			}
		}, s.Align(s.Center))
		a.kvGrid(p.ID, [][3]string{
			{"型号", e.EplanType, "mono"},
			{"订货号", e.EplanOrder, "mono"},
			{"英文全称", heading, "full"},
			{"技术参数", tech, techKind},
		}, false)
	}, s.Padding(11, 0), s.Gap(7))
}

// excelInfoSection consolidates all non-redundant Masterlist Excel fields (订货号, 分类,
// 机型, 认证, 库存/货期, 关联料号, 备注) into one clean, cohesive card — eliminating the
// fragmented 规格 / 分类 / 供货 / 备注 / 原表 blocks and removing duplicated 价格 & 备件.
func (a *app) excelInfoSection(p *Part) {
	// Skip OrderNo here if EPLAN already shows the exact same OrderNo right above.
	orderNo := strings.TrimSpace(p.OrderNo)
	if p.Enrich != nil && strings.EqualFold(orderNo, strings.TrimSpace(p.Enrich.EplanOrder)) {
		orderNo = ""
	}
	fields := [][3]string{
		{"订货号", orderNo, "mono"},
		{"类别", categoryName(p.Category), ""},
		{"子类别", p.Subcategory, ""},
		{"机型", p.Machine, ""},
		{"认证", p.Cert, ""},
		{"进口", p.ImportFlag, ""},
		{"库存", p.Stock, "mono"},
		{"安全库存", p.SafetyStock, "mono"},
		{"MOQ", p.MOQ, "mono"},
		{"货期", p.Delivery, ""},
		{"CN 料号", p.CNPartNo, "mono"},
		{"DongAn 号", p.DonganPartNo, "mono"},
		{"S 料号", p.SPartNo, "mono"},
	}
	hasField := false
	for _, f := range fields {
		if strings.TrimSpace(f[1]) != "" {
			hasField = true
			break
		}
	}
	altNo := strings.TrimSpace(p.AlternateNo)
	if p.Enrich != nil && strings.EqualFold(altNo, strings.TrimSpace(p.Enrich.SAPOldNo)) {
		altNo = ""
	}
	relNo := strings.TrimSpace(p.RelatedPart)
	if p.Enrich != nil && strings.EqualFold(relNo, strings.TrimSpace(p.Enrich.ValidFollowUp())) {
		relNo = ""
	}
	remark := strings.TrimSpace(p.Remark)
	if !hasField && altNo == "" && relNo == "" && remark == "" {
		return
	}

	sheetMeta := ""
	if p.SourceFile != "" && p.SourceFile != virtualEplanSAPFile {
		sheetMeta = originalTableName(p.SourceFile)
		if p.SourceRow > 0 {
			sheetMeta += fmt.Sprintf(" #%d", p.SourceRow)
		}
	}

	vcol(func() {
		hrow(func() {
			ui.Text("原表信息").Style(stSecLabel)
			ui.Spacer()
			if sheetMeta != "" {
				ui.Text(sheetMeta).Tooltip(p.SourceFile).Style(a.stMeta(), s.MaxWidth(190)).TooltipTruncated()
			}
		}, s.Align(s.Center), s.Gap(8))

		if hasField {
			a.kvGrid(p.ID, fields, false)
		}

		for _, l := range [][2]string{{"旧料号", altNo}, {"关联号", relNo}} {
			if l[1] == "" {
				continue
			}
			hrow(func() {
				ui.Text(l[0]).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.Width(48), s.NoShrink(true))
				hrow(func() {
					for _, tok := range splitPartNumbers(l[1]) {
						t := tok
						if !looksLikePartNumber(t) {
							ui.Text(t).Selectable().Style(s.FontSize(11.5), s.TextColor(s.Palette.Text), s.Wrap(true))
							continue
						}
						accentLink(t, func() {
							if !a.jumpToPart(t) {
								a.copyText(t)
							}
						})
					}
				}, s.Grow(1), s.Gap(6), s.Wrap(true))
			}, s.Align(s.Center), s.Gap(6))
		}

		if remark != "" {
			vcol(func() {
				ui.Text("备注").Style(s.FontSize(10.5), s.FontWeight(400), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.TextAlign(s.Start), s.SingleLine(true))
				a.copyOnDbl(ui.Spans(a.matchSpans(p.ID, remark)).Selectable().Style(
					s.FontSize(12), s.FontWeight(500), s.LineHeight(1.4), s.TextColor(s.Palette.Text), s.TextAlign(s.Start), s.Wrap(true),
				), remark)
			}, s.Width(s.Fill), s.Align(s.Start), s.Gap(2))
		}
	}, s.Padding(11, 0), s.Gap(8))
}

func (a *app) kvGrid(partID int64, fields [][3]string, sapBlocked bool) {
	ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(14), s.GapY(8)).Children(func() {
		for _, f := range fields {
			if strings.TrimSpace(f[1]) == "" {
				continue
			}
			val, kind := f[1], f[2]
			cellSt := s.Attr{}
			if kind == "full" || kind == "full-mono" || kind == "full-split" {
				cellSt = s.ColumnSpan(2)
			}
			vcol(func() {
				ui.Text(f[0]).Style(s.FontSize(10.5), s.FontWeight(400), s.TextColor(func() s.Color { return a.tk().TextFaint }), s.SingleLine(true))
				if kind == "full-split" || kind == "split-mono" {
					items := splitCommaParams(val)
					vcol(func() {
						for _, item := range items {
							it := item
							hrow(func() {
								ui.Box().Style(stSize(4, 4), s.Radius(2), s.Background(s.Palette.Accent), s.NoShrink(true), s.Margin(0, 2, 0, 0))
								a.copyOnDbl(ui.Spans(a.matchSpans(partID, it)).Selectable().Style(
									stMono, s.FontSize(12), s.FontWeight(500), s.LineHeight(1.38), s.TextColor(s.Palette.Text), s.Wrap(true), s.Grow(1),
								), it)
							}, s.Align(s.Center), s.Gap(5))
						}
					}, s.Gap(3), s.Margin(1, 0, 0, 0))
					return
				}
				valSt := s.Of(s.FontSize(12), s.FontWeight(500), s.LineHeight(1.4), s.TextColor(s.Palette.Text), s.Wrap(true))
				switch kind {
				case "mono", "full-mono":
					valSt = s.Of(stMono, s.FontSize(12), s.FontWeight(500), s.LineHeight(1.4), s.TextColor(s.Palette.Text), s.Wrap(true))
				case "status":
					valSt = s.Of(s.FontSize(12), s.FontWeight(600), s.TextColor(func() s.Color {
						if sapBlocked {
							return a.tk().DangerText
						}
						return a.tk().SuccessText
					}), s.SingleLine(true))
				}
				a.copyOnDbl(ui.Spans(a.matchSpans(partID, val)).Selectable().Style(valSt), val)
			}, s.Gap(2), cellSt)
		}
	})
}
