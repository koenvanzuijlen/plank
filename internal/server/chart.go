package server

import (
	"math"
	"strconv"
	"strings"
)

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
