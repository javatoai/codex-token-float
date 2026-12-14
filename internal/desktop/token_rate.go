package desktop

import (
	"slices"
	"strconv"
	"time"

	"github.com/javatoai/codex-token-float/internal/usage"
)

const tokenRateWindowSeconds = 10
const tokenRateWindow = tokenRateWindowSeconds * time.Second

type tokenIncrement struct {
	at     time.Time
	tokens uint64
}

type tokenRate struct {
	date         string
	start, last  time.Time
	output       uint64
	increments   []tokenIncrement
	windowTokens uint64
	ready        bool
	animation    countAnimation
}

func (r *tokenRate) observe(snapshot usage.Snapshot, now time.Time, duration time.Duration) {
	if !hasTotal(snapshot) || snapshot.Breakdown.OutputTokens == nil {
		*r = tokenRate{}
		return
	}
	output, err := strconv.ParseUint(*snapshot.Breakdown.OutputTokens, 10, 64)
	if err != nil {
		*r = tokenRate{}
		return
	}
	if r.start.IsZero() || snapshot.Date != r.date || output < r.output || now.Before(r.last) || now.Sub(r.last) > tokenRateWindow {
		*r = tokenRate{date: snapshot.Date, start: now, last: now, output: output}
		return
	}
	if output > r.output {
		r.increments = append(r.increments, tokenIncrement{at: now, tokens: output - r.output})
	}
	r.output, r.last = output, now
	cutoff := now.Add(-tokenRateWindow)
	expired := 0
	for expired < len(r.increments) && !r.increments[expired].at.After(cutoff) {
		expired++
	}
	r.increments = slices.Delete(r.increments, 0, expired)
	if now.Sub(r.start) < tokenRateWindow {
		return
	}
	var tokens uint64
	for _, increment := range r.increments {
		tokens += increment.tokens
	}
	if !r.ready || duration <= 0 {
		r.windowTokens, r.animation = tokens, countAnimation{}
	} else if tokens != r.windowTokens {
		r.animateTo(tokens, now, duration)
	}
	r.ready = true
}

func (r *tokenRate) animateTo(tokens uint64, now time.Time, duration time.Duration) {
	from := r.windowTokens
	if value, moving := r.animation.valueAt(now); moving {
		from = value
	}
	r.windowTokens, r.animation = tokens, countAnimation{}
	if tokens != from {
		r.animation = countAnimation{from: from, to: tokens, started: now, duration: duration}
	}
}

func (r *tokenRate) retime(now time.Time, duration time.Duration) {
	if _, moving := r.animation.valueAt(now); moving {
		r.animateTo(r.windowTokens, now, duration)
	}
}

func (r *tokenRate) labelAt(now time.Time) (string, bool) {
	if !r.ready {
		return "输出 — Token/s", false
	}
	tokens, moving := r.animation.valueAt(now)
	if !moving {
		tokens = r.windowTokens
	}
	value := usage.FormatTokens(strconv.FormatUint(tokens/tokenRateWindowSeconds, 10))
	if tenths := tokens % tokenRateWindowSeconds; tenths != 0 {
		value += "." + strconv.FormatUint(tenths, 10)
	}
	return "输出 " + value + " Token/s", moving
}
