package desktop

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/internal/usage"
)

const (
	detailSidePadding  = 16
	detailColumnGap    = 14
	detailHeaderGap    = 12
	detailNumeralWidth = 9
)

func (app *counterWindow) value() string {
	if !hasTotal(app.snapshot) {
		return "—"
	}
	return app.snapshot.FormattedTotal
}

type renderedCounts struct {
	total   string
	details [detailCount]string
}

func (app *counterWindow) countsForView(c *ui.Context) renderedCounts {
	animate := app.settings.AnimateCounts && !c.Preferences().ReduceMotion
	if !animate {
		app.resetAnimations()
	}
	animate = animate && (app.window == nil || app.window.IsVisible())
	now := c.Now()
	moving := false
	display := func(animation countAnimation, exact string) string {
		if animate {
			text, active := animation.textAt(now, exact)
			moving = moving || active
			return text
		}
		return exact
	}

	counts := renderedCounts{total: display(app.animation, app.value())}
	if app.cardView && !app.settings.GroupByModel {
		for i, value := range detailValues(app.snapshot.Breakdown) {
			if value == nil {
				counts.details[i] = "—"
			} else {
				counts.details[i] = display(app.detailAnimations[i], usage.FormatTokens(*value))
			}
		}
	}
	if moving {
		app.requestCountFrame(c)
	}
	return counts
}

func (app *counterWindow) requestCountFrame(c *ui.Context) {
	if app.frameInterval > 0 {
		c.After(app.frameInterval)
	} else {
		c.AnimationFrame()
	}
}

func (app *counterWindow) render(c *ui.Context) {
	counts := app.countsForView(c)
	viewMenu := func(m *ui.Menu) { app.viewMenu(c, m) }
	if app.cardView {
		app.detailsCard(c, counts).DragWindow().ContextMenu(viewMenu)
		return
	}

	theme := c.Theme()
	background := theme.Surface
	if app.transparentBackground {
		background = ui.Transparent
	}
	c.Root().Background(background)
	labelColor, valueColor := ui.Hex("#40596D"), ui.Hex("#102437")
	textColor := app.settings.CompactTextColor
	if textColor == compactTextLight || (textColor == compactTextSystem && theme.Dark) {
		labelColor, valueColor = ui.Hex("#b4c9db"), ui.Hex("#f5fbff")
	}
	const labelSize, labelWeight, valueWeight, digitFeatures = 13, 600, 740, "tnum"
	const sidePadding, gap = 12, 8
	target := app.value()
	fontSize := max(14, 23-0.75*float32(max(0, len(target)-12)))
	// Reserve the target width so a new digit or comma does not move the labels mid-animation.
	width, _ := c.MeasureText(0, ui.Span{Text: target, Size: fontSize, Weight: valueWeight, Features: digitFeatures})
	valueWidth := float32(math.Ceil(float64(width)))
	todayWidth, _ := c.MeasureText(0, ui.Span{Text: "今日", Size: labelSize, Weight: labelWeight})
	unitWidth, _ := c.MeasureText(0, ui.Span{Text: "tokens", Size: labelSize, Weight: labelWeight})
	availableWidth := float32(compactWidth-2*(sidePadding+gap)) - todayWidth - unitWidth
	if valueWidth > availableWidth {
		fontSize *= availableWidth / valueWidth
		valueWidth = availableWidth
	}
	// Centering the line boxes leaves the smaller glyphs visibly high.
	labelOffset := (fontSize - labelSize) * 0.3
	ui.Column(c).Fill().Center().Padding(0, sidePadding).Gap(3).DragWindow().ContextMenu(viewMenu).Children(func() {
		ui.Row(c).AlignSelf(ui.Stretch).Center().Gap(gap).Children(func() {
			ui.Text(c, "今日").FontSize(labelSize).FontWeight(labelWeight).TextColor(labelColor).Translate(0, labelOffset)
			ui.Text(c, counts.total).Width(valueWidth).TextAlign(ui.End).
				FontSize(fontSize).FontWeight(valueWeight).FontFeatures(digitFeatures).TextColor(valueColor)
			ui.Text(c, "tokens").FontSize(labelSize).FontWeight(labelWeight).TextColor(labelColor).Translate(0, labelOffset)
		})
		if app.settings.ShowTokenRate {
			label, moving := app.tokenRate.labelAt(c.Now())
			const rateWidth = compactWidth - 2*sidePadding
			rateSize := float32(12)
			if measured, _ := c.MeasureText(0, ui.Span{Text: label, Size: rateSize, Features: digitFeatures}); measured > rateWidth {
				rateSize *= rateWidth / measured
			}
			ui.Text(c, label).Width(rateWidth).TextAlign(ui.Center).FontSize(rateSize).
				FontFeatures(digitFeatures).TextColor(labelColor)
			if moving {
				app.requestCountFrame(c)
			}
		}
	})
}

func (app *counterWindow) viewMenu(c *ui.Context, m *ui.Menu) {
	if m.Item("卡片视图").Checked(app.cardView).Chosen() {
		app.setCardView(true)
	}
	if m.Item("弹框视图").Checked(!app.cardView).Chosen() {
		app.setCardView(false)
	}
	if m.Item("显示金额").Checked(app.settings.ShowAmount).Chosen() {
		app.changeSettings(func(settings *desktopSettings) { settings.ShowAmount = !settings.ShowAmount })
	}
	if m.Item(modelPriceTitle).Chosen() {
		app.showModelPrices()
	}
	if m.Item(historyTitle).Chosen() {
		app.showHistory()
	}
	if m.Item(settingsTitle).Chosen() {
		app.showSettings()
	}
	m.Separator()
	for _, seconds := range refreshChoices {
		label := "每 " + strconv.Itoa(seconds) + " 秒刷新"
		if m.Item(label).Checked(app.settings.RefreshSeconds == seconds).Chosen() {
			app.changeSettings(func(settings *desktopSettings) { settings.RefreshSeconds = seconds })
		}
	}
	m.Separator()
	if m.Item("立即刷新").Chosen() {
		app.requestRefresh()
	}
	m.Separator()
	if m.Item("打开仓库源码").Chosen() {
		c.OpenURL("https://github.com/javatoai/codex-token-float")
	}
}

func (app *counterWindow) detailsCard(c *ui.Context, counts renderedCounts) ui.Element {
	snapshot := app.snapshot
	amounts := app.settings.amounts()
	theme := c.Theme()
	c.Root().Background(theme.Surface)
	return ui.Column(c).Fill().Padding(14, detailSidePadding).Gap(8).FontSize(13).Children(func() {
		if snapshot.Status == "" {
			ui.Text(c, "正在读取 Codex 用量…")
			return
		}

		breakdown := snapshot.Breakdown
		rate := "—"
		if breakdown.CacheHitRatePercent != nil {
			rate = *breakdown.CacheHitRatePercent + "%"
		}
		ui.Column(c).Gap(3).Children(func() {
			ui.Row(c).Justify(ui.SpaceBetween).Gap(8).FontSize(12).Children(func() {
				ui.Text(c, "今日总 Token").FontWeight(600)
				ui.Text(c, "缓存命中率 "+rate).FontFeatures("tnum").TextColor(theme.TextMuted)
			})
			ui.Row(c).Justify(ui.SpaceBetween).Gap(detailHeaderGap).Children(func() {
				ui.Text(c, counts.total).FontSize(24).FontWeight(700).FontFeatures("tnum")
				if amounts.visible {
					ui.Text(c, amounts.value(snapshot.APICost)).FontWeight(600).FontFeatures("tnum")
				}
			})
		})
		ui.Box(c).Height(1).Background(theme.Border)
		if app.settings.GroupByModel {
			if app.modelTableFor(amounts).render(c, app.modelAnimations) {
				app.requestCountFrame(c)
			}
		} else {
			detailRows(c, breakdown, counts.details, snapshot.APICostBreakdown, amounts)
		}
		if snapshot.Message != nil {
			ui.Box(c).Height(1).Background(theme.Border)
			ui.Text(c, *snapshot.Message).FontSize(12).Wrap()
		}
	})
}

func detailRows(c *ui.Context, breakdown usage.Breakdown, counts [detailCount]string, costs usage.APICostBreakdown, amounts amountDisplay) {
	values := detailCosts(costs)
	tracks := []ui.Track{ui.Fr(1), ui.FitContent()}
	if amounts.visible {
		tracks = append(tracks, ui.FitContent())
	}
	ui.Grid(c).ColumnTracks(tracks...).GapX(detailColumnGap).GapY(4).Children(func() {
		line := func(index int, label string, indent float32) {
			detailLine(c, label, amounts.value(values[index]), counts[index], indent)
		}
		line(detailInput, "输入总量", 0)
		line(detailCached, "命中缓存", 12)
		line(detailUncached, "未命中输入", 12)
		if hasCacheWrites(breakdown) {
			line(detailCacheWrite, "其中写入缓存", 24)
		}
		ui.Box(c).Height(0).ColumnSpan(-1)
		line(detailOutput, "输出总量", 0)
		line(detailReasoning, "其中推理", 12)
		line(detailNonReasoning, "非推理输出", 12)
	})
}

type amountDisplay struct {
	visible bool
	rate    *big.Rat
}

func (s desktopSettings) amounts() amountDisplay {
	format := amountDisplay{visible: s.ShowAmount}
	if s.ShowAmount && s.ConvertCNY && s.ShowCNY {
		format.rate = parseExchangeRate(s.CNYPerUSD)
	}
	return format
}

func (a amountDisplay) value(cost usage.APICost) string {
	if !a.visible {
		return ""
	}
	symbol, digits := "$", cost.USD
	if a.rate != nil {
		symbol, digits = "¥", cost.CNY(a.rate)
	}
	if digits == nil {
		return symbol + "—"
	}
	amount := symbol + *digits
	if cost.Incomplete {
		amount += "（部分）"
	}
	return amount
}

func detailCosts(cost usage.APICostBreakdown) [detailCount]usage.APICost {
	return [detailCount]usage.APICost{
		detailInput:        cost.Input,
		detailCached:       cost.CachedInput,
		detailUncached:     cost.UncachedInput,
		detailCacheWrite:   cost.CacheWriteInput,
		detailOutput:       cost.Output,
		detailReasoning:    cost.ReasoningOutput,
		detailNonReasoning: cost.NonReasoningOutput,
	}
}

func detailLine(c *ui.Context, label, cost, tokens string, indent float32) {
	weight, color := 600, c.Theme().Text
	if indent > 0 {
		weight, color = 400, c.Theme().TextMuted
	}
	ui.Text(c, label).PaddingStart(indent).FontWeight(weight).TextColor(color)
	if cost != "" {
		ui.Text(c, cost).TextAlign(ui.End).FontWeight(weight).TextColor(color).FontFeatures("tnum")
	}
	ui.Text(c, tokens).TextAlign(ui.End).FontWeight(weight).TextColor(color).FontFeatures("tnum")
}

func hasCacheWrites(breakdown usage.Breakdown) bool {
	return breakdown.CacheWriteInputTokens != nil && *breakdown.CacheWriteInputTokens != "0"
}

func detailBodyWidth(breakdown usage.Breakdown, pricing usage.APICostBreakdown, amounts amountDisplay) int {
	// Reserve room for unusually large values without widening the usual card.
	const labelWidth = 108
	tokensWidth, costWidth := detailNumeralWidth, 0
	costs := detailCosts(pricing)
	for index, value := range detailValues(breakdown) {
		if index == detailCacheWrite && !hasCacheWrites(breakdown) {
			continue
		}
		if value != nil {
			tokensWidth = max(tokensWidth, detailNumeralWidth*len(usage.FormatTokens(*value)))
		}
		if amounts.visible {
			costWidth = max(costWidth, apiCostWidth(amounts.value(costs[index])))
		}
	}
	bodyWidth := labelWidth + detailColumnGap + tokensWidth
	if amounts.visible {
		bodyWidth += detailColumnGap + costWidth
	}
	return bodyWidth
}

func apiCostWidth(amount string) int {
	value, partial := strings.CutSuffix(amount, "（部分）")
	width := detailNumeralWidth * utf8.RuneCountInString(value)
	if partial {
		width += 52
	}
	return width
}

func (app *counterWindow) cardSize() (int, int) {
	snapshot := app.snapshot
	if snapshot.Status == "" {
		return detailsWidth, 52
	}
	const headerNumeralWidth = 16
	amounts := app.settings.amounts()
	headerWidth := headerNumeralWidth * len(snapshot.FormattedTotal)
	if amounts.visible {
		headerWidth += detailHeaderGap + apiCostWidth(amounts.value(snapshot.APICost))
	}
	var bodyWidth int
	height := 234
	if app.settings.GroupByModel {
		table := app.modelTableFor(amounts)
		bodyWidth, height = table.width, 94+table.height
	} else {
		bodyWidth = detailBodyWidth(snapshot.Breakdown, snapshot.APICostBreakdown, amounts)
		if hasCacheWrites(snapshot.Breakdown) {
			height += 22
		}
	}
	if snapshot.Message != nil {
		height += 32
	}
	return max(detailsWidth, 2*detailSidePadding+max(bodyWidth, headerWidth)), height
}
