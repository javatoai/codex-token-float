package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLoadSettingsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	defaults := desktopSettings{RefreshSeconds: 2, ShowAmount: true, ShowTokenRate: true, AnimateCounts: true}
	if got := loadSettings(path); got != defaults {
		t.Fatalf("defaults = %+v, want %+v", got, defaults)
	}
	for _, test := range []struct {
		name, contents string
		want           desktopSettings
	}{
		{"malformed", `{"refreshSeconds":5,`, defaults},
		{"invalid interval", `{"refreshSeconds":3,"showUSD":false}`, desktopSettings{RefreshSeconds: 2, ShowTokenRate: true, AnimateCounts: true}},
		{"absent visibility", `{"refreshSeconds":1}`, desktopSettings{RefreshSeconds: 1, ShowAmount: true, ShowTokenRate: true, AnimateCounts: true}},
		{"invalid saved rate", `{"convertCNY":true,"cnyPerUSD":"0"}`, defaults},
		{"invalid text color with legacy rate visibility", `{"compactTextColor":9,"showOutputRate":false}`, desktopSettings{RefreshSeconds: 2, ShowAmount: true, AnimateCounts: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(test.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := loadSettings(path); got != test.want {
				t.Fatalf("loaded %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestSettingsViewValidatesAndSavesAtHighDPI(t *testing.T) {
	view := newSettingsView(defaultSettings())
	var saved desktopSettings
	view.save = func(next desktopSettings) { saved = next }
	preview := ui.NewTester(view.render, settingsWidth, settingsHeight)
	preview.SetScale(1.5)
	for _, label := range []string{"启用人民币换算", "保存"} {
		if err := preview.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if saved.ConvertCNY || !preview.HasText("请输入大于 0 的小数汇率") {
		t.Fatalf("an empty rate should keep the settings open: %v", preview.Texts())
	}
	if err := preview.Click("每美元折合人民币"); err != nil {
		t.Fatal(err)
	}
	preview.Type("7.25")
	for _, label := range []string{"5 秒", "按模型", "弹框显示输出速率", "浅色", "数字滚动动画", "保存"} {
		if err := preview.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if !saved.ConvertCNY || saved.CNYPerUSD != "7.25" || saved.RefreshSeconds != 5 || !saved.GroupByModel ||
		saved.ShowTokenRate || saved.AnimateCounts || saved.CompactTextColor != compactTextLight {
		t.Fatalf("unexpected settings submitted: %+v", saved)
	}
	for _, label := range []string{"弹框文字颜色", "跟随系统", "深色", "浅色", "显示金额", "启用人民币换算", "每美元折合人民币", "显示币种", "保存"} {
		rect, ok := preview.Find(label)
		if !ok || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > settingsWidth || rect.Y+rect.H > settingsHeight {
			t.Errorf("%q does not fit at 150%% scaling: %+v", label, rect)
		}
	}
}

func TestSaveSettingsReplacesPreviousSelection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	for _, next := range []desktopSettings{
		{RefreshSeconds: 5, ShowTokenRate: true, CompactTextColor: compactTextLight, GroupByModel: true, ConvertCNY: true, ShowCNY: true, CNYPerUSD: "7.25"},
		{RefreshSeconds: 1, ShowAmount: true, AnimateCounts: true, CompactTextColor: compactTextDark, CNYPerUSD: "7.25"},
	} {
		if err := saveSettings(path, next); err != nil {
			t.Fatal(err)
		}
		if got := loadSettings(path); got != next {
			t.Fatalf("loaded %+v, want %+v", got, next)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("unexpected files after saving settings: %v, %v", entries, err)
	}
}
