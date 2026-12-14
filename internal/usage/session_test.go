package usage

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type offsetReader struct {
	io.ReaderAt
	start int64
	t     *testing.T
}

func (r offsetReader) ReadAt(p []byte, off int64) (int, error) {
	r.t.Helper()
	if off < r.start {
		r.t.Fatalf("read old log content at %d, checkpoint is %d", off, r.start)
	}
	return r.ReaderAt.ReadAt(p, off)
}

func TestReadRecordsResumesFromCheckpoint(t *testing.T) {
	initial := `{"timestamp":"2026-11-05T00:01:00+08:00","type":"token_usage_record","payload":{"response_id":"first","usage":{"total_tokens":10}}}` + "\n"
	appended := initial + strings.Replace(initial, "first", "second", 1)
	reader := bufio.NewReaderSize(nil, logBufferSize)
	cursor, _, err := readRecords(t.Context(), reader, strings.NewReader(initial), int64(len(initial)), checkpoint{})
	if err != nil {
		t.Fatal(err)
	}
	file := offsetReader{ReaderAt: strings.NewReader(appended), start: cursor.offset, t: t}
	_, summary, err := readRecords(t.Context(), reader, file, int64(len(appended)), cursor)
	if err != nil || len(summary.responses) != 2 {
		t.Fatalf("expected both responses after appending, got %v, %v", summary, err)
	}
}

func TestReadLogLineSkipsOversizedUnrelatedRecords(t *testing.T) {
	ignored := `{"type":"compacted","summary":"` + strings.Repeat("x", 3*logBufferSize) + `"}` + "\n"
	file := strings.NewReader(ignored + "next\n")
	reader := bufio.NewReaderSize(file, logBufferSize)
	line, length, err := readLogLine(t.Context(), reader, file, 0)
	if err != nil || length != int64(len(ignored)) || line != nil {
		t.Fatalf("expected the unrelated line to be skipped, got %d bytes back, consumed %d: %v", len(line), length, err)
	}
	line, _, err = readLogLine(t.Context(), reader, file, length)
	if err != nil || string(line) != "next\n" {
		t.Fatalf("expected the next complete line, got %q: %v", line, err)
	}
}

func TestReadRecordsFindsUsageMarkerSplitAcrossBuffers(t *testing.T) {
	ignored := `{"type":"compacted","summary":"` + strings.Repeat("x", logBufferSize) + `"}` + "\n"
	const prefix, markerStart = `{"padding":"`, `","type":"token_usage_`
	longRecord := prefix + strings.Repeat("x", 2*logBufferSize-len(prefix)-len(markerStart)) + markerStart +
		`record","timestamp":"2026-11-05T00:01:00+08:00","payload":{"response_id":"long","usage":{"total_tokens":10}}}`
	initial := ignored + longRecord
	reader := bufio.NewReaderSize(nil, logBufferSize)
	cursor, summary, err := readRecords(t.Context(), reader, strings.NewReader(initial), int64(len(initial)), checkpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if cursor.offset != int64(len(ignored)) || len(summary.responses) != 1 || summary.responses[0].record.responseID != "long" {
		t.Fatalf("expected the unterminated usage record to be visible with its start checkpointed, got offset %d and %v", cursor.offset, summary.responses)
	}

	appended := initial + "\n" + `{"timestamp":"2026-11-05T00:02:00+08:00","type":"token_usage_record","payload":{"response_id":"next","usage":{"total_tokens":20}}}` + "\n"
	file := offsetReader{ReaderAt: strings.NewReader(appended), start: cursor.offset, t: t}
	cursor, summary, err = readRecords(t.Context(), reader, file, int64(len(appended)), cursor)
	if err != nil {
		t.Fatal(err)
	}
	if cursor.offset != int64(len(appended)) || len(summary.responses) != 2 || summary.responses[1].record.responseID != "next" {
		t.Fatalf("expected both usage records after the append, got offset %d and %v", cursor.offset, summary.responses)
	}
}

func TestCheckpointCompactsPastResponsesAcrossMidnight(t *testing.T) {
	id := "resp_" + strings.Repeat("ab", 25)
	log := `{"timestamp":"2026-11-04T23:59:00+08:00","type":"token_usage_record","payload":{"response_id":"` + id + `","usage":{"total_tokens":10}}}` + "\n" +
		`{"timestamp":"2026-11-05T00:01:00+08:00","type":"token_usage_record","payload":{"response_id":"today","usage":{"total_tokens":20}}}` + "\n"
	start := time.Date(2026, time.November, 4, 0, 0, 0, 0, beijing)
	reader := bufio.NewReaderSize(nil, logBufferSize)
	cursor, summary, err := readRecords(t.Context(), reader, strings.NewReader(log), int64(len(log)), checkpoint{start: start})
	if err != nil || len(summary.responses) != 2 {
		t.Fatalf("expected both responses before rollover: %v, %v", summary, err)
	}
	next := (session{cursor: cursor, summary: summary}).forDay(start.AddDate(0, 0, 1))
	earlier := next.cursor.earlier
	if next.cursor.offset != int64(len(log)) || len(earlier.packed) != 1 || string(earlier.packed[0][:]) != compactResponseID(id) ||
		len(next.summary.responses) != 1 || next.summary.responses[0].record.responseID != "today" {
		t.Fatalf("expected only the new day's details and the earlier response ID: %+v", next.cursor)
	}
	if len(summary.responses) != 2 || summary.responses[0].record.responseID != compactResponseID(id) {
		t.Fatal("rollover changed the previous summary")
	}
}

func TestCompactResponseIDKeepsDistinctIDs(t *testing.T) {
	id := "resp_" + strings.Repeat("ab", 25)
	compact := compactResponseID(id)
	if len(compact) >= len(id) || compact != compactResponseID(id) {
		t.Fatal("expected a smaller, stable encoding")
	}
	seen := map[string]bool{compact: true}
	for _, original := range []string{
		"resp_" + strings.Repeat("AB", 25),
		"resp_" + strings.Repeat("ab", 24) + "00",
		"resp_" + strings.Repeat("ab", 24) + "zz",
		compact,
		"\x00\x00" + compact,
	} {
		encoded := compactResponseID(original)
		if seen[encoded] {
			t.Fatalf("distinct response IDs matched after encoding: %q", original)
		}
		seen[encoded] = true
	}
}

func TestUnchangedFileReusesSummary(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "session.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	scanner := newRolloutScanner()
	defer scanner.close()
	file, err := scanFile(t.Context(), path, session{}, time.Time{}, scanner)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	reused, err := updateSession(path, info, file, time.Time{}, false, scanner)
	if err != nil || reused.summary != file.summary {
		t.Fatalf("unchanged metadata must reuse the previous summary: %v", err)
	}
}
