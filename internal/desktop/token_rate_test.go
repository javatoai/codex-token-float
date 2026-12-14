package desktop

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/javatoai/codex-token-float/internal/usage"
)

func TestTokenRateUsesOutputAndTenSecondWindow(t *testing.T) {
	for _, seconds := range refreshChoices {
		t.Run(fmt.Sprintf("%ds", seconds), func(t *testing.T) {
			start := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
			var rate tokenRate
			for elapsed := 0; elapsed <= 20; elapsed += seconds {
				total := uint64(13_000 + 4000*elapsed)
				output := uint64(1000 + 82*min(elapsed, 10))
				snapshot := outputRateSample("2026-12-12", total, output)
				now := start.Add(time.Duration(elapsed) * time.Second)
				rate.observe(snapshot, now, 0)
				got, moving := rate.labelAt(now)
				if moving {
					t.Error("rate should show the exact value when animation is disabled")
				}
				switch elapsed {
				case 0:
					if got != "输出 — Token/s" {
						t.Errorf("initial sample = %q", got)
					}
				case 10:
					if got != "输出 82 Token/s" {
						t.Errorf("observed output rate = %q", got)
					}
				case 20:
					if got != "输出 0 Token/s" {
						t.Errorf("input-only growth should leave the rate idle, got %q", got)
					}
				}
			}
		})
	}
}

func TestTokenRateResetsOnInvalidOrCorrectedSamples(t *testing.T) {
	const day = "2026-12-12"
	start := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		next usage.Snapshot
	}{
		{"new day", outputRateSample("2026-12-13", 14_000, 1230)},
		{"output correction", outputRateSample(day, 14_000, 1199)},
		{"unavailable output", countSnapshot(day, 14_000)},
		{"missing directory", usage.Snapshot{Date: day, Status: usage.MissingDirectory}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rate tokenRate
			rate.observe(outputRateSample(day, 10_000, 1000), start, time.Second)
			sampledAt := start.Add(10 * time.Second)
			rate.observe(outputRateSample(day, 11_000, 1200), sampledAt, time.Second)
			if got, _ := rate.labelAt(sampledAt); got != "输出 20 Token/s" {
				t.Fatalf("expected an established output rate, got %s", got)
			}
			sampledAt = start.Add(12 * time.Second)
			rate.observe(tc.next, sampledAt, time.Second)
			if got, moving := rate.labelAt(sampledAt); got != "输出 — Token/s" || moving {
				t.Fatalf("expected fresh sampling, got %s", got)
			}
		})
	}
}

func TestTokenRateRetargetsFromVisibleRateAndFallsToZero(t *testing.T) {
	const day = "2026-12-12"
	start := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	var rate tokenRate
	sample := func(seconds int, output uint64) {
		rate.observe(outputRateSample(day, 10_000+output, output), start.Add(time.Duration(seconds)*time.Second), 2*time.Second)
	}
	check := func(seconds int, want string, active bool) {
		t.Helper()
		if got, moving := rate.labelAt(start.Add(time.Duration(seconds) * time.Second)); got != want || moving != active {
			t.Errorf("at %ds: %q (moving %t), want %q (moving %t)", seconds, got, moving, want, active)
		}
	}
	sample(0, 1000)
	sample(10, 1000)
	sample(11, 2000)
	check(12, "输出 50 Token/s", true)
	sample(12, 2100)
	check(12, "输出 50 Token/s", true)
	check(13, "输出 80 Token/s", true)
	check(14, "输出 110 Token/s", false)
	sample(22, 2100)
	check(23, "输出 55 Token/s", true)
	check(24, "输出 0 Token/s", false)
}

func outputRateSample(day string, total, output uint64) usage.Snapshot {
	snapshot := countSnapshot(day, total)
	snapshot.Breakdown.OutputTokens = new(strconv.FormatUint(output, 10))
	return snapshot
}
