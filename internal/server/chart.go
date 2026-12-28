package server

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// chartHit is an area of a chart that shows its tooltip on hover and keyboard focus. Description holds the same facts
// for screen readers.
type chartHit struct {
	X, Y          float64
	Width, Height float64
	Tooltip       chartTooltipLayout
	Description   string
}

// chartLayout is what every chart has: the accessible name, the size in viewBox units, and one hit area per bar or row.
// Wide is true for a chart that fills the width of its section.
type chartLayout struct {
	Label         string
	Width, Height float64
	Wide          bool
	Hits          []chartHit
}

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

// barChartRow is one placed row of a bar chart: the cut label and the base line of the label and the value, the top and
// the width of the bar, and the x of the value after the bar.
type barChartRow struct {
	Item   barChartItem
	Label  string
	LabelY float64
	Y      float64
	Width  float64
	ValueX float64
}

// barChartLayout is a bar chart ready to render: the shared chart layout, the right edge of the labels, the start of
// the bars, and the rows.
type barChartLayout struct {
	chartLayout
	LabelRight float64
	PlotX      float64
	Rows       []barChartRow
}

// newBarChart returns the layout of a bar chart with one row per item, in the order of items. The highest value fills the
// plot. A chart where every value is 0 has bars without width. The chart is at least chartTooltipHeight high, so a
// tooltip always fits inside it.
func newBarChart(label string, items []barChartItem) barChartLayout {
	layout := barChartLayout{
		chartLayout: chartLayout{
			Label:  label,
			Width:  barChartWidth,
			Height: max(2*barChartMargin+float64(len(items))*barChartRowHeight, chartTooltipHeight),
		},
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
			Item:   item,
			Label:  truncateLabel(item.Label, barChartLabelMaxRunes),
			LabelY: rowY + 23,
			Y:      rowY + (barChartRowHeight-barChartBarHeight)/2,
			Width:  width,
			ValueX: barChartPlotX + width + 6,
		})

		layout.Hits = append(layout.Hits, chartHit{
			Y:           rowY,
			Width:       barChartWidth,
			Height:      barChartRowHeight,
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

// The size of a chart tooltip in viewBox units, and the space between a tooltip and its bar. The tooltip box is HTML,
// so its text sets its real size; the size here only bounds it.
const (
	chartTooltipWidth  = 200.0
	chartTooltipHeight = 72.0
	chartTooltipGap    = 6.0
)

// chartTooltipAlign is the side of its box where a chart tooltip lines up with its bar. The value is also the CSS
// modifier chart__tooltip--<align>.
type chartTooltipAlign string

const (
	chartTooltipStart  chartTooltipAlign = "start"
	chartTooltipCenter chartTooltipAlign = "center"
	chartTooltipEnd    chartTooltipAlign = "end"
)

// chartTooltipLayout is a tooltip of one chart bar: the top left corner and the size of its box in viewBox units, the
// side it lines up with, whether it sits above its bar, and its lines of text. The first line is the title. Change is
// an optional last line; nil means none.
type chartTooltipLayout struct {
	X, Y          float64
	Width, Height float64
	Align         chartTooltipAlign
	Above         bool
	Lines         []string
	Change        *statChange
}

// placeChartTooltip returns the layout of a tooltip above the bar at barX with barWidth and its top at barTop, in a
// chart chartWidth wide. The tooltip is centered on the bar, or lines up with the left or the right edge of the bar
// when a centered box would cross the edge of the chart. When the bar is too high for the box, the box starts at the
// top of the chart.
func placeChartTooltip(barX, barWidth, barTop, chartWidth float64, lines []string) chartTooltipLayout {
	layout := chartTooltipLayout{
		Y:      max(0, barTop-chartTooltipHeight-chartTooltipGap),
		Width:  chartTooltipWidth,
		Height: chartTooltipHeight,
		Above:  true,
		Lines:  lines,
	}

	center := barX + barWidth/2
	if center-chartTooltipWidth/2 < 0 {
		layout.Align = chartTooltipStart
		layout.X = barX
	} else if center+chartTooltipWidth/2 > chartWidth {
		layout.Align = chartTooltipEnd
		layout.X = barX + barWidth - chartTooltipWidth
	} else {
		layout.Align = chartTooltipCenter
		layout.X = center - chartTooltipWidth/2
	}

	return layout
}

// rowTooltipSpace holds the sizes in viewBox units that place the tooltips of a chart with rows: the chart, the height
// of a row, and the tooltip box.
type rowTooltipSpace struct {
	ChartWidth    float64
	ChartHeight   float64
	RowHeight     float64
	TooltipWidth  float64
	TooltipHeight float64
}

// placeRowTooltip returns the layout of the tooltip of a chart row whose top is at rowY and whose bar runs from left to
// right. The box lines up with the start of the bar, or with its end when it would cross the right edge of the chart.
// It opens below the row, or above it, when the chart has room there. Otherwise it fills the chart from the side of the
// row with more room, and covers a part of the row.
func placeRowTooltip(space rowTooltipSpace, left, right, rowY float64, lines []string) chartTooltipLayout {
	layout := chartTooltipLayout{
		Lines:  lines,
		Width:  space.TooltipWidth,
		Height: space.TooltipHeight,
	}

	if left+space.TooltipWidth <= space.ChartWidth {
		layout.X = left
		layout.Align = chartTooltipStart
	} else {
		layout.X = max(0, right-space.TooltipWidth)
		layout.Align = chartTooltipEnd
	}

	below := rowY + space.RowHeight
	switch {
	case below+space.TooltipHeight <= space.ChartHeight:
		layout.Y = below
		layout.Above = false
	case rowY-space.TooltipHeight >= 0:
		layout.Y = rowY - space.TooltipHeight
		layout.Above = true
	case space.ChartHeight-below >= rowY:
		layout.Y = space.ChartHeight - space.TooltipHeight
		layout.Above = false
	default:
		layout.Y = 0
		layout.Above = true
	}

	return layout
}

// truncateLabel returns s, or its first maxRunes-1 characters followed by an ellipsis when s is longer than maxRunes
// characters. It counts runes, so it never cuts inside a character.
func truncateLabel(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}

// svgNumber returns v as the value of an SVG attribute, rounded to one decimal and without trailing zeros, such as
// "33.3" or "24".
func svgNumber(v float64) string {
	rounded := math.Round(v*10) / 10
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// svgPoint is a point of an SVG shape in viewBox units.
type svgPoint struct {
	X, Y float64
}

// svgPoints returns points as the value of the attribute points of a polygon, such as "10,0 20,5.5".
func svgPoints(points ...svgPoint) string {
	parts := make([]string, 0, len(points))
	for _, p := range points {
		parts = append(parts, svgNumber(p.X)+","+svgNumber(p.Y))
	}
	return strings.Join(parts, " ")
}
