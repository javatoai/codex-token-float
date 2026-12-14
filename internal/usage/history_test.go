package usage_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/javatoai/codex-token-float/internal/usage"
)

func TestHistoryDeduplicatesAndMatchesTheLiveDay(t *testing.T) {
	home := t.TempDir()
	active, archive := filepath.Join(home, "sessions"), filepath.Join(home, "archived_sessions")
	for _, directory := range []string{active, archive} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	sunday, monday, tuesday := "2026-11-29T15:59:59Z", "2026-11-29T16:00:00Z", "2026-11-30T16:00:00Z"
	now := testTime(t, "2026-12-01T12:00:00+08:00")
	packedID := "resp_" + strings.Repeat("ab", 25)
	writeLog(t, filepath.Join(archive, "original.jsonl"), metadata("parent")+
		response(sunday, "parent", packedID, 100)+response(monday, "parent", "shared", 25))
	writeLog(t, filepath.Join(active, "copy.jsonl"), metadata("parent")+
		response(tuesday, "parent", packedID, 900)+response(tuesday, "parent", "shared", 900)+
		response(tuesday, "parent", "today", 20)+response("2026-12-02T00:00:00+08:00", "parent", "future", 700))
	writeLog(t, filepath.Join(active, "fork.jsonl"), response(sunday, "parent", "own", 500)+metadata("child")+
		response(tuesday, "parent", "inherited", 500)+response(tuesday, "child", "own", 17))
	writeLog(t, filepath.Join(archive, "superseded.jsonl"), metadata("parent")+cumulative(sunday, 0)+cumulative(tuesday, 500))
	oldLegacy := filepath.Join(archive, "legacy-copy.jsonl")
	writeLog(t, oldLegacy, metadata("legacy")+cumulative(sunday, 0)+cumulative(tuesday, 600))
	if err := os.Chtimes(oldLegacy, time.Unix(1, 0), time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	writeLog(t, filepath.Join(active, "legacy.jsonl"), metadata("legacy")+cumulative(sunday, 100)+
		cumulative(monday, 125)+cumulative(tuesday, 20)+cumulative("2026-12-01T00:01:00+08:00", 33))

	history, err := usage.ScanHistory(t.Context(), active, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if history.Status != usage.PartialError || history.Message == "" || len(history.Days) != 3 {
		t.Fatalf("unexpected history: %+v", history)
	}
	for i, want := range []uint64{100, 50, 50} {
		day := history.Days[i]
		expectedDate := now.AddDate(0, 0, i-2).Format(time.DateOnly)
		if day.Date.Format(time.DateOnly) != expectedDate || day.Tokens != want {
			t.Errorf("day %d = %+v, want %s with %d tokens", i, day, expectedDate, want)
		}
		live := usage.NewIndex(active).Scan(day.Date, false)
		if live.TotalTokens != strconv.FormatUint(day.Tokens, 10) {
			t.Errorf("%s: live = %s, history = %d", live.Date, live.TotalTokens, day.Tokens)
		}
	}
}

func TestHistorySeriesCalendarBoundariesAndRangeTotals(t *testing.T) {
	date := func(day string) time.Time { return testTime(t, day+"T00:00:00+08:00") }
	snapshot := usage.HistorySnapshot{
		Through: date("2026-12-09"),
		Days: []usage.DailyUsage{
			{Date: date("2025-12-29"), Tokens: 1},
			{Date: date("2026-01-01"), Tokens: 2},
			{Date: date("2026-09-10"), Tokens: 4},
			{Date: date("2026-11-09"), Tokens: 8},
			{Date: date("2026-11-10"), Tokens: 16},
			{Date: date("2026-11-30"), Tokens: 32},
			{Date: date("2026-12-01"), Tokens: 64},
			{Date: date("2026-12-09"), Tokens: 128},
		},
	}
	for _, scope := range []struct {
		rangeChoice usage.HistoryRange
		first       string
		total       uint64
	}{
		{usage.HistoryAll, "2025-12-29", 255},
		{usage.HistoryLast30Days, "2026-11-10", 240},
		{usage.HistoryLast90Days, "2026-09-11", 248},
		{usage.HistoryLast12Months, "2026-01-01", 254},
	} {
		for _, period := range []usage.HistoryPeriod{usage.HistoryDay, usage.HistoryWeek, usage.HistoryMonth} {
			points, total := snapshot.Series(period, scope.rangeChoice)
			if total != scope.total || !points[0].First.Equal(date(scope.first)) || !points[len(points)-1].Last.Equal(snapshot.Through) {
				t.Errorf("period %d, range %d: expected %d tokens from %s through %s", period, scope.rangeChoice, scope.total, scope.first, snapshot.Through)
			}
		}
	}
	days, _ := snapshot.Series(usage.HistoryDay, usage.HistoryLast30Days)
	if len(days) != 30 || days[1].Tokens != 0 || !days[1].First.Equal(date("2026-11-11")) {
		t.Fatalf("expected a zero-filled daily series, got %v", days)
	}
	weeks, _ := snapshot.Series(usage.HistoryWeek, usage.HistoryLast30Days)
	if !slices.EqualFunc(weeks, []usage.HistoryPoint{
		{First: date("2026-11-10"), Last: date("2026-11-15"), Tokens: 16},
		{First: date("2026-11-16"), Last: date("2026-11-22")},
		{First: date("2026-11-23"), Last: date("2026-11-29")},
		{First: date("2026-11-30"), Last: date("2026-12-06"), Tokens: 96},
		{First: date("2026-12-07"), Last: date("2026-12-09"), Tokens: 128},
	}, func(got, want usage.HistoryPoint) bool {
		return got.First.Equal(want.First) && got.Last.Equal(want.Last) && got.Tokens == want.Tokens
	}) {
		t.Errorf("unexpected Monday-based weeks: %v", weeks)
	}
	months, _ := snapshot.Series(usage.HistoryMonth, usage.HistoryLast12Months)
	if len(months) != 12 || !months[10].First.Equal(date("2026-11-01")) || months[10].Tokens != 56 || months[11].Tokens != 192 {
		t.Errorf("unexpected calendar months: %v", months)
	}
}

func TestRecentHistoryStartsAtBeijingMidnight(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	writeLog(t, filepath.Join(root, "recent.jsonl"),
		response("2026-11-25T15:59:59Z", "recent", "before14", 1)+
			response("2026-11-25T16:00:00Z", "recent", "start14", 2)+
			response("2026-12-02T15:59:59Z", "recent", "before7", 4)+
			response("2026-12-02T16:00:00Z", "recent", "start7", 8)+
			response("2026-12-06T15:59:59Z", "recent", "before3", 16)+
			response("2026-12-06T16:00:00Z", "recent", "start3", 32)+
			response("2026-12-09T09:00:00+08:00", "recent", "today", 64))
	now := testTime(t, "2026-12-09T13:00:00+08:00")
	snapshot, err := usage.ScanHistory(t.Context(), root, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range []struct {
		scope usage.HistoryRange
		days  int
		first string
		total uint64
	}{
		{usage.HistoryLast3Days, 3, "2026-12-07T00:00:00+08:00", 96},
		{usage.HistoryLast7Days, 7, "2026-12-03T00:00:00+08:00", 120},
		{usage.HistoryLast14Days, 14, "2026-11-26T00:00:00+08:00", 126},
	} {
		points, total := snapshot.Series(usage.HistoryDay, choice.scope)
		if len(points) != choice.days || total != choice.total {
			t.Fatalf("last %d days: got %d points, %d tokens", choice.days, len(points), total)
		}
		if points[0].First.Format(time.RFC3339) != choice.first || points[choice.days-1].Last.Format(time.DateOnly) != "2026-12-09" {
			t.Fatalf("last %d days: wrong Beijing boundaries %+v through %+v", choice.days, points[0], points[choice.days-1])
		}
	}
}

func TestHistoryDistinguishesEmptyMissingAndPartialLogs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	now := testTime(t, "2026-12-01T12:00:00+08:00")
	for _, status := range []usage.Status{usage.MissingDirectory, usage.NoData} {
		got, err := usage.ScanHistory(t.Context(), root, now, nil)
		if err != nil || got.Status != status || len(got.Days) != 0 {
			t.Fatalf("expected %s, got %+v, %v", status, got, err)
		}
		if status == usage.MissingDirectory {
			if err := os.Mkdir(root, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	writeLog(t, filepath.Join(root, "a.jsonl"), response(now.Format(time.RFC3339), "a", "a", 10))
	disappearing := filepath.Join(root, "b.jsonl")
	writeLog(t, disappearing, response(now.Format(time.RFC3339), "b", "b", 20))
	got, err := usage.ScanHistory(t.Context(), root, now, func(progress usage.HistoryProgress) {
		if progress.Read == 0 {
			if err := os.Remove(disappearing); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err != nil || got.Status != usage.PartialError || got.Message == "" || len(got.Days) != 1 || got.Days[0].Tokens != 10 {
		t.Fatalf("expected the confirmed portion of the history, got %+v, %v", got, err)
	}
}

func TestHistoryScanStopsWhenCanceled(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	now := testTime(t, "2026-12-01T12:00:00+08:00")
	for _, id := range []string{"a", "b"} {
		writeLog(t, filepath.Join(root, id+".jsonl"), response(now.Format(time.RFC3339), id, id, 10))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var updates []usage.HistoryProgress
	got, err := usage.ScanHistory(ctx, root, now, func(progress usage.HistoryProgress) {
		updates = append(updates, progress)
		if progress.Read == 1 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || len(got.Days) != 0 || !slices.Equal(updates, []usage.HistoryProgress{{Total: 2}, {Read: 1, Total: 2}}) {
		t.Fatalf("cancel did not stop the scan: %+v, %v, %v", got, err, updates)
	}
}
