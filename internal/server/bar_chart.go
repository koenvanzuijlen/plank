package server

import (
	"strings"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// The geometry of a bar chart in viewBox units: the chart width, the right edge of the labels, the start and the width of
// the plot, the height of a row and of a bar, the margin above and below the rows, and the longest label in characters.
const (
	barChartWidth         = 600.0
	barChartLabelRight    = 150.0
	barChartPlotX         = 160.0
	barChartPlotWidth     = 380.0
	barChartRowHeight     = 36.0
	barChartBarHeight     = 22.0
	barChartMargin        = 4.0
	barChartLabelMaxRunes = 22
)

// barChartItem is the input of one row of a bar chart: the label, the value, and the color: the color of Outcome when it
// is set, otherwise the light bar color when Muted is true, otherwise the accent color. Tooltip holds the lines of its
// tooltip.
type barChartItem struct {
	Label   string
	Value   int
	Muted   bool
	Outcome database.PlaythroughOutcome
	Tooltip []string
}

// barChartRow is one placed row of a bar chart: the cut label and the base line of the label and the value, the top of
// the row, the top and the width of the bar, the x of the value after the bar, the tooltip, and the description for
// screen readers.
type barChartRow struct {
	Item        barChartItem
	Label       string
	LabelY      float64
	RowY        float64
	Y           float64
	Width       float64
	ValueX      float64
	Tooltip     chartTooltipLayout
	Description string
}

// barChartLayout is a bar chart ready to render: the accessible name, the viewBox size, the right edge of the labels, the
// start of the bars, and the rows.
type barChartLayout struct {
	Label         string
	Width, Height float64
	LabelRight    float64
	PlotX         float64
	Rows          []barChartRow
}

// newBarChart returns the layout of a bar chart with one row per item, in the order of items. The highest value fills the
// plot. A chart where every value is 0 has bars without width. The chart is at least chartTooltipHeight high, so a
// tooltip always fits inside it.
func newBarChart(label string, items []barChartItem) barChartLayout {
	layout := barChartLayout{
		Label:      label,
		Width:      barChartWidth,
		Height:     max(2*barChartMargin+float64(len(items))*barChartRowHeight, chartTooltipHeight),
		LabelRight: barChartLabelRight,
		PlotX:      barChartPlotX,
		Rows:       []barChartRow{},
	}

	space := rowTooltipSpace{
		ChartWidth:    barChartWidth,
		ChartHeight:   layout.Height,
		RowHeight:     barChartRowHeight,
		TooltipWidth:  chartTooltipWidth,
		TooltipHeight: chartTooltipHeight,
	}

	maxValue := 1
	for _, item := range items {
		maxValue = max(maxValue, item.Value)
	}

	for i, item := range items {
		rowY := barChartMargin + float64(i)*barChartRowHeight
		width := float64(item.Value) / float64(maxValue) * barChartPlotWidth
		layout.Rows = append(layout.Rows, barChartRow{
			Item:        item,
			Label:       truncateLabel(item.Label, barChartLabelMaxRunes),
			LabelY:      rowY + 23,
			RowY:        rowY,
			Y:           rowY + (barChartRowHeight-barChartBarHeight)/2,
			Width:       width,
			ValueX:      barChartPlotX + width + 6,
			Tooltip:     placeRowTooltip(space, barChartPlotX, barChartPlotX+width, rowY, item.Tooltip),
			Description: strings.Join(item.Tooltip, ", "),
		})
	}

	return layout
}

// barChartBarClass returns the classes of the bar of item: the outcome color when the item has an outcome, the light bar
// color when it is muted, and the accent color otherwise.
func barChartBarClass(item barChartItem) string {
	if item.Outcome != "" {
		return "chart__bar chart__bar--outcome outcome-color outcome-color--" + string(item.Outcome)
	}
	if item.Muted {
		return "chart__bar"
	}
	return "chart__bar chart__bar--highlight"
}
