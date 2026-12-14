package desktop

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/assets"
)

const (
	settingsTitle  = "设置"
	settingsWidth  = 412
	settingsHeight = 424
)

var refreshLabels = [...]string{"1 秒", "2 秒", "5 秒"}

type settingsView struct {
	draft                       desktopSettings
	refresh, grouping, currency int
	message                     string
	save                        func(desktopSettings)
	cancel                      func()
}

func newSettingsView(settings desktopSettings) *settingsView {
	view := &settingsView{draft: settings, refresh: slices.Index(refreshChoices[:], settings.RefreshSeconds)}
	if settings.GroupByModel {
		view.grouping = 1
	}
	if settings.ShowCNY {
		view.currency = 1
	}
	return view
}

func (app *counterWindow) showSettings() {
	app.window.Update(func() {
		if app.quitting {
			return
		}
		if app.settingsWindow != nil {
			app.settingsWindow.Show()
			app.settingsWindow.Focus()
			return
		}
		initial := app.settings
		view := newSettingsView(initial)
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: settingsTitle, Width: settingsWidth, Height: settingsHeight, UseContentSize: true,
			Hidden: true, DisableResize: true, DisableMaximize: true, DisableFullScreen: true,
			Parent: app.window, Content: ui.View(view.render),
		})
		app.settingsWindow = window
		_ = window.SetIcon(assets.Icon)
		window.OnClosed(func() { app.settingsWindow = nil })
		view.cancel = window.Close
		view.save = func(next desktopSettings) {
			window.Update(func() {
				if app.quitting || app.settingsWindow != window {
					return
				}
				// Keep intervening shortcut changes when their fields were left alone.
				if next.RefreshSeconds == initial.RefreshSeconds {
					next.RefreshSeconds = app.settings.RefreshSeconds
				}
				if next.ShowAmount == initial.ShowAmount {
					next.ShowAmount = app.settings.ShowAmount
				}
				if err := app.applySettings(next); err != nil {
					view.message = "无法保存设置，请重试"
					return
				}
				window.Close()
			})
		}
		window.Center()
		window.Show()
		window.Focus()
	})
}

func (v *settingsView) render(c *ui.Context) {
	theme := c.Theme()
	c.Root().Background(theme.Surface)
	ui.Column(c).Fill().Padding(16, 20).Gap(12).FontSize(13).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(10).PaddingEnd(6).Children(func() {
				ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "刷新频率")
					ui.Segmented(c, &v.refresh, refreshLabels[:]...).Label("刷新频率")
				})
				ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "卡片统计方式")
					ui.Segmented(c, &v.grouping, "合计", "按模型").Label("卡片统计方式")
				})
				ui.Checkbox(c, &v.draft.ShowTokenRate, "弹框显示输出速率")
				ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "弹框文字颜色")
					ui.Segmented(c, &v.draft.CompactTextColor, "跟随系统", "深色", "浅色").Label("弹框文字颜色")
				})
				ui.Checkbox(c, &v.draft.AnimateCounts, "数字滚动动画")
				ui.Box(c).Height(1).Background(theme.Border)
				ui.Checkbox(c, &v.draft.ShowAmount, "显示金额")
				if ui.Checkbox(c, &v.draft.ConvertCNY, "启用人民币换算").Changed() {
					v.message = ""
				}
				if v.draft.ConvertCNY {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, "1 美元 =")
						if ui.TextInput(c, &v.draft.CNYPerUSD).Label("每美元折合人民币").Width(96).Changed() {
							v.message = ""
						}
						ui.Text(c, "人民币")
					})
					ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "显示币种")
						ui.Segmented(c, &v.currency, "美元", "人民币").Label("显示币种")
					})
				}
			})
		})
		if v.message != "" {
			ui.Text(c, v.message).Wrap()
		}
		ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
			if ui.Button(c, "取消").Clicked() && v.cancel != nil {
				v.cancel()
			}
			if ui.PrimaryButton(c, "保存").Clicked() {
				v.submit()
			}
		})
	})
}

func (v *settingsView) submit() {
	next := v.draft
	next.RefreshSeconds = refreshChoices[v.refresh]
	next.GroupByModel = v.grouping == 1
	next.ShowCNY = v.currency == 1
	next.CNYPerUSD = strings.TrimSpace(next.CNYPerUSD)
	if parseExchangeRate(next.CNYPerUSD) == nil {
		if next.ConvertCNY {
			v.message = "请输入大于 0 的小数汇率"
			return
		}
		next.CNYPerUSD = ""
	}
	if v.save != nil {
		v.save(next)
	}
}
