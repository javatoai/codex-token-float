package desktop

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/internal/usage"
)

func TestHistoryMenuInBothFloatingViews(t *testing.T) {
	for _, card := range []bool{true, false} {
		app := &counterWindow{cardView: card, settings: defaultSettings(), snapshot: countSnapshot("2026-12-09", 7)}
		width, height := app.windowSize()
		preview := ui.NewTester(app.render, width, height)
		preview.RightClickAt(float32(width)/2, float32(height)/2)
		if !slices.Contains(preview.Menu(), historyTitle) {
			t.Errorf("card=%v: history is missing from %v", card, preview.Menu())
		}
	}
}

func TestHistoryChartFiltersAndSelectionAtHighDPI(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	desktopDate := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 0, 0, 0, 0, zone) }
	today := desktopDate(time.December, 9)
	view := newHistoryView(usage.HistorySnapshot{
		Status: usage.OK, Through: today, UpdatedAt: today.Add(13 * time.Hour),
		Days: []usage.DailyUsage{{Date: desktopDate(time.November, 1), Tokens: 10_000}, {Date: today, Tokens: 7}},
	})
	preview := ui.NewTester(view.render, historyMinWidth, historyMinHeight)
	preview.SetScale(1.5)
	if got := preview.Image().Bounds().Dx(); got != historyMinWidth*3/2 {
		t.Fatalf("rendered width at 150%% = %d", got)
	}
	for _, dark := range []bool{false, true} {
		preview.SetDark(dark)
		for _, label := range []string{
			"按日", "按周", "按月", "全部历史", "刷新历史", "1,0007",
			"2026-11-01 至 2026-12-09（北京时间）", "更新于 2026-12-09 13:00:00",
			"2026-11", "2026-12", "1,0000", "7", "2026-12-01 至 2026-12-09 · 7 Token",
		} {
			bounds, ok := preview.Find(label)
			if !ok || bounds.X < 0 || bounds.X+bounds.W > historyMinWidth || bounds.Y < 0 || bounds.Y+bounds.H > historyMinHeight {
				t.Errorf("dark=%v: %q is outside the history window: %+v", dark, label, bounds)
			}
		}
	}
	if len(view.points) != 2 || view.period != int(usage.HistoryMonth) {
		t.Fatal("the chart must open in the monthly view")
	}
	if err := preview.Click("按周"); err != nil || view.period != int(usage.HistoryWeek) || len(view.points) != 7 {
		t.Fatalf("weekly view: %d points, %v", len(view.points), err)
	}
	if err := preview.Click("按日"); err != nil || view.period != int(usage.HistoryDay) || len(view.points) != 39 {
		t.Fatalf("daily view: %d points, %v", len(view.points), err)
	}
	for _, choice := range []struct {
		label string
		days  int
	}{
		{"近 3 天", 3}, {"近 7 天", 7}, {"近 14 天", 14}, {"近 30 天", 30},
	} {
		if err := preview.Click("时间范围"); err != nil {
			t.Fatal(err)
		}
		if err := preview.Click(choice.label); err != nil || len(view.points) != choice.days || view.total != 7 {
			t.Fatalf("%s: %d points, %d tokens, %v", choice.label, len(view.points), view.total, err)
		}
	}
	plot, ok := preview.Find("用量折线图")
	if !ok || plot.W < 450 || plot.H < 140 {
		t.Fatalf("plot is too small or missing: %+v", plot)
	}
	preview.Move(plot.X+0.061*plot.W, plot.Y+plot.H/2)
	if view.selected != 0 || !preview.HasText("2026-11-10 · 0 Token") {
		t.Fatalf("hover did not show the first date: selected %d", view.selected)
	}
	preview.Move(0, 0)
	for range 6 {
		if preview.Focused("用量折线图") {
			break
		}
		preview.Key(0, ui.KeyTab)
	}
	if !preview.Focused("用量折线图") {
		t.Fatal("chart is not keyboard-focusable")
	}
	preview.Key(0, ui.KeyHome)
	preview.Key(0, ui.KeyRight)
	if view.selected != 1 || !preview.HasText("2026-11-11 · 0 Token") {
		t.Fatalf("arrow key did not select the next day: %d", view.selected)
	}
	preview.Key(0, ui.KeyEnd)
	if view.selected != 29 || view.scroll.X <= 0 || !preview.HasText("2026-12-09 · 7 Token") {
		t.Fatalf("the last point is not reachable in the scrolling chart: selection %d, scroll %.1f", view.selected, view.scroll.X)
	}
}

func TestHistoryLabelsEveryMonth(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	start := time.Date(2026, time.May, 12, 0, 0, 0, 0, zone)
	end := time.Date(2026, time.December, 9, 0, 0, 0, 0, zone)
	view := newHistoryView(usage.HistorySnapshot{
		Status: usage.OK, Through: end, UpdatedAt: end,
		Days: []usage.DailyUsage{{Date: start, Tokens: 5_416_565}, {Date: end, Tokens: 4_227_380}},
	})
	preview := ui.NewTester(view.render, historyWidth, historyHeight)
	preview.SetScale(1.5)
	var right float32
	for month := time.May; month <= time.December; month++ {
		label := time.Date(2026, month, 1, 0, 0, 0, 0, zone).Format("2006-01")
		bounds, ok := preview.Find(label)
		if !ok || bounds.X < right || bounds.X+bounds.W > historyWidth {
			t.Errorf("month %s is missing or overlaps: %+v", label, bounds)
		}
		right = bounds.X + bounds.W
	}
}

func TestHistoryDailyLineAndDatesAtEndOfWideChart(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	end := time.Date(2026, time.December, 9, 0, 0, 0, 0, zone)
	view := newHistoryView(usage.HistorySnapshot{
		Status: usage.OK, Through: end, UpdatedAt: end,
		Days: []usage.DailyUsage{
			{Date: end.AddDate(0, 0, -210), Tokens: 1},
			{Date: end.AddDate(0, 0, -1), Tokens: 1_250_000},
			{Date: end, Tokens: 4_500_000},
		},
	})
	view.period = int(usage.HistoryDay)
	view.rebuildSeries()
	var accent ui.Color
	preview := ui.NewTester(func(c *ui.Context) {
		accent = c.Theme().Accent
		view.render(c)
	}, historyWidth, historyHeight)
	const scale = 1.5
	preview.SetScale(scale)
	view.scroll.X = math.MaxFloat32
	preview.Frame()
	if view.scroll.X < 4096 {
		t.Fatalf("expected the chart to scroll past the renderer's mask limit, got %.0f", view.scroll.X)
	}
	for _, label := range []string{"12-07", "12-08", "12-09"} {
		if !preview.HasText(label) {
			t.Errorf("missing visible daily tick %s", label)
		}
	}
	first, foundFirst := preview.Find(historyTokenText(1_250_000))
	last, foundLast := preview.Find(historyTokenText(4_500_000))
	plot, foundPlot := preview.Find("用量折线图")
	if !foundFirst || !foundLast || !foundPlot {
		t.Fatal("last two points and plot must be visible")
	}
	x := int(math.Round(float64((first.X + first.W/2 + last.X + last.W/2) / 2 * scale)))
	yFraction := (view.y[len(view.y)-2] + view.y[len(view.y)-1]) / 2
	y := int(math.Round(float64((plot.Y + (1-yFraction)*plot.H) * scale)))
	frame := preview.Image()
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			pixel := frame.RGBAAt(x+dx, y+dy)
			if pixel.R == accent.R && pixel.G == accent.G && pixel.B == accent.B {
				return
			}
		}
	}
	t.Errorf("missing the line between points at (%d,%d), after scrolling %.0f DIPs", x, y, view.scroll.X)
}

func TestHistoryViewShowsProgressAndIncompleteResults(t *testing.T) {
	view := newHistoryView(usage.HistorySnapshot{Status: usage.NoData})
	preview := ui.NewTester(view.render, historyWidth, historyHeight)
	if !preview.HasText("暂无可统计的历史用量") {
		t.Fatal("missing the empty state")
	}
	view.loading = true
	view.progress = usage.HistoryProgress{Read: 2, Total: 9}
	preview.Frame()
	if !preview.HasText("正在读取日志 2 / 9") {
		t.Fatal("missing the loading progress")
	}
	view.loading = false
	today := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	view.snapshot = usage.HistorySnapshot{
		Status: usage.PartialError, Message: "部分用量缺少可靠记录，历史统计不完整", Through: today, UpdatedAt: today,
		Days: []usage.DailyUsage{{Date: today, Tokens: 42}},
	}
	view.rebuildSeries()
	preview.Frame()
	if !preview.HasText(view.snapshot.Message) || !preview.HasText("2026-12-09 · 42 Token") {
		t.Fatal("the warning must be visible alongside the confirmed values")
	}
}
