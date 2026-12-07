package desktop

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/internal/usage"
)

func TestCompactBackgroundMatchesCard(t *testing.T) {
	app := &counterWindow{snapshot: countSnapshot("2026-11-05", 1234), settings: defaultSettings()}
	compact := ui.NewTester(app.render, compactWidth, compactHeight)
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
	compact := ui.NewTester(app.render, compactWidth, compactHeight)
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
	if items := compact.Menu(); !slices.Contains(items, "卡片视图") {
		t.Fatalf("card view is missing from the context menu: %v", items)
	}
}

func TestCompactCounterFitsAtHighDPI(t *testing.T) {
	for _, count := range []uint64{0, 2_161_342_373, 99_999_999_999_999_999, ^uint64(0)} {
		app := &counterWindow{snapshot: countSnapshot("2026-11-05", count), settings: defaultSettings()}
		width, height := app.windowSize()
		view := ui.NewTester(app.render, width, height)
		view.SetScale(1.5)
		for _, label := range []string{"今日", app.value(), "tokens"} {
			rect, ok := view.Find(label)
			if !ok || rect.X < 11 || rect.X+rect.W > float32(width)-11 || rect.Y < 0 || rect.Y+rect.H > float32(height) {
				t.Errorf("count %d: %q does not fit inside the compact window: %+v", count, label, rect)
			}
		}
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

	app.settings.ShowUSD = false
	preview.SetSize(app.windowSize())
	for _, label := range preview.Texts() {
		if strings.HasPrefix(label, "$") {
			t.Errorf("hidden cost is still visible: %q", label)
		}
	}
	if !preview.HasText("输入总量") || !preview.HasText("1,0200") || !preview.HasText("输出总量") {
		t.Fatalf("Token breakdown is missing in the two-column view: %v", preview.Texts())
	}
	app.settings.ShowUSD = true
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
