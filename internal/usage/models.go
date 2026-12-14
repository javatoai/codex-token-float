package usage

import (
	"cmp"
	"slices"
	"strconv"
)

// ModelUsage is one model's contribution to today's deduplicated usage.
// An empty ID groups records whose model could not be identified.
type ModelUsage struct {
	ID, Name         string
	TotalTokens      uint64
	FormattedTotal   string
	Breakdown        Breakdown
	APICost          APICost
	APICostBreakdown APICostBreakdown
}

func summarizeModels(tallies map[string]*tally, logsIncomplete bool) []ModelUsage {
	models := make([]ModelUsage, 0, len(tallies))
	for id, total := range tallies {
		if total.tokens == 0 {
			continue
		}
		name := id
		if price, known := modelPriceByID[id]; known {
			name = price.Name
		} else if id == "" {
			name = "未知模型"
		}
		cost, details := total.cost.estimate(logsIncomplete)
		models = append(models, ModelUsage{
			ID: id, Name: name, TotalTokens: total.tokens,
			FormattedTotal: FormatTokens(strconv.FormatUint(total.tokens, 10)),
			Breakdown:      total.breakdown(), APICost: cost, APICostBreakdown: details,
		})
	}
	slices.SortFunc(models, func(a, b ModelUsage) int {
		if order := cmp.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return models
}
