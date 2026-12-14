package desktop

import (
	"context"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/assets"
	"github.com/javatoai/codex-token-float/internal/usage"
)

const (
	historyTitle     = "历史 Token 用量"
	historyWidth     = 820
	historyHeight    = 500
	historyMinWidth  = 620
	historyMinHeight = 400
)

type historyState struct {
	root   string
	window *mygo.Window
	cached usage.HistorySnapshot
	cancel context.CancelFunc
	done   <-chan struct{}
}

func (app *counterWindow) showHistory() {
	app.window.Update(func() {
		if app.quitting {
			return
		}
		history := &app.history
		if history.window != nil {
			history.window.Show()
			history.window.Focus()
			return
		}

		view := newHistoryView(history.cached)
		view.refresh = func() { history.load(view) }
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: historyTitle, Content: ui.View(view.render), Hidden: true,
			Width: historyWidth, Height: historyHeight, MinWidth: historyMinWidth, MinHeight: historyMinHeight,
			UseContentSize: true,
		})
		history.window = window
		_ = window.SetIcon(assets.Icon)
		window.OnClosed(func() {
			history.cancelScan()
			history.window = nil
		})
		if history.cached.Status == "" {
			history.load(view)
		}
		window.Center()
		window.Show()
		window.Focus()
	})
}

func (h *historyState) cancelScan() {
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
}

func (h *historyState) load(view *historyView) {
	if view.loading {
		return
	}
	view.loading = true
	view.progress = usage.HistoryProgress{}
	view.readError = ""
	window, root, previous := h.window, h.root, h.done
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	h.cancel, h.done = cancel, done

	go func() {
		defer close(done)
		// Even a close and immediate reopen must not overlap two full scans.
		if previous != nil {
			<-previous
		}
		if ctx.Err() != nil {
			return
		}
		var lastProgress time.Time
		snapshot, err := usage.ScanHistory(ctx, root, time.Now(), func(progress usage.HistoryProgress) {
			if progress.Read != progress.Total && time.Since(lastProgress) < 250*time.Millisecond {
				return
			}
			lastProgress = time.Now()
			window.Update(func() {
				if ctx.Err() == nil && h.window == window {
					view.progress = progress
				}
			})
		})
		if ctx.Err() != nil {
			return
		}
		window.Update(func() {
			if ctx.Err() != nil || h.window != window {
				return
			}
			h.cancelScan()
			view.loading = false
			if err != nil {
				view.readError = "无法读取历史用量，请刷新重试"
				return
			}
			h.cached = snapshot
			view.snapshot = snapshot
			view.rebuildSeries()
		})
	}()
}
