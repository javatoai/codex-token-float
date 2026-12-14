package usage

import (
	"maps"
	"slices"
	"strings"
	"time"
)

type checkpoint struct {
	offset     int64
	start      time.Time
	threadID   string
	forked     bool
	structured bool
	contexts   []turnModel
	earlier    responseHistory
	responses  []logRecord
	legacy     legacyCheckpoint
	pending    *logRecord
}

type turnModel struct {
	turnID string
	model  string
}

type responseReference struct {
	id       string
	threadID string
}

type responseHistory struct {
	packed []packedResponseID
	other  []responseReference
}

func (h *responseHistory) add(id, threadID string) {
	var key packedResponseID
	if threadID == "" && len(id) == len(key) && strings.HasPrefix(id, packedResponsePrefix) {
		copy(key[:], id)
		h.packed = append(h.packed, key)
		return
	}
	h.other = append(h.other, responseReference{id: id, threadID: threadID})
}

func (c *checkpoint) add(record logRecord) {
	switch record.kind {
	case sessionMeta:
		if c.threadID == "" {
			c.threadID, c.forked = record.threadID, record.forked
		}
	case turnContext:
		c.contexts = append(c.contexts, turnModel{turnID: record.turnID, model: record.model})
	case responseUsage:
		c.structured = true
		c.legacy = legacyCheckpoint{}
		c.addResponse(record)
	case tokenCount:
		if !c.structured {
			c.legacy.add(record)
		}
	}
}

func (c *checkpoint) addResponse(record logRecord) {
	if !belongsToThread(c.threadID, record.threadID) {
		return
	}
	if c.threadID != "" {
		// The first complete session ID is authoritative. There is no need
		// to keep another copy of that thread ID on each matching response.
		record.threadID = ""
	}
	if !record.at.Before(c.start) {
		c.responses = append(c.responses, record)
	} else if record.responseID != "" && record.usage.Total != nil {
		c.earlier.add(record.responseID, record.threadID)
	}
}

func (c *checkpoint) advanceDay(start time.Time) bool {
	if !c.start.Before(start) {
		return false
	}
	c.start = start
	first := slices.IndexFunc(c.responses, func(record logRecord) bool { return record.at.Before(start) })
	if first < 0 {
		return false
	}
	previous := c.responses
	c.responses = append([]logRecord(nil), previous[:first]...)
	for _, record := range previous[first:] {
		c.addResponse(record)
	}
	return true
}

type legacyCheckpoint struct {
	previous tokenUsage
	days     map[string]tally
}

func (l *legacyCheckpoint) add(record logRecord) {
	day := record.day()
	daily := l.days[day]
	current, previous := record.usage, l.previous
	switch {
	case current.Total == nil:
		daily.incomplete = true
	case previous.Total == nil:
		daily.incomplete = daily.incomplete || *current.Total > 0
	case *current.Total < *previous.Total:
		daily.incomplete = true
	default:
		daily.addUsage(current.difference(previous), "")
	}
	if l.days == nil {
		l.days = make(map[string]tally)
	}
	l.days[day] = daily
	if current.Total != nil {
		l.previous = current
	}
}

type fileSummary struct {
	threadID      string
	forked        bool
	structured    bool
	earlierBefore time.Time
	earlier       responseHistory
	responses     []sessionResponse
	legacy        map[string]tally
}

func (s *fileSummary) key(path string) string {
	if s.threadID != "" {
		return s.threadID
	}
	return path
}

type sessionResponse struct {
	record *logRecord
	model  string
}

func (c checkpoint) summarize() *fileSummary {
	if c.pending != nil {
		// The final line is visible now, but may change on the next append.
		c.contexts = slices.Clip(c.contexts)
		c.earlier.packed = slices.Clip(c.earlier.packed)
		c.earlier.other = slices.Clip(c.earlier.other)
		c.responses = slices.Clip(c.responses)
		if c.pending.kind == tokenCount && !c.structured {
			c.legacy.days = maps.Clone(c.legacy.days)
		}
		c.add(*c.pending)
	}
	summary := &fileSummary{
		threadID: c.threadID, forked: c.forked, structured: c.structured,
		earlierBefore: c.start, earlier: c.earlier, legacy: c.legacy.days,
	}
	if len(c.responses) == 0 {
		return summary
	}
	models := make(map[string]string)
	for _, context := range c.contexts {
		if previous, exists := models[context.turnID]; !exists {
			models[context.turnID] = context.model
		} else if previous != context.model {
			// Conflicting contexts cannot identify a unique model for the turn.
			models[context.turnID] = ""
		}
	}
	for i := range c.responses {
		record := &c.responses[i]
		if belongsToThread(c.threadID, record.threadID) {
			summary.responses = append(summary.responses, sessionResponse{record: record, model: models[record.turnID]})
		}
	}
	return summary
}

func belongsToThread(threadID, responseThreadID string) bool {
	return threadID == "" || responseThreadID == "" || threadID == responseThreadID
}

func indexDay(files map[string]session, start time.Time) (tally, map[string]*tally) {
	day := start.Format(time.DateOnly)
	end := start.AddDate(0, 0, 1)
	var daily tally
	responses := make(map[string]sessionResponse)
	structured := make(map[string]bool)
	legacy := make(map[string]session)
	for _, path := range slices.Sorted(maps.Keys(files)) {
		file := files[path]
		summary := file.summary
		if summary == nil {
			continue
		}
		key := summary.key(path)
		if summary.structured {
			structured[key] = true
			for _, response := range summary.responses {
				record := response.record
				if record.at.Before(start) || !record.at.Before(end) {
					continue
				}
				if record.responseID == "" || record.usage.Total == nil {
					daily.incomplete = true
					continue
				}
				previous, exists := responses[record.responseID]
				if !exists || record.at.Before(previous.record.at) {
					responses[record.responseID] = response
				}
			}
		} else if prior, exists := legacy[key]; !exists || newerLog(file, prior) {
			legacy[key] = file
		}
	}
	// A response copied into today's log still belongs to its earliest day.
	if len(responses) > 0 {
		for _, file := range files {
			summary := file.summary
			if summary == nil {
				continue
			}
			if !summary.earlierBefore.After(start) {
				for _, id := range summary.earlier.packed {
					delete(responses, string(id[:]))
				}
				for _, response := range summary.earlier.other {
					if belongsToThread(summary.threadID, response.threadID) {
						delete(responses, response.id)
					}
				}
			}
			for _, response := range summary.responses {
				record := response.record
				if record.at.Before(start) && record.usage.Total != nil {
					delete(responses, record.responseID)
				}
			}
		}
	}
	models := make(map[string]*tally)
	for _, response := range responses {
		model := models[response.model]
		if model == nil {
			model = &tally{}
			models[response.model] = model
		}
		model.addUsage(response.record.usage, response.model)
	}
	for key, file := range legacy {
		if structured[key] {
			continue
		}
		usage, exists := file.summary.legacy[day]
		if file.summary.forked && exists {
			// Legacy copies have cumulative snapshots without response IDs.
			daily.incomplete = true
			continue
		}
		if exists {
			unknown := models[""]
			if unknown == nil {
				unknown = &tally{}
				models[""] = unknown
			}
			unknown.add(usage)
		}
	}
	for _, model := range models {
		daily.add(*model)
	}
	return daily, models
}

func newerLog(file, prior session) bool {
	modified, previous := file.info.ModTime(), prior.info.ModTime()
	return modified.After(previous) || (modified.Equal(previous) && file.info.Size() > prior.info.Size())
}
