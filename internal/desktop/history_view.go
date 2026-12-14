package desktop

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/javatoai/codex-token-float/internal/usage"
)

var historyRanges = [...]string{"全部历史", "近 3 天", "近 7 天", "近 14 天", "近 30 天", "近 90 天", "近 12 个月"}

const (
	historySidePadding = 20
	historyPointSize   = 11
	historyAxisSize    = 12
)

type historyView struct {
	snapshot  usage.HistorySnapshot
	period    int
	scope     string
	selected  int
	points    []usage.HistoryPoint
	labels    []string
	widest    string
	total     uint64
	x, y      []float32
	axes      chart.Axes
	scroll    ui.ScrollState
	loading   bool
	progress  usage.HistoryProgress
	readError string
	refresh   func()
}

func newHistoryView(snapshot usage.HistorySnapshot) *historyView {
	view := &historyView{snapshot: snapshot, period: int(usage.HistoryMonth), scope: historyRanges[usage.HistoryAll]}
	view.rebuildSeries()
	return view
}

func (v *historyView) render(c *ui.Context) {
	theme := c.Theme()
	c.Root().Background(theme.Surface)
	ui.Column(c).Fill().Padding(16, historySidePadding).Gap(10).FontSize(13).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			period, scope := v.period, v.scope
			ui.Segmented(c, &v.period, "按日", "按周", "按月").Label("统计粒度")
			ui.Select(c, &v.scope, historyRanges[:]).Label("时间范围").MinWidth(116)
			if v.period != period || v.scope != scope {
				v.rebuildSeries()
			}
			ui.Box(c).Grow(1)
			if ui.Button(c, "刷新历史").Disabled(v.loading).Clicked() && v.refresh != nil {
				v.refresh()
			}
		})
		if v.loading {
			progress := "正在查找 Codex 会话日志…"
			if v.progress.Total > 0 {
				progress = fmt.Sprintf("正在读取日志 %d / %d", v.progress.Read, v.progress.Total)
			}
			ui.Text(c, progress).TextColor(theme.TextMuted)
		}
		message := v.snapshot.Message
		if v.readError != "" {
			message = v.readError
		}
		if message != "" {
			ui.Text(c, message).Wrap().TextColor(theme.TextMuted)
		}
		if len(v.points) == 0 {
			if !v.loading && message == "" {
				ui.Text(c, "暂无可统计的历史用量").TextColor(theme.TextMuted)
			}
			return
		}

		ui.Row(c).Gap(12).AlignItems(ui.End).Justify(ui.SpaceBetween).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "所选范围总 Token").TextColor(theme.TextMuted)
				ui.Text(c, historyTokenText(v.total)).FontSize(28).FontWeight(700).FontFeatures("tnum")
			})
			ui.Column(c).AlignItems(ui.End).Gap(3).FontSize(12).TextColor(theme.TextMuted).Children(func() {
				ui.Text(c, historyDates(v.points[0].First, v.points[len(v.points)-1].Last)+"（北京时间）")
				ui.Text(c, "更新于 "+v.snapshot.UpdatedAt.Format("2006-01-02 15:04:05"))
			})
		})
		v.renderChart(c)
		index := v.selected
		if index < 0 {
			index = len(v.points) - 1
		}
		ui.Text(c, historyPointText(v.points[index])).FontFeatures("tnum")
	})
}

func (v *historyView) rebuildSeries() {
	v.points, v.total = v.snapshot.Series(usage.HistoryPeriod(v.period), usage.HistoryRange(slices.Index(historyRanges[:], v.scope)))
	v.selected = -1
	v.scroll.X = 0
	count := len(v.points)
	v.x, v.y = make([]float32, count), make([]float32, count)
	v.labels = make([]string, count)
	v.axes = chart.Axes{}
	if count == 0 {
		return
	}
	var highest uint64
	for i, point := range v.points {
		highest = max(highest, point.Tokens)
		v.labels[i] = historyTokenText(point.Tokens)
	}
	v.widest = historyTokenText(highest)
	scale := chart.NewLinear(0, float64(max(4, highest))).Nice(4)
	scale.Format = historyAxisValue
	v.axes.Left = scale.Ticks(4)
	format := "01-02"
	if v.period == int(usage.HistoryMonth) {
		format = "2006-01"
	} else if v.points[0].First.Year() != v.points[count-1].Last.Year() {
		format = "06-01-02"
	}
	v.axes.Bottom = make([]chart.Tick, count)
	for i, point := range v.points {
		v.x[i] = 0.5
		if count > 1 {
			inset := min(0.08, 0.5/float32(count))
			v.x[i] = inset + (1-2*inset)*float32(i)/float32(count-1)
		}
		v.y[i] = scale.At(float64(point.Tokens))
		v.axes.Bottom[i] = chart.Tick{At: v.x[i], Label: point.First.Format(format)}
	}
}

func (v *historyView) renderChart(c *ui.Context) {
	theme := c.Theme()
	width, _ := c.Size()
	labelWidth, _ := c.MeasureText(0, ui.Span{Text: v.widest, Size: historyPointSize, Weight: 600, Features: "tnum"})
	dateWidth, _ := c.MeasureText(0, ui.Span{Text: v.axes.Bottom[0].Label, Size: historyAxisSize, Features: "tnum"})
	var axisWidth float32
	for _, tick := range v.axes.Left {
		tickWidth, _ := c.MeasureText(0, ui.Span{Text: tick.Label, Size: historyAxisSize, Features: "tnum"})
		axisWidth = max(axisWidth, tickWidth)
	}
	// Leave enough room for the first and last labels as well as neighbors.
	slot := max(46, labelWidth+14, dateWidth+12)
	plotWidth := slot
	if len(v.points) > 1 {
		plotWidth = max(slot/(2*v.x[0]), slot/(v.x[1]-v.x[0]))
	}
	contentWidth := max(width-2*historySidePadding, plotWidth+axisWidth+26)
	axes := v.axes
	axes.Label = func(_ chart.Side, tick chart.Tick) {
		ui.Text(c, tick.Label).NoWrap().FontFeatures("tnum")
	}
	ui.ScrollHorizontal(c).Grow(1).MinHeight(155).TrackScroll(&v.scroll).Children(func() {
		chart.Plot(c, axes, func(area ui.Element) {
			area.Label("用量折线图").Description("使用左右方向键查看各周期总 Token")
			moved := chart.Select(c, area, &v.selected, v.x, func(i int) string { return historyPointText(v.points[i]) })
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range v.axes.Left {
					y := chart.Y(r, tick.At)
					p.Line(r.X, y, r.X+r.W, y, 1, theme.Border)
				}
				v.drawLine(p, r, width, theme.Accent)
			})
			if v.selected >= 0 {
				chart.RuleX(c, v.x[v.selected], 1).Background(theme.Border)
			}
			for i, label := range v.labels {
				diameter := float32(5)
				if v.selected == i {
					diameter = 8
				}
				chart.Point(c.Key(2*i), v.x[i], v.y[i], diameter, diameter).Radius(diameter / 2).Background(theme.Accent)
				chart.Anchor(c.Key(2*i+1), v.x[i], v.y[i], ui.Center, ui.End, func() {
					number := ui.Text(c, label).NoWrap().FontSize(historyPointSize).FontWeight(600).FontFeatures("tnum").
						Padding(0, 2).Margin(0, 0, 4, 0).Background(theme.Surface)
					if moved && i == v.selected && area.Focused() {
						number.ScrollIntoView()
					}
				})
			}
		}).Width(contentWidth).AlignSelf(ui.Stretch).Padding(22, 8, 9, 8).GapX(10).GapY(8).FontSize(historyAxisSize)
	})
}

func (v *historyView) drawLine(p *ui.Painter, plot ui.Rect, width float32, color ui.Color) {
	// A path spanning the whole scrollable chart can exceed MyGO's mask size.
	// Each segment is a rotated rectangle connected by the point markers.
	const thickness = 2
	for i := 1; i < len(v.x); i++ {
		x0, x1 := chart.X(plot, v.x[i-1]), chart.X(plot, v.x[i])
		if x1 < historySidePadding {
			continue
		}
		if x0 > width-historySidePadding {
			break
		}
		y0, y1 := chart.Y(plot, v.y[i-1]), chart.Y(plot, v.y[i])
		dx, dy := float64(x1-x0), float64(y1-y0)
		angle := float32(math.Atan2(dy, dx) * 180 / math.Pi)
		length := float32(math.Hypot(dx, dy))
		p.Transform(ui.Rotation(angle), x0, y0, func() {
			p.Fill(ui.Rect{X: x0, Y: y0 - thickness/2, W: length, H: thickness}, color, 0)
		})
	}
}

func historyAxisValue(value float64) string {
	var divisor float64 = 1
	var unit string
	switch {
	case value >= 1e12:
		divisor, unit = 1e12, "万亿"
	case value >= 1e8:
		divisor, unit = 1e8, "亿"
	case value >= 1e4:
		divisor, unit = 1e4, "万"
	}
	if divisor == 1 {
		return strconv.FormatFloat(value, 'f', 0, 64)
	}
	return strings.TrimSuffix(strconv.FormatFloat(value/divisor, 'f', 1, 64), ".0") + unit
}

func historyDates(first, last time.Time) string {
	if first.Equal(last) {
		return first.Format(time.DateOnly)
	}
	return first.Format(time.DateOnly) + " 至 " + last.Format(time.DateOnly)
}

func historyTokenText(tokens uint64) string {
	return usage.FormatTokens(strconv.FormatUint(tokens, 10))
}

func historyPointText(point usage.HistoryPoint) string {
	return historyDates(point.First, point.Last) + " · " + historyTokenText(point.Tokens) + " Token"
}
