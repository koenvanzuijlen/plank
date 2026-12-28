package server

import (
	"slices"
	"strings"
)

// The geometry of a column chart in viewBox units: the size of the chart, the top of the plot, the base line of the
// bars, the base line of the labels below the bars, the widest bar, and the share of its slot that a bar takes.
const (
	columnChartWidth       = 600.0
	columnChartHeight      = 220.0
	columnChartPlotTop     = 24.0
	columnChartBaseline    = 190.0
	columnChartLabelY      = 208.0
	columnChartMaxBarWidth = 56.0
	columnChartBarShare    = 0.6
)

// columnChartItem is the input of one bar of a column chart: the label below the bar, the value, whether the bar has
// the accent color, the lines of its tooltip, and an optional change that the tooltip shows after the lines.
type columnChartItem struct {
	Label     string
	Value     int
	Highlight bool
	Tooltip   []string
	Change    *statChange
}

// columnChartBar is one bar of a column chart, placed in viewBox units: the bar rectangle, the center line of its value
// and label, and the y of its value.
type columnChartBar struct {
	Item                columnChartItem
	X, Y, Width, Height float64
	CenterX, ValueY     float64
}

// columnChartLayout is a column chart ready to render: the shared chart layout, the base line of the bars and of the
// labels, and the placed bars.
type columnChartLayout struct {
	chartLayout
	Baseline, LabelY float64
	Bars             []columnChartBar
}

// newColumnChart returns the layout of a column chart with one bar per item, in the order of items. The bars share the
// width equally, and the highest value fills the plot. A chart where every value is 0 has bars without height. The hit
// area of a bar is its slot. Its description is the tooltip lines and the label of the change, joined by ", ".
func newColumnChart(label string, items []columnChartItem) columnChartLayout {
	layout := columnChartLayout{
		chartLayout: chartLayout{Label: label, Width: columnChartWidth, Height: columnChartHeight},
		Baseline:    columnChartBaseline,
		LabelY:      columnChartLabelY,
		Bars:        []columnChartBar{},
	}

	n := len(items)
	if n == 0 {
		return layout
	}

	slot := columnChartWidth / float64(n)
	barWidth := min(slot*columnChartBarShare, columnChartMaxBarWidth)

	maxValue := 1
	for _, item := range items {
		maxValue = max(maxValue, item.Value)
	}

	for i, item := range items {
		height := float64(item.Value) / float64(maxValue) * (columnChartBaseline - columnChartPlotTop)
		x := float64(i)*slot + (slot-barWidth)/2
		y := columnChartBaseline - height

		tooltip := placeChartTooltip(x, barWidth, y, columnChartWidth, item.Tooltip)
		tooltip.Change = item.Change

		parts := slices.Clone(item.Tooltip)
		if item.Change != nil {
			parts = append(parts, item.Change.Label())
		}

		layout.Bars = append(layout.Bars, columnChartBar{
			Item:    item,
			X:       x,
			Y:       y,
			Width:   barWidth,
			Height:  height,
			CenterX: x + barWidth/2,
			ValueY:  y - 6,
		})

		layout.Hits = append(layout.Hits, chartHit{
			X:           float64(i) * slot,
			Width:       slot,
			Height:      columnChartBaseline,
			Tooltip:     tooltip,
			Description: strings.Join(parts, ", "),
		})
	}

	return layout
}
