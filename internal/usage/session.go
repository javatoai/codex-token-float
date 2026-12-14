package usage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"os"
	"strings"
	"time"
)

const (
	sessionMeta          = "session_meta"
	turnContext          = "turn_context"
	responseUsage        = "token_usage_record"
	tokenCount           = "token_count"
	logBufferSize        = 32 * 1024
	markerOverlap        = max(len(sessionMeta), len(turnContext), len(responseUsage), len(tokenCount)) + 1
	packedResponsePrefix = "\x00r"
	responseIDHexDigits  = 50
)

type packedResponseID [len(packedResponsePrefix) + responseIDHexDigits/2]byte

type logRecord struct {
	kind       string
	at         time.Time
	threadID   string
	turnID     string
	model      string
	forked     bool
	responseID string
	usage      tokenUsage
}

func (r logRecord) day() string {
	return r.at.In(beijing).Format(time.DateOnly)
}

func hasRecordMarker(line []byte, includeLegacy bool) bool {
	return bytes.Contains(line, []byte(`"`+sessionMeta+`"`)) ||
		bytes.Contains(line, []byte(`"`+responseUsage+`"`)) ||
		bytes.Contains(line, []byte(`"`+turnContext+`"`)) ||
		includeLegacy && bytes.Contains(line, []byte(`"`+tokenCount+`"`))
}

type logEntry struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   struct {
		Type       string     `json:"type"`
		ID         string     `json:"id"`
		ForkedFrom string     `json:"forked_from_id"`
		ThreadID   string     `json:"thread_id"`
		TurnID     string     `json:"turn_id"`
		Model      string     `json:"model"`
		ResponseID string     `json:"response_id"`
		Usage      tokenUsage `json:"usage"`
		Info       *struct {
			Cumulative tokenUsage `json:"total_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

func (entry *logEntry) parse(line []byte, includeLegacy bool) (logRecord, bool) {
	if !hasRecordMarker(line, includeLegacy) {
		return logRecord{}, false
	}
	*entry = logEntry{}
	if err := json.Unmarshal(line, entry); err != nil {
		return logRecord{}, false
	}
	p := entry.Payload
	if entry.Type == sessionMeta {
		return logRecord{kind: sessionMeta, threadID: p.ID, forked: p.ForkedFrom != ""}, true
	}
	if entry.Type == turnContext {
		model := strings.ToLower(strings.TrimSpace(p.Model))
		return logRecord{kind: turnContext, turnID: p.TurnID, model: model}, p.TurnID != "" && model != ""
	}
	if entry.Timestamp.IsZero() {
		return logRecord{}, false
	}
	switch {
	case entry.Type == responseUsage:
		return logRecord{
			kind: responseUsage, at: entry.Timestamp, threadID: p.ThreadID,
			turnID: p.TurnID, responseID: compactResponseID(p.ResponseID), usage: p.Usage,
		}, true
	case includeLegacy && entry.Type == "event_msg" && p.Type == tokenCount && p.Info != nil:
		return logRecord{kind: tokenCount, at: entry.Timestamp, usage: p.Info.Cumulative}, true
	default:
		return logRecord{}, false
	}
}

// Usual response IDs are 25 bytes written as lowercase hexadecimal. Keep
// their binary form for exact deduplication and retain other IDs as text.
func compactResponseID(id string) string {
	const prefix = "resp_"
	if strings.HasPrefix(id, "\x00") {
		// Escape text IDs that could otherwise match the binary prefix.
		return "\x00\x00" + id
	}
	if len(id) != len(prefix)+responseIDHexDigits || !strings.HasPrefix(id, prefix) {
		return id
	}
	suffix := id[len(prefix):]
	if strings.ContainsAny(suffix, "ABCDEF") {
		return id
	}
	var packed packedResponseID
	copy(packed[:], packedResponsePrefix)
	if _, err := hex.Decode(packed[len(packedResponsePrefix):], []byte(suffix)); err != nil {
		return id
	}
	return string(packed[:])
}

type session struct {
	info    fs.FileInfo
	tail    []byte
	cursor  checkpoint
	summary *fileSummary
	retry   bool
}

func (s session) forDay(start time.Time) session {
	if s.cursor.advanceDay(start) {
		s.summary = s.cursor.summarize()
	}
	return s
}

func scanFile(ctx context.Context, path string, previous session, start time.Time, scanner *rolloutScanner) (session, error) {
	file, err := openRollout(path)
	if err != nil {
		return session{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return session{}, err
	}
	if !info.Mode().IsRegular() {
		return session{}, fs.ErrInvalid
	}
	if sameFileVersion(previous.info, info) {
		return previous.forDay(start), nil
	}
	if strings.HasSuffix(file.Name(), compressedSuffix) {
		return scanner.compressed(ctx, file, info, start)
	}
	size := info.Size()
	var cursor checkpoint
	if previous.info != nil && previous.tail != nil && size > previous.info.Size() && os.SameFile(previous.info, info) {
		// A truncate-and-rewrite can grow past the last observed size.
		oldTail, err := readTail(file, previous.info.Size())
		if err != nil {
			return session{}, err
		}
		if bytes.Equal(oldTail, previous.tail) {
			cursor = previous.cursor
		}
	}
	cursor.advanceDay(start)
	tail, err := readTail(file, size)
	if err != nil {
		return session{}, err
	}
	cursor, summary, err := readRecords(ctx, scanner.lines, file, size, cursor)
	if err != nil {
		return session{}, err
	}
	return session{info: info, tail: tail, cursor: cursor, summary: summary}, nil
}

func readRecords(ctx context.Context, reader *bufio.Reader, file io.ReaderAt, size int64, cursor checkpoint) (checkpoint, *fileSummary, error) {
	reader.Reset(io.NewSectionReader(file, cursor.offset, size-cursor.offset))
	return readRecordStream(ctx, reader, file, size, cursor)
}

func readRecordStream(ctx context.Context, reader *bufio.Reader, file io.ReaderAt, size int64, cursor checkpoint) (checkpoint, *fileSummary, error) {
	cursor.pending = nil
	// Leave the previous totals intact if the file changes during this read.
	cursor.legacy.days = maps.Clone(cursor.legacy.days)
	var entry logEntry
	for {
		line, length, err := readLogLine(ctx, reader, file, cursor.offset)
		if err == io.EOF {
			if size >= 0 && cursor.offset+length != size {
				return checkpoint{}, nil, io.ErrUnexpectedEOF
			}
			// Show a valid final line immediately, but keep its start as the
			// checkpoint. The next append can complete or replace that line.
			if record, ok := entry.parse(line, !cursor.structured); ok {
				cursor.pending = &record
			}
			return cursor, cursor.summarize(), nil
		}
		if err != nil {
			return checkpoint{}, nil, err
		}
		if record, ok := entry.parse(line, !cursor.structured); ok {
			cursor.add(record)
		}
		cursor.offset += length
	}
}

// readLogLine returns a borrowed slice for short lines. It skips long lines
// without a usage marker and rereads just the candidates for JSON decoding.
func readLogLine(ctx context.Context, reader *bufio.Reader, file io.ReaderAt, offset int64) ([]byte, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	fragment, err := reader.ReadSlice('\n')
	length := int64(len(fragment))
	if err != bufio.ErrBufferFull {
		return fragment, length, err
	}

	relevant := hasRecordMarker(fragment, true)
	for err == bufio.ErrBufferFull {
		if err := ctx.Err(); err != nil {
			return nil, length, err
		}
		// Keep enough bytes to find a quoted marker split between fragments.
		var boundary [2 * markerOverlap]byte
		if !relevant {
			copy(boundary[:markerOverlap], fragment[len(fragment)-markerOverlap:])
		}
		fragment, err = reader.ReadSlice('\n')
		length += int64(len(fragment))
		if !relevant {
			head := copy(boundary[markerOverlap:], fragment)
			relevant = hasRecordMarker(fragment, true) || hasRecordMarker(boundary[:markerOverlap+head], true)
		}
	}
	if !relevant || (err != nil && err != io.EOF) {
		return nil, length, err
	}

	line := make([]byte, length)
	n, readErr := file.ReadAt(line, offset)
	if readErr != nil && readErr != io.EOF {
		return nil, length, readErr
	}
	if n != len(line) {
		return nil, length, io.ErrUnexpectedEOF
	}
	return line, length, err
}

func readTail(file *os.File, end int64) ([]byte, error) {
	data := make([]byte, min(end, 128))
	_, err := file.ReadAt(data, end-int64(len(data)))
	return data, err
}
