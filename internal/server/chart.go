package server

import (
	"math"
	"strconv"
)

// svgNumber returns v as the value of an SVG attribute, rounded to one decimal and without trailing zeros, such as
// "33.3" or "24".
func svgNumber(v float64) string {
	rounded := math.Round(v*10) / 10
	return strconv.FormatFloat(rounded, 'f', -1, 64)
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
