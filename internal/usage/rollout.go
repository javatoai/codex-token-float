package usage

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

const compressedSuffix = ".zst"

// The plain and compressed forms are two representations of one rollout.
func rolloutBase(path string) (string, bool) {
	base := strings.TrimSuffix(path, compressedSuffix)
	return base, strings.HasSuffix(base, ".jsonl")
}

func openRollout(path string) (*os.File, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		base, _ := rolloutBase(path)
		other := base
		if base == path {
			other = base + compressedSuffix
		}
		return os.Open(other)
	}
	return file, err
}

type rolloutScanner struct {
	lines   *bufio.Reader
	decoder *zstd.Decoder
	replay  *zstd.Decoder
}

func newRolloutScanner() *rolloutScanner {
	return &rolloutScanner{lines: bufio.NewReaderSize(nil, logBufferSize)}
}

func (s *rolloutScanner) close() {
	for _, decoder := range []*zstd.Decoder{s.decoder, s.replay} {
		if decoder != nil {
			decoder.Close()
		}
	}
}

func resetRolloutDecoder(decoder **zstd.Decoder, input io.Reader) error {
	if *decoder != nil {
		return (*decoder).Reset(input)
	}
	var err error
	*decoder, err = zstd.NewReader(input, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	return err
}

func (s *rolloutScanner) compressed(ctx context.Context, file *os.File, info fs.FileInfo, start time.Time) (session, error) {
	size := info.Size()
	if err := resetRolloutDecoder(&s.decoder, io.NewSectionReader(file, 0, size)); err != nil {
		return session{}, err
	}
	s.lines.Reset(s.decoder)
	replay := &compressedReplay{ctx: ctx, file: file, size: size, decoder: &s.replay}
	_, summary, err := readRecordStream(ctx, s.lines, replay, -1, checkpoint{start: start})
	if err != nil {
		return session{}, err
	}
	// A changed compressed file is decoded afresh. Only the summary and its
	// cutoff are needed while the version stays the same.
	return session{info: info, cursor: checkpoint{start: start}, summary: summary}, nil
}

// readLogLine rereads only oversized candidate lines. Their offsets normally
// increase, so a second forward decoder can recover them without buffering
// oversized unrelated lines or repeatedly decoding the prefix of the file.
type compressedReplay struct {
	ctx      context.Context
	file     *os.File
	size     int64
	decoder  **zstd.Decoder
	position int64
	started  bool
}

func (r *compressedReplay) ReadAt(p []byte, offset int64) (int, error) {
	if !r.started || offset < r.position {
		if err := resetRolloutDecoder(r.decoder, io.NewSectionReader(r.file, 0, r.size)); err != nil {
			return 0, err
		}
		r.position, r.started = 0, true
	}
	n, err := io.CopyN(io.Discard, r, offset-r.position)
	r.position += n
	if err != nil {
		return 0, err
	}
	read, err := io.ReadFull(r, p)
	r.position += int64(read)
	return read, err
}

func (r *compressedReplay) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return (*r.decoder).Read(p)
}
