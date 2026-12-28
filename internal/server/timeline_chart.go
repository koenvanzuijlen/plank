package server

import (
	"strings"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// The geometry of the timeline in viewBox units: the chart width, the right edge of the row labels, the start and the
// width of the plot, the height of a row and of a bar, the top margin, the smallest bar width, the half diagonal of a
// diamond, the size of an arrow, and the longest label in characters.
const (
	timelineWidth         = 800.0
	timelineLabelRight    = 220.0
	timelinePlotX         = 230.0
	timelinePlotWidth     = 560.0
	timelineRowHeight     = 30.0
	timelineBarHeight     = 18.0
	timelineTop           = 8.0
	timelineMinBarWidth   = 4.0
	timelineMarkerSize    = 7.0
	timelineArrowSize     = 6.0
	timelineLabelMaxRunes = 30
)

// The size of a timeline tooltip in viewBox units. It is wider than a column chart tooltip, because a timeline label is
// longer. The title has at most 2 lines, so the box is at most 89 units high: 2 title lines, 3 more lines, the padding
// and the border.
const (
	timelineTooltipWidth  = 320.0
	timelineTooltipHeight = 96.0
)

// timelineItem is the input of one row of the timeline: the label, the first and the last day of the playthrough,
// whether it is a diamond at Start because only one date is known, the outcome that sets the color, and the lines of
// the tooltip. End is not used for a diamond.
type timelineItem struct {
	Label      string
	Start, End time.Time
	Marker     bool
	Outcome    database.PlaythroughOutcome
	Tooltip    []string
}

// timelineRow is one placed row of the timeline: the cut label and its base line, the bar, or the points of the
// diamond, the points of the arrows at clipped ends (empty when not clipped), and the top of the row.
type timelineRow struct {
	Item                 timelineItem
	Label                string
	LabelY               float64
	X, Y, Width          float64
	MarkerPoints         string
	StartArrow, EndArrow string
	RowY                 float64
}

// placeMarker places the diamond of a row at the middle of the day of its item. It returns the left and the right edge
// of the diamond.
func (row *timelineRow) placeMarker(axis timelineAxis) (left, right float64) {
	day := row.Item.Start
	cx := (axis.X(day) + axis.X(day.AddDate(0, 0, 1))) / 2
	cy := row.RowY + timelineRowHeight/2
	row.MarkerPoints = svgPoints(
		svgPoint{cx, cy - timelineMarkerSize},
		svgPoint{cx + timelineMarkerSize, cy},
		svgPoint{cx, cy + timelineMarkerSize},
		svgPoint{cx - timelineMarkerSize, cy},
	)
	return cx - timelineMarkerSize, cx + timelineMarkerSize
}

// placeBar places the bar of a row from the start of its first day to the end of its last day, clipped to the axis, and
// adds an arrow at each clipped end. It returns the left and the right edge of the bar.
func (row *timelineRow) placeBar(axis timelineAxis) (left, right float64) {
	start := row.Item.Start
	end := row.Item.End.AddDate(0, 0, 1)
	clippedStart := start.Before(axis.Start)
	if clippedStart {
		start = axis.Start
	}
	clippedEnd := end.After(axis.End)
	if clippedEnd {
		end = axis.End
	}

	row.X = axis.X(start)
	row.Y = row.RowY + (timelineRowHeight-timelineBarHeight)/2
	row.Width = max(axis.X(end)-row.X, timelineMinBarWidth)

	left = row.X
	right = row.X + row.Width
	if clippedStart {
		row.StartArrow = timelineArrow(left, left-timelineArrowSize, row.Y)
	}
	if clippedEnd {
		row.EndArrow = timelineArrow(right, right+timelineArrowSize, row.Y)
	}

	return left, right
}

// timelineMonth is one month on the axis of the timeline: the x of its first day, the center of its label, and its
// short name.
type timelineMonth struct {
	X      float64
	LabelX float64
	Name   string
}

// timelineLayout is a timeline ready to render: the shared chart layout, the plot edges, the axis and the month labels,
// the rows, and the x of the line for today when ShowToday is true.
type timelineLayout struct {
	chartLayout
	PlotX, PlotRight, AxisY, MonthLabelY float64
	Months                               []timelineMonth
	Rows                                 []timelineRow
	ShowToday                            bool
	TodayX                               float64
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

// newTimelineChart returns the layout of the timeline of year with one row per item, in the order of items. The x axis
// runs from 1 January to the end of 31 December in UTC days. A bar covers its start day up to the end of its end day,
// clipped to the year, and is at least timelineMinBarWidth wide; a clipped end gets an arrow. A diamond marks the
// middle of its day. today, when not nil and in the year, gets a line at its end. The chart is at least
// timelineTooltipHeight high, so a tooltip always fits inside it.
func newTimelineChart(label string, year int, items []timelineItem, today *time.Time) timelineLayout {
	axis := newTimelineAxis(year)

	axisY := timelineTop + float64(len(items))*timelineRowHeight
	layout := timelineLayout{
		chartLayout: chartLayout{
			Label:  label,
			Width:  timelineWidth,
			Height: max(axisY+24, timelineTooltipHeight),
			Wide:   true,
		},
		AxisY:       axisY,
		MonthLabelY: axisY + 16,
		PlotX:       timelinePlotX,
		PlotRight:   timelinePlotX + timelinePlotWidth,
		Months:      timelineMonths(axis),
		Rows:        []timelineRow{},
	}

	space := rowTooltipSpace{
		ChartWidth:    timelineWidth,
		ChartHeight:   layout.Height,
		RowHeight:     timelineRowHeight,
		TooltipWidth:  timelineTooltipWidth,
		TooltipHeight: timelineTooltipHeight,
	}

	for i, item := range items {
		var left, right float64
		rowY := timelineTop + float64(i)*timelineRowHeight

		row := timelineRow{
			RowY:   rowY,
			LabelY: rowY + 19,
			Label:  truncateLabel(item.Label, timelineLabelMaxRunes),
			Item:   item,
		}

		if item.Marker {
			left, right = row.placeMarker(axis)
		} else {
			left, right = row.placeBar(axis)
		}

		layout.Rows = append(layout.Rows, row)

		layout.Hits = append(layout.Hits, chartHit{
			Y:           rowY,
			Width:       timelineWidth,
			Height:      timelineRowHeight,
			Tooltip:     placeRowTooltip(space, left, right, rowY, item.Tooltip),
			Description: strings.Join(item.Tooltip, ", "),
		})
	}

	if today != nil && axis.Contains(*today) {
		layout.ShowToday = true
		layout.TodayX = axis.X(today.AddDate(0, 0, 1))
	}

	return layout
}

// timelineAxis is the x axis of a timeline: the days from Start up to, and without, End, at midnight UTC.
type timelineAxis struct {
	Start, End time.Time
}

// newTimelineAxis returns the axis from 1 January to 31 December of year.
func newTimelineAxis(year int) timelineAxis {
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	return timelineAxis{
		Start: start,
		End:   start.AddDate(1, 0, 0),
	}
}

// X returns the position of the start of the day t, in viewBox units. A date outside the axis gives a position outside
// the plot.
func (a timelineAxis) X(t time.Time) float64 {
	days := a.End.Sub(a.Start).Hours() / 24
	return timelinePlotX + t.Sub(a.Start).Hours()/24/days*timelinePlotWidth
}

// Contains reports whether the day t is on the axis.
func (a timelineAxis) Contains(t time.Time) bool {
	return !t.Before(a.Start) && t.Before(a.End)
}

// timelineMonths returns the 12 months of the axis with the positions of their lines and labels.
func timelineMonths(axis timelineAxis) []timelineMonth {
	months := make([]timelineMonth, 0, 12)
	for i := range 12 {
		first := axis.Start.AddDate(0, i, 0)
		x := axis.X(first)
		months = append(months, timelineMonth{
			X:      x,
			LabelX: (x + axis.X(first.AddDate(0, 1, 0))) / 2,
			Name:   first.Format("Jan"),
		})
	}
	return months
}

// timelineArrow returns the points of the arrow at a clipped end of a bar with its top at barY. x is the end of the bar,
// and tipX is the point of the arrow.
func timelineArrow(x, tipX, barY float64) string {
	return svgPoints(
		svgPoint{x, barY},
		svgPoint{tipX, barY + timelineBarHeight/2},
		svgPoint{x, barY + timelineBarHeight},
	)
}
