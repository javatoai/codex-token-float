package desktop

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/internal/usage"
)

func TestCompactBackgroundMatchesCard(t *testing.T) {
	app := &counterWindow{snapshot: countSnapshot("2026-11-05", 1234), settings: defaultSettings()}
	compactViewWidth, compactViewHeight := app.windowSize()
	compact := ui.NewTester(app.render, compactViewWidth, compactViewHeight)
	cardApp := &counterWindow{snapshot: app.snapshot, settings: app.settings, cardView: true}
	width, height := cardApp.windowSize()
	card := ui.NewTester(cardApp.render, width, height)
	for _, dark := range []bool{false, true} {
		compact.SetDark(dark)
		card.SetDark(dark)
		got, want := compact.Image().RGBAAt(0, 0), card.Image().RGBAAt(0, 0)
		if got != want || got.A != 255 {
			t.Errorf("dark=%v: compact background = %v, want opaque card background %v", dark, got, want)
		}
	}
	app.transparentBackground = true
	compact.Frame()
	if got := compact.Image().RGBAAt(0, 0); got.A != 0 {
		t.Fatalf("transparent compact background = %v", got)
	}
	if !compact.HasText("1234") {
		t.Fatal("Token count is missing from the transparent view")
	}
}

func TestCompactCounterInteraction(t *testing.T) {
	app := &counterWindow{snapshot: countSnapshot("2026-11-05", 1234), settings: defaultSettings()}
	app.settings.ShowTokenRate = false
	width, height := app.windowSize()
	if width != compactWidth || height != compactHeight {
		t.Fatalf("single-line compact dimensions = %dx%d", width, height)
	}
	compact := ui.NewTester(app.render, width, height)
	label, ok := compact.Find("今日")
	if !ok {
		t.Fatal("today label is missing")
	}
	x, y := label.X+label.W/2, label.Y+label.H/2
	compact.Move(x, y)
	compact.Advance(time.Second)
	if compact.Cursor() == ui.CursorPointer {
		t.Error("today label still has the cursor of a button")
	}
	compact.ClickAt(x, y)
	if compact.Focused("今日") {
		t.Error("today label still takes focus on click")
	}
	if got := compact.Texts(); !slices.Equal(got, []string{"今日", "1234", "tokens"}) {
		t.Fatalf("compact view must show only the total after hover and click: %v", got)
	}
	compact.RightClickAt(x, y)
	if items := compact.Menu(); !slices.Contains(items, "卡片视图") || !slices.Contains(items, settingsTitle) {
		t.Fatalf("compact context menu is missing card view or settings: %v", items)
	}
}

func TestCompactCounterFitsAtHighDPI(t *testing.T) {
	for _, count := range []uint64{0, 2_161_342_373, 99_999_999_999_999_999, ^uint64(0)} {
		app := &counterWindow{snapshot: countSnapshot("2026-11-05", count), settings: defaultSettings()}
		width, height := app.windowSize()
		if width != compactWidth || height != compactHeightWithRate {
			t.Fatalf("two-line compact dimensions = %dx%d", width, height)
		}
		view := ui.NewTester(app.render, width, height)
		view.SetScale(1.5)
		for _, label := range []string{"今日", app.value(), "tokens", "输出 — Token/s"} {
			rect, ok := view.Find(label)
			if !ok || rect.X < 11 || rect.X+rect.W > float32(width)-11 || rect.Y < 0 || rect.Y+rect.H > float32(height) {
				t.Errorf("count %d: %q does not fit inside the compact window: %+v", count, label, rect)
			}
		}
		total, _ := view.Find(app.value())
		rate, _ := view.Find("输出 — Token/s")
		if rate.Y < total.Y+total.H || rate.X+(rate.W/2) != float32(width)/2 {
			t.Errorf("count %d: output rate should be centered below the total: total %+v, rate %+v", count, total, rate)
		}
		view.RightClickAt(rate.X+rate.W/2, rate.Y+rate.H/2)
		if items := view.Menu(); !slices.Contains(items, settingsTitle) {
			t.Errorf("count %d: the rate row should open the compact context menu: %v", count, items)
		}
	}
}

func TestCompactTextColorFollowsPreferenceAtHighDPI(t *testing.T) {
	darkCount, darkLabel := color.RGBA{0x10, 0x24, 0x37, 0xff}, color.RGBA{0x40, 0x59, 0x6d, 0xff}
	lightCount, lightLabel := color.RGBA{0xf5, 0xfb, 0xff, 0xff}, color.RGBA{0xb4, 0xc9, 0xdb, 0xff}
	for _, test := range []struct {
		name         string
		setting      int
		systemDark   bool
		count, label color.RGBA
	}{
		{"follow light system", compactTextSystem, false, darkCount, darkLabel},
		{"follow dark system", compactTextSystem, true, lightCount, lightLabel},
		{"force light text", compactTextLight, false, lightCount, lightLabel},
		{"force dark text", compactTextDark, true, darkCount, darkLabel},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := &counterWindow{snapshot: countSnapshot("2026-12-14", 12345), settings: defaultSettings(), transparentBackground: true}
			app.settings.CompactTextColor = test.setting
			width, height := app.windowSize()
			preview := ui.NewTester(app.render, width, height)
			const scale = 1.5
			preview.SetScale(scale)
			preview.SetDark(test.systemDark)
			image := preview.Image()
			for _, text := range []struct {
				label string
				ink   color.RGBA
			}{
				{app.value(), test.count},
				{"输出 — Token/s", test.label},
			} {
				rect, ok := preview.Find(text.label)
				if !ok {
					t.Fatalf("text %q is missing", text.label)
				}
				matched := false
				for y := int(rect.Y * scale); y < int((rect.Y+rect.H)*scale) && !matched; y++ {
					for x := int(rect.X * scale); x < int((rect.X+rect.W)*scale); x++ {
						if image.RGBAAt(x, y) == text.ink {
							matched = true
							break
						}
					}
				}
				if !matched {
					t.Errorf("%q did not render with the selected color %v", text.label, text.ink)
				}
			}
			if image.RGBAAt(0, 0).A != 0 {
				t.Error("the text color preference filled the transparent surface")
			}
		})
	}
}

func TestCompactRateRollsWhenTotalStopsChanging(t *testing.T) {
	snapshot := outputRateSample("2026-12-14", 3000, 2000)
	app := &counterWindow{snapshot: snapshot, settings: defaultSettings(), frameInterval: 50 * time.Millisecond}
	width, height := app.windowSize()
	preview := ui.NewTester(app.render, width, height)
	now := preview.Now()
	app.tokenRate.observe(outputRateSample(snapshot.Date, 2000, 1000), now.Add(-11*time.Second), 0)
	app.tokenRate.observe(snapshot, now.Add(-10*time.Second), 0)
	app.tokenRate.observe(snapshot, now.Add(-time.Second), 0)

	app.setSnapshot(snapshot, now, true)
	preview.Frame()
	if !preview.HasText("输出 100 Token/s") {
		t.Fatalf("an expiring rate sample should begin at the previous rate: %v", preview.Texts())
	}
	preview.Advance(time.Second)
	if !preview.HasText("输出 50 Token/s") {
		t.Fatalf("rate should animate downward while the total is unchanged: %v", preview.Texts())
	}
	preview.Advance(time.Second)
	preview.Frame()
	if !preview.HasText("输出 0 Token/s") || preview.FramePending() {
		t.Fatalf("rate should reach zero and stop drawing frames: %v", preview.Texts())
	}
}

func TestRepositoryMenuOpensSource(t *testing.T) {
	for _, layout := range []string{"card", "compact"} {
		t.Run(layout, func(t *testing.T) {
			app := &counterWindow{
				snapshot: countSnapshot("2026-11-05", 1234),
				settings: defaultSettings(),
				cardView: layout == "card",
			}
			width, height := app.windowSize()
			view := ui.NewTester(app.render, width, height)
			view.RightClickAt(float32(width)/2, float32(height)/2)
			if err := view.ChooseMenuItem("打开仓库源码"); err != nil {
				t.Fatal(err)
			}
			if got := view.OpenedURLs(); !slices.Equal(got, []string{"https://github.com/javatoai/codex-token-float"}) {
				t.Fatalf("repository menu opened %v", got)
			}
		})
	}
}

func TestCardModelTableAtHighDPI(t *testing.T) {
	root := t.TempDir()
	const log = `{"type":"turn_context","payload":{"turn_id":"astra","model":"gpt-6.3-astra"}}
{"timestamp":"2026-12-12T02:00:00Z","type":"token_usage_record","payload":{"turn_id":"astra","response_id":"priced","usage":{"total_tokens":1500,"input_tokens":1000,"cached_input_tokens":700,"cache_write_input_tokens":200,"output_tokens":500,"reasoning_output_tokens":416}}}
{"timestamp":"2026-12-12T02:00:00Z","type":"token_usage_record","payload":{"response_id":"unknown","usage":{"total_tokens":509,"input_tokens":493,"output_tokens":16}}}
`
	if err := os.WriteFile(filepath.Join(root, "models.jsonl"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot := usage.NewIndex(root).Scan(time.Date(2026, 12, 12, 2, 1, 0, 0, time.UTC), false)
	app := &counterWindow{cardView: true, snapshot: snapshot, settings: defaultSettings()}
	app.settings.GroupByModel = true
	app.settings.ConvertCNY = true
	app.settings.ShowCNY = true
	app.settings.CNYPerUSD = "7.25"
	width, height := app.windowSize()
	preview := ui.NewTester(app.render, width, height)
	preview.SetScale(1.5)
	if !preview.HasText("2009") || preview.HasText("卡片统计方式") || preview.HasText("按模型") {
		t.Fatalf("expected today's total and table without a mode selector: %v", preview.Texts())
	}
	name, hasName := preview.Find("GPT-6.3 Astra")
	unknown, hasUnknown := preview.Find("未知模型")
	if !hasName || !hasUnknown || name.X != unknown.X || name.Y >= unknown.Y {
		t.Fatalf("model names should be in the same first column: known %+v, unknown %+v", name, unknown)
	}
	rightmost := name.X + name.W
	for _, field := range []struct{ heading, value string }{
		{"总 Token", "1500"}, {"输入总量", "1000"}, {"命中缓存", "700"},
		{"未命中输入", "300"}, {"写入缓存", "200"}, {"输出总量", "500"},
		{"推理输出", "416"}, {"非推理输出", "84"},
	} {
		heading, hasHeading := preview.Find(field.heading)
		value, hasValue := preview.Find(field.value)
		if !hasHeading || !hasValue || heading.Y >= name.Y || value.X < rightmost ||
			value.X+value.W > float32(width) || value.Y+value.H > unknown.Y {
			t.Errorf("%s should head a separate numeric column: heading %+v, value %+v", field.heading, heading, value)
		}
		rightmost = value.X + value.W
	}
	amount, hasAmount := preview.Find("¥0.16")
	tokens, hasTokens := preview.Find("1500")
	if !hasAmount || !hasTokens || amount.X+amount.W != tokens.X+tokens.W || amount.Y < tokens.Y+tokens.H {
		t.Fatalf("amount should be aligned below its count: amount %+v, tokens %+v", amount, tokens)
	}

	app.settings.ShowAmount = false
	app.modelTable = nil
	preview.SetSize(app.windowSize())
	if preview.HasText("¥") || !preview.HasText("416") {
		t.Fatalf("hiding amounts should preserve the usage cells: %v", preview.Texts())
	}
}

func TestCardModelTableScrollsWithNarrowWorkArea(t *testing.T) {
	snapshot := countSnapshot("2026-12-14", 18)
	for i := range 18 {
		snapshot.Models = append(snapshot.Models, usage.ModelUsage{
			ID: fmt.Sprint(i), Name: fmt.Sprintf("Test model %02d", i+1), FormattedTotal: "1",
		})
	}
	app := &counterWindow{cardView: true, snapshot: snapshot, settings: defaultSettings()}
	app.settings.GroupByModel = true
	app.settings.ShowAmount = false
	const width, height = 440, 318
	preview := ui.NewTester(app.render, width, height)
	preview.SetScale(1.5)
	preview.Scroll(220, 175, 0, 900)
	last, ok := preview.Find("Test model 18")
	if !ok || last.Y < 100 || last.Y+last.H > height {
		t.Fatalf("last model row should scroll into view: %+v (%t)", last, ok)
	}
	preview.Scroll(220, 175, 900, 0)
	header, ok := preview.Find("非推理输出")
	if !ok || header.X < 0 || header.X+header.W > width || header.Y+header.H >= last.Y {
		t.Fatalf("last column and its header should scroll into view: %+v (%t)", header, ok)
	}
}

func TestCardModelCountsRollWhenTheOverallTotalIsUnchanged(t *testing.T) {
	before := countSnapshot("2026-12-14", 30_000)
	before.Models = []usage.ModelUsage{
		{
			ID: "astra", Name: "GPT-6.3 Astra", TotalTokens: 10_000, FormattedTotal: "1,0000",
			Breakdown: usage.Breakdown{
				InputTokens: new("8000"), CachedInputTokens: new("6500"), UncachedInputTokens: new("1500"),
				CacheWriteInputTokens: new("200"), OutputTokens: new("2000"), ReasoningOutputTokens: new("1100"),
				NonReasoningOutputTokens: new("900"),
			},
		},
		{ID: "sol", Name: "GPT-6.2 Sol", TotalTokens: 20_000, FormattedTotal: "2,0000"},
	}
	after := countSnapshot(before.Date, 30_000)
	after.Models = []usage.ModelUsage{
		{ID: "sol", Name: "GPT-6.2 Sol", TotalTokens: 14_000, FormattedTotal: "1,4000"},
		{
			ID: "astra", Name: "GPT-6.3 Astra", TotalTokens: 16_000, FormattedTotal: "1,6000",
			APICost: usage.APICost{USD: new("3.16")},
			Breakdown: usage.Breakdown{
				InputTokens: new("12000"), CachedInputTokens: new("9000"), UncachedInputTokens: new("3000"),
				CacheWriteInputTokens: new("600"), OutputTokens: new("4000"), ReasoningOutputTokens: new("2100"),
				NonReasoningOutputTokens: new("1900"),
			},
		},
	}
	app := &counterWindow{cardView: true, snapshot: before, settings: defaultSettings(), frameInterval: 50 * time.Millisecond}
	app.settings.GroupByModel = true
	width, height := app.windowSize()
	preview := ui.NewTester(app.render, width, height)
	preview.SetScale(1.5)
	app.setSnapshot(after, preview.Now(), true)
	preview.SetSize(app.windowSize())
	if !preview.HasText("1,0000") || !preview.HasText("$3.16") {
		t.Fatalf("model animation should begin at its previous count with the latest cost: %v", preview.Texts())
	}
	preview.Advance(3 * time.Second)
	for _, value := range []string{"3,0000", "1,4000", "1,3000", "1,0000", "7750", "2250", "400", "3000", "1600", "1400"} {
		if _, ok := preview.Find(value); !ok {
			t.Errorf("model table missing midpoint number %q: %v", value, preview.Texts())
		}
	}
	preview.Advance(3 * time.Second)
	preview.Frame()
	if !preview.HasText("1,6000") || !preview.HasText("1,2000") || preview.FramePending() {
		t.Fatalf("model table should settle at the latest counts: %v", preview.Texts())
	}
}

func TestDetailsFitAtHighDPI(t *testing.T) {
	message := "部分用量缺少分类明细"
	app := &counterWindow{cardView: true, settings: defaultSettings(), snapshot: usage.Snapshot{
		Status:         usage.PartialError,
		Date:           "2026-11-05",
		UpdatedAt:      "23:59:59",
		FormattedTotal: usage.FormatTokens("18446744073709551615"),
		Message:        &message,
		APICost:        usage.APICost{USD: new("922337203685477.58"), Incomplete: true},
		APICostBreakdown: usage.APICostBreakdown{
			Input:              usage.APICost{USD: new("461168601842738.79"), Incomplete: true},
			CachedInput:        usage.APICost{USD: new("100.24")},
			UncachedInput:      usage.APICost{USD: new("461168601842638.55")},
			CacheWriteInput:    usage.APICost{USD: new("0.02")},
			Output:             usage.APICost{USD: new("2.00")},
			ReasoningOutput:    usage.APICost{USD: new("0.60")},
			NonReasoningOutput: usage.APICost{USD: new("1.40")},
		},
		Breakdown: usage.Breakdown{
			InputTokens:              new("18446744073709541615"),
			CachedInputTokens:        new("17791978310692853637"),
			UncachedInputTokens:      new("654765763016687978"),
			CacheWriteInputTokens:    new("10000"),
			OutputTokens:             new("10000"),
			ReasoningOutputTokens:    new("3000"),
			NonReasoningOutputTokens: new("7000"),
			CacheHitRatePercent:      new("96.45"),
		},
	}}
	width, height := app.windowSize()
	preview := ui.NewTester(app.render, width, height)
	preview.SetScale(1.5)
	preview.SetDark(true)
	if preview.HasText("卡片统计方式") || preview.HasText("按模型") || preview.HasText("合计") {
		t.Fatalf("merged card should show the usage directly: %v", preview.Texts())
	}
	if got := preview.Image().Bounds().Dx(); got < width*3/2 || got > (width*3+1)/2 {
		t.Fatalf("render width at 150%% scaling = %d", got)
	}
	for _, label := range []string{
		app.snapshot.FormattedTotal, "缓存命中率 96.45%", "$922337203685477.58（部分）",
		"输入总量", "$461168601842738.79（部分）", "命中缓存", "$100.24",
		"未命中输入", "$461168601842638.55", "其中写入缓存", "$0.02", "输出总量", "$2.00",
		"其中推理", "$0.60", "非推理输出", "$1.40", "7000",
		message,
	} {
		rect, ok := preview.Find(label)
		if !ok || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > float32(width) || rect.Y+rect.H > float32(height) {
			t.Errorf("%q not visible within the details window: %+v", label, rect)
		}
	}
	if preview.HasText("北京时间") || preview.HasText(app.snapshot.UpdatedAt) {
		t.Fatalf("details must omit the date and refresh time: %v", preview.Texts())
	}
	tokens, hasTokens := preview.Find(app.snapshot.FormattedTotal)
	cost, hasCost := preview.Find("$922337203685477.58（部分）")
	if !hasTokens || !hasCost || cost.X < tokens.X+tokens.W || cost.Y < tokens.Y || cost.Y+cost.H > tokens.Y+tokens.H {
		t.Fatalf("total cost must sit to the right on the Token total row: tokens %+v, cost %+v", tokens, cost)
	}

	app.snapshot.Breakdown.CacheWriteInputTokens = new("0")
	app.snapshot.Breakdown.CacheHitRatePercent = nil
	preview.SetSize(app.windowSize())
	if preview.HasText("其中写入缓存") || preview.HasText("$0.02") || !preview.HasText("缓存命中率 —") {
		t.Fatalf("unexpected rows with zero cache writes and unknown rate: %v", preview.Texts())
	}
	app.snapshot.APICost = usage.APICost{Incomplete: true}
	preview.Frame()
	if !preview.HasText("$—") || preview.HasText("$922337203685477.58（部分）") {
		t.Fatalf("unavailable cost must replace the prior subtotal: %v", preview.Texts())
	}
}

func TestCardDetailsAnimateWhenTotalIsUnchanged(t *testing.T) {
	snapshot := countSnapshot("2026-11-05", 20000)
	snapshot.APICost = usage.APICost{USD: new("0.00")}
	snapshot.APICostBreakdown.Input = usage.APICost{USD: new("0.99")}
	snapshot.Breakdown = usage.Breakdown{
		InputTokens: new("9900"), CachedInputTokens: new("8000"), UncachedInputTokens: new("1900"),
		CacheWriteInputTokens: new("200"), OutputTokens: new("4100"),
		ReasoningOutputTokens: new("2300"), NonReasoningOutputTokens: new("1800"),
	}
	app := &counterWindow{snapshot: snapshot, cardView: true, settings: defaultSettings()}
	width, height := app.windowSize()
	preview := ui.NewTester(app.render, width, height)
	preview.SetScale(1.5)
	if preview.HasText("今日 API 估算") || !preview.HasText("$0.00") {
		t.Fatalf("expected the amount without a visible label: %v", preview.Texts())
	}
	input, ok := preview.Find("9900")
	if !ok {
		t.Fatal("initial input count is missing")
	}
	label, hasLabel := preview.Find("输入总量")
	amount, hasAmount := preview.Find("$0.99")
	if !hasLabel || !hasAmount || amount.X < label.X+label.W || amount.X+amount.W > input.X || amount.Y != input.Y {
		t.Fatalf("cost must sit between the label and count: label %+v, cost %+v, count %+v", label, amount, input)
	}

	snapshot.Breakdown = usage.Breakdown{
		InputTokens: new("10020"), CachedInputTokens: new("8080"), UncachedInputTokens: new("1940"),
		CacheWriteInputTokens: new("360"), OutputTokens: new("4180"),
		ReasoningOutputTokens: new("2340"), NonReasoningOutputTokens: new("1840"),
		CacheHitRatePercent: new("80.64"),
	}
	snapshot.APICost = usage.APICost{USD: new("1.86")}
	snapshot.APICostBreakdown.Input = usage.APICost{USD: new("1.25")}
	app.setSnapshot(snapshot, preview.Now(), true)
	preview.Frame()
	if !preview.HasText("$1.86") || !preview.HasText("$1.25") {
		t.Fatalf("cost should update with the snapshot: %v", preview.Texts())
	}
	if !preview.FramePending() {
		t.Fatal("a detail-only update must request animation frames")
	}

	duration := app.detailAnimations[detailInput].duration
	carry := duration * 9 / 10
	preview.Advance(carry)
	preview.Frame()
	for _, value := range []string{"1,0008", "8072", "1936", "344", "4172", "2336", "1836", "2,0000", "缓存命中率 80.64%"} {
		if !preview.HasText(value) {
			t.Errorf("missing animated text %q", value)
		}
	}
	carried, ok := preview.Find("1,0008")
	if delta := carried.X + carried.W - input.X - input.W; !ok || delta < -0.5 || delta > 0.5 {
		t.Errorf("input count moved its right edge on carry: before %+v, during %+v", input, carried)
	}

	preview.Advance(duration - carry)
	preview.Frame()
	for _, value := range []string{"1,0020", "8080", "1940", "360", "4180", "2340", "1840"} {
		if !preview.HasText(value) {
			t.Errorf("missing final count %q", value)
		}
	}
	if preview.FramePending() {
		t.Error("settled counts should stop requesting frames")
	}

	snapshot.Breakdown.InputTokens = new("10200")
	app.setSnapshot(snapshot, preview.Now(), true)
	preview.Frame()
	preview.SetPreferences(ui.Preferences{ReduceMotion: true})
	if !preview.HasText("1,0200") || preview.FramePending() {
		t.Error("reduced motion must settle the count and stop requesting frames")
	}

	app.settings.ShowAmount = false
	preview.SetSize(app.windowSize())
	for _, label := range preview.Texts() {
		if strings.HasPrefix(label, "$") {
			t.Errorf("hidden cost is still visible: %q", label)
		}
	}
	if !preview.HasText("输入总量") || !preview.HasText("1,0200") || !preview.HasText("输出总量") {
		t.Fatalf("Token breakdown is missing in the two-column view: %v", preview.Texts())
	}
	app.settings.ShowAmount = true
	preview.SetSize(app.windowSize())
	if !preview.HasText("$1.86") || !preview.HasText("$1.25") {
		t.Fatalf("the current amounts should reappear when enabled: %v", preview.Texts())
	}
}

func TestTokenViewsRollTogetherOverTheAdaptiveDuration(t *testing.T) {
	for _, layout := range []string{"card", "compact"} {
		t.Run(layout, func(t *testing.T) {
			const day = "2026-11-05"
			before := countSnapshot(day, 10_000)
			before.Breakdown.InputTokens = new("9000")
			after := countSnapshot(day, 50_000)
			after.Breakdown.InputTokens = new("45000")
			app := &counterWindow{
				snapshot: before, cardView: layout == "card", settings: defaultSettings(),
				frameInterval: softwareFrameInterval,
			}
			app.settings.RefreshSeconds = 5
			width, height := app.windowSize()
			preview := ui.NewTester(app.render, width, height)
			app.setSnapshot(after, preview.Now(), true)
			preview.Frame()
			sampleAt := 112 * softwareFrameInterval
			preview.Advance(sampleAt)
			if !preview.HasText("1,9955") {
				t.Fatalf("total should keep rolling at the scheduled frame: %v", preview.Texts())
			}
			if layout != "compact" && !preview.HasText("1,7959") {
				t.Fatalf("input count should use the same progress as the total: %v", preview.Texts())
			}
			preview.Advance(15*time.Second - sampleAt + softwareFrameInterval)
			if !preview.HasText("5,0000") || preview.FramePending() {
				t.Fatalf("total should settle at the target after fifteen seconds: %v", preview.Texts())
			}
		})
	}
}
