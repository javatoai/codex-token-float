package usage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type DailyUsage struct {
	Date   time.Time
	Tokens uint64
}

type HistorySnapshot struct {
	Days      []DailyUsage
	Through   time.Time
	UpdatedAt time.Time
	Status    Status
	Message   string
}

type HistoryProgress struct {
	Read  int
	Total int
}

type historyResponse struct {
	at     time.Time
	tokens uint64
}

// ScanHistory reads the active and archived logs once and returns only daily
// totals. The temporary response index is independent of the live daily index.
func ScanHistory(ctx context.Context, root string, now time.Time, report func(HistoryProgress)) (HistorySnapshot, error) {
	paths, available, failed, err := historyLogs(ctx, root)
	if err != nil {
		return HistorySnapshot{}, err
	}
	progress := HistoryProgress{Total: len(paths)}
	if report != nil {
		report(progress)
	}

	result := HistorySnapshot{Through: beijingDay(now), Status: NoData}
	end := result.Through.AddDate(0, 0, 1)
	scanner := newRolloutScanner()
	defer scanner.close()
	responses := make(map[string]historyResponse)
	structured := make(map[string]bool)
	legacy := make(map[string]session)
	var incomplete bool
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return HistorySnapshot{}, err
		}
		base, _ := rolloutBase(path)
		file, err := scanFile(ctx, path, session{}, time.Time{}, scanner)
		if err != nil {
			if ctx.Err() != nil {
				return HistorySnapshot{}, ctx.Err()
			}
			failed++
		} else if summary := file.summary; summary.structured {
			structured[summary.key(base)] = true
			for _, response := range summary.responses {
				record := response.record
				if !record.at.Before(end) {
					continue
				}
				if record.responseID == "" || record.usage.Total == nil {
					incomplete = true
					continue
				}
				if previous, exists := responses[record.responseID]; !exists || record.at.Before(previous.at) {
					responses[record.responseID] = historyResponse{at: record.at, tokens: *record.usage.Total}
				}
			}
		} else if key := summary.key(base); legacy[key].summary == nil || newerLog(file, legacy[key]) {
			// Preserve the legacy summary and file version, not its read cursor.
			legacy[key] = session{info: file.info, summary: summary}
		}
		progress.Read++
		if report != nil {
			report(progress)
		}
	}

	days := make(map[string]uint64)
	for _, response := range responses {
		date := response.at.In(beijing).Format(time.DateOnly)
		days[date] = saturatingAdd(days[date], response.tokens)
	}
	endDate := end.Format(time.DateOnly)
	for key, file := range legacy {
		if structured[key] {
			continue
		}
		for date, usage := range file.summary.legacy {
			if date >= endDate {
				continue
			}
			if file.summary.forked {
				incomplete = true
				continue
			}
			incomplete = incomplete || usage.incomplete
			if usage.events > 0 {
				days[date] = saturatingAdd(days[date], usage.tokens)
			}
		}
	}
	for _, date := range slices.Sorted(maps.Keys(days)) {
		at, err := time.ParseInLocation(time.DateOnly, date, beijing)
		if err != nil {
			incomplete = true
			continue
		}
		result.Days = append(result.Days, DailyUsage{Date: at, Tokens: days[date]})
	}
	if err := ctx.Err(); err != nil {
		return HistorySnapshot{}, err
	}
	result.UpdatedAt = time.Now().In(beijing)
	switch {
	case failed > 0:
		result.Status = PartialError
		result.Message = fmt.Sprintf("%d 处日志暂时无法读取，历史统计不完整", failed)
	case !available:
		result.Status = MissingDirectory
		result.Message = "未找到 Codex 会话日志目录"
	case incomplete:
		result.Status = PartialError
		result.Message = "部分用量缺少可靠记录，历史统计不完整"
	case len(result.Days) > 0:
		result.Status = OK
	}
	return result, nil
}

func historyLogs(ctx context.Context, root string) (paths []string, available bool, failed int, err error) {
	rollouts := make(map[string]string)
	for _, directory := range []string{root, filepath.Join(filepath.Dir(root), "archived_sessions")} {
		err = fs.WalkDir(os.DirFS(directory), ".", func(relative string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if relative == "." && (errors.Is(walkErr, fs.ErrNotExist) || (walkErr == nil && !entry.IsDir())) {
				return fs.SkipAll
			}
			if walkErr != nil {
				failed++
				return nil
			}
			available = true
			path := filepath.Join(directory, filepath.FromSlash(relative))
			base, supported := rolloutBase(path)
			if entry.Type().IsRegular() && supported && (rollouts[base] == "" || base == path) {
				rollouts[base] = path
			}
			return nil
		})
		if err != nil {
			return nil, available, failed, err
		}
	}
	// Match the live index's tie-break for responses with the same timestamp.
	for _, base := range slices.Sorted(maps.Keys(rollouts)) {
		paths = append(paths, rollouts[base])
	}
	return paths, available, failed, nil
}
