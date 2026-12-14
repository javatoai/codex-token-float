package desktop

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/javatoai/codex-token-float/internal/usage"
)

const (
	modelTableHeaderHeight  = 33
	modelTableMaxBodyHeight = 288
	modelTableCellPadding   = 20
)

var modelDetailTitles = [detailCount]string{
	detailInput:        "输入总量",
	detailCached:       "命中缓存",
	detailUncached:     "未命中输入",
	detailCacheWrite:   "写入缓存",
	detailOutput:       "输出总量",
	detailReasoning:    "推理输出",
	detailNonReasoning: "非推理输出",
}

type modelUsageTable struct {
	columns       []ui.TableColumn
	details       []int
	rows          []modelUsageRow
	width, height int
}

type modelUsageRow struct {
	id, name string
	cells    [detailCount + 1]modelUsageCell
}

type modelUsageCell struct {
	tokens, amount string
}

func (app *counterWindow) modelTableFor(amounts amountDisplay) *modelUsageTable {
	if app.modelTable == nil {
		app.modelTable = newModelUsageTable(app.snapshot.Models, amounts)
	}
	return app.modelTable
}

func newModelUsageTable(models []usage.ModelUsage, amounts amountDisplay) *modelUsageTable {
	if len(models) == 0 {
		return &modelUsageTable{height: 24}
	}

	showCacheWrites := false
	for _, model := range models {
		if hasCacheWrites(model.Breakdown) {
			showCacheWrites = true
			break
		}
	}
	columns := []ui.TableColumn{
		{Title: "模型", Width: 128, Fixed: true},
		{Title: "总 Token", Width: 106, Align: ui.End, Fixed: true},
	}
	var details []int
	for index, title := range modelDetailTitles {
		if index == detailCacheWrite && !showCacheWrites {
			continue
		}
		details = append(details, index)
		width := modelTableCellPadding + 13*utf8.RuneCountInString(title)
		columns = append(columns, ui.TableColumn{Title: title, Width: float32(width), Align: ui.End, Fixed: true})
	}

	rows := make([]modelUsageRow, len(models))
	for i, model := range models {
		row := &rows[i]
		row.id, row.name = model.ID, model.Name
		nameWidth := min(232, modelTableCellPadding+10*utf8.RuneCountInString(model.Name))
		columns[0].Width = max(columns[0].Width, float32(nameWidth))
		row.cells[0] = modelUsageCell{tokens: model.FormattedTotal, amount: amounts.value(model.APICost)}
		values, costs := detailValues(model.Breakdown), detailCosts(model.APICostBreakdown)
		for column, index := range details {
			tokens := "—"
			if value := values[index]; value != nil {
				tokens = usage.FormatTokens(*value)
			}
			row.cells[column+1] = modelUsageCell{tokens: tokens, amount: amounts.value(costs[index])}
		}
		for column, cell := range row.cells[:len(columns)-1] {
			tokensWidth := detailNumeralWidth * utf8.RuneCountInString(cell.tokens)
			width := modelTableCellPadding + max(tokensWidth, apiCostWidth(cell.amount))
			columns[column+1].Width = max(columns[column+1].Width, float32(width))
		}
	}

	width := 8
	for _, column := range columns {
		width += int(column.Width)
	}
	rowHeight := 32
	if amounts.visible {
		rowHeight = 47
	}
	height := modelTableHeaderHeight + min(len(rows)*rowHeight, modelTableMaxBodyHeight) + 6
	return &modelUsageTable{columns: columns, details: details, rows: rows, width: width, height: height}
}

func (table *modelUsageTable) render(c *ui.Context, animations map[string]*modelCountAnimation) bool {
	if len(table.rows) == 0 {
		ui.Text(c, "暂无模型用量").TextColor(c.Theme().TextMuted)
		return false
	}
	now := c.Now()
	moving := false
	ui.Table(c, nil, table.columns, len(table.rows), func(rowIndex, column int) {
		row := &table.rows[rowIndex]
		if column == 0 {
			name := ui.Text(c, row.name).SingleLine().MinWidth(0).Ellipsis("…").FontWeight(600)
			if modelTableCellPadding+10*utf8.RuneCountInString(row.name) > int(table.columns[0].Width) {
				name.Tooltip(row.name)
			}
			return
		}
		cell := row.cells[column-1]
		tokens := cell.tokens
		if model := animations[row.id]; model != nil {
			animation := model.total
			if column > 1 {
				animation = model.details[table.details[column-2]]
			}
			var active bool
			tokens, active = animation.textAt(now, tokens)
			moving = moving || active
		}
		ui.Column(c).AlignItems(ui.End).Gap(1).Children(func() {
			ui.Text(c, tokens).SingleLine().FontFeatures("tnum")
			if cell.amount != "" {
				ui.Text(c, cell.amount).SingleLine().FontSize(11).FontFeatures("tnum").TextColor(c.Theme().TextMuted)
			}
		})
	}).Grow(1).Label("各模型用量")
	return moving
}
