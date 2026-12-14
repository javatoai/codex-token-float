package usage

import (
	"sort"
	"time"
)

type HistoryPeriod int

const (
	HistoryDay HistoryPeriod = iota
	HistoryWeek
	HistoryMonth
)

type HistoryRange int

const (
	HistoryAll HistoryRange = iota
	HistoryLast3Days
	HistoryLast7Days
	HistoryLast14Days
	HistoryLast30Days
	HistoryLast90Days
	HistoryLast12Months
)

type HistoryPoint struct {
	First  time.Time
	Last   time.Time
	Tokens uint64
}

func (s HistorySnapshot) Series(period HistoryPeriod, scope HistoryRange) ([]HistoryPoint, uint64) {
	if len(s.Days) == 0 {
		return nil, 0
	}
	first, last := s.Days[0].Date, s.Through
	switch scope {
	case HistoryLast3Days:
		first = last.AddDate(0, 0, -2)
	case HistoryLast7Days:
		first = last.AddDate(0, 0, -6)
	case HistoryLast14Days:
		first = last.AddDate(0, 0, -13)
	case HistoryLast30Days:
		first = last.AddDate(0, 0, -29)
	case HistoryLast90Days:
		first = last.AddDate(0, 0, -89)
	case HistoryLast12Months:
		first = time.Date(last.Year(), last.Month()-11, 1, 0, 0, 0, 0, beijing)
	}
	end := last.AddDate(0, 0, 1)
	index := sort.Search(len(s.Days), func(i int) bool { return !s.Days[i].Date.Before(first) })
	var points []HistoryPoint
	var total uint64
	for start := first; start.Before(end); {
		next := start.AddDate(0, 0, 1)
		switch period {
		case HistoryWeek:
			sinceMonday := (int(start.Weekday()) + 6) % 7
			next = start.AddDate(0, 0, 7-sinceMonday)
		case HistoryMonth:
			next = time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, beijing)
		}
		if next.After(end) {
			next = end
		}
		point := HistoryPoint{First: start, Last: next.AddDate(0, 0, -1)}
		for index < len(s.Days) && s.Days[index].Date.Before(next) {
			point.Tokens = saturatingAdd(point.Tokens, s.Days[index].Tokens)
			index++
		}
		total = saturatingAdd(total, point.Tokens)
		points = append(points, point)
		start = next
	}
	return points, total
}
