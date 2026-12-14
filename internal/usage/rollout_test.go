package usage_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/javatoai/codex-token-float/internal/usage"
	"github.com/klauspost/compress/zstd"
)

func writeCompressedRollout(t *testing.T, path, content string) {
	t.Helper()
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	if err := os.WriteFile(path, encoder.EncodeAll([]byte(content), nil), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryAndDailyIncludeCompressedRollouts(t *testing.T) {
	directory := t.TempDir()
	active, archive := filepath.Join(directory, "sessions"), filepath.Join(directory, "archived_sessions")
	for _, path := range []string{active, archive} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	before, today := "2026-11-30T23:59:59+08:00", "2026-12-01T00:00:01+08:00"
	long := strings.Repeat("x", 80*1024)
	archiveLog := metadata("original") + `{"type":"compacted","summary":"` + long + `"}` + "\n"
	archiveLog += `{"padding":"` + long + `",` + strings.TrimPrefix(response(before, "original", "old", 30), "{")
	archiveLog += `{"padding":"` + long + `",` + strings.TrimPrefix(response(today, "original", "new", 40), "{")
	writeCompressedRollout(t, filepath.Join(archive, "original.jsonl.zst"), strings.TrimSuffix(archiveLog, "\n"))
	writeCompressedRollout(t, filepath.Join(active, "legacy.jsonl.zst"), metadata("legacy")+cumulative(before, 0)+cumulative(today, 2))
	writeLog(t, filepath.Join(active, "copy.jsonl"), metadata("original")+response(today, "original", "old", 30))

	now := testTime(t, today)
	index := usage.NewIndex(active)
	if got := index.Scan(now, false); got.TotalTokens != "42" || got.FileCount != 3 {
		t.Fatalf("compressed daily count = %+v", got)
	}
	assertUsage(t, index.Scan(testTime(t, before), false), "30", 1, usage.OK)
	history, err := usage.ScanHistory(t.Context(), active, now, nil)
	if err != nil || history.Status != usage.OK || len(history.Days) != 2 || history.Days[0].Tokens != 30 || history.Days[1].Tokens != 42 {
		t.Fatalf("compressed history = %+v, %v", history, err)
	}
}

func TestRolloutCompressionTransitionKeepsOneCopy(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	today := "2026-12-01T12:00:00+08:00"
	now := testTime(t, today)
	path := filepath.Join(root, "rollout.jsonl")
	writeLog(t, path, response(today, "", "plain", 10))
	writeCompressedRollout(t, path+".zst", response(today, "", "compressed", 20))
	index := usage.NewIndex(root)
	if got := index.Scan(now, false); got.FileCount != 1 || got.TotalTokens != "10" {
		t.Fatalf("plain and compressed peers were counted together: %+v", got)
	}
	history, err := usage.ScanHistory(t.Context(), root, now, nil)
	if err != nil || len(history.Days) != 1 || history.Days[0].Tokens != 10 {
		t.Fatalf("plain history = %+v, %v", history, err)
	}
	// Simulate the plain file disappearing just after enumeration.
	history, err = usage.ScanHistory(t.Context(), root, now, func(progress usage.HistoryProgress) {
		if progress.Read == 0 {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err != nil || history.Status != usage.OK || len(history.Days) != 1 || history.Days[0].Tokens != 20 {
		t.Fatalf("history during compression = %+v, %v", history, err)
	}
	if got := index.Scan(now, false); got.FileCount != 1 || got.TotalTokens != "20" {
		t.Fatalf("compressed replacement lost or duplicated usage: %+v", got)
	}
}

func TestUnreadableCompressedRolloutMarksHistoryIncomplete(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	today := "2026-12-01T12:00:00+08:00"
	now := testTime(t, today)
	writeLog(t, filepath.Join(root, "plain.jsonl"), response(today, "", "plain", 10))
	path := filepath.Join(root, "rollout.jsonl.zst")
	writeLog(t, path, "truncated zstandard frame")
	history, err := usage.ScanHistory(t.Context(), root, now, nil)
	if err != nil || history.Status != usage.PartialError || len(history.Days) != 1 || history.Days[0].Tokens != 10 {
		t.Fatalf("partially readable history = %+v, %v", history, err)
	}
	index := usage.NewIndex(root)
	assertUsage(t, index.Scan(now, false), "10", 1, usage.PartialError)
	writeCompressedRollout(t, path, response(today, "", "compressed", 20))
	assertUsage(t, index.Scan(now, false), "30", 2, usage.OK)
}
