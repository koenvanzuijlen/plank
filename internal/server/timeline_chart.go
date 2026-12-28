package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// The geometry of the timeline in viewBox units: the chart width, the right edge of the row labels, the start and the
// width of the plot, the height of a row and of a bar, the corner radius of a bar, the top margin, the smallest bar
// width, the half diagonal of a diamond, the size of an arrow, and the longest label in characters.
const (
	timelineWidth         = 800.0
	timelineLabelRight    = 220.0
	timelinePlotX         = 230.0
	timelinePlotWidth     = 560.0
	timelineRowHeight     = 30.0
	timelineBarHeight     = 18.0
	timelineBarRadius     = 3.0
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

// timelineRow is one placed row of the timeline: the cut label and its base line, the outline of the bar or the
// points of the diamond, and the top of the row.
type timelineRow struct {
	Item         timelineItem
	Label        string
	LabelY       float64
	MarkerPoints string
	BarPath      string
	RowY         float64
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

// placeBar places the bar of a row from the start of its first day to the end of its last day, clipped to the axis. A
// clipped end is an arrow. It returns the left and the right edge of the bar, without the arrows.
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

	left = axis.X(start)
	right = left + max(axis.X(end)-left, timelineMinBarWidth)
	top := row.RowY + (timelineRowHeight-timelineBarHeight)/2
	row.BarPath = timelineBarPath(left, right, top, clippedStart, clippedEnd)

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

// timelineBarPath returns the outline of a bar as the value of the attribute d of a path. An end with an arrow has a
// point timelineArrowSize outside the bar. The other ends have round corners.
func timelineBarPath(left, right, top float64, arrowStart, arrowEnd bool) string {
	bottom := top + timelineBarHeight
	middle := top + timelineBarHeight/2
	r := min(timelineBarRadius, (right-left)/2)

	var path strings.Builder
	if arrowStart {
		fmt.Fprintf(&path, "M%s,%s", svgNumber(left), svgNumber(top))
	} else {
		fmt.Fprintf(&path, "M%s,%s", svgNumber(left+r), svgNumber(top))
	}

	if arrowEnd {
		fmt.Fprintf(&path, " H%s L%s,%s L%s,%s",
			svgNumber(right),
			svgNumber(right+timelineArrowSize), svgNumber(middle),
			svgNumber(right), svgNumber(bottom),
		)
	} else {
		fmt.Fprintf(&path, " H%s A%s,%s 0 0 1 %s,%s V%s A%s,%s 0 0 1 %s,%s",
			svgNumber(right-r),
			svgNumber(r), svgNumber(r),
			svgNumber(right), svgNumber(top+r),
			svgNumber(bottom-r),
			svgNumber(r), svgNumber(r),
			svgNumber(right-r), svgNumber(bottom),
		)
	}

	if arrowStart {
		fmt.Fprintf(&path, " H%s L%s,%s Z",
			svgNumber(left),
			svgNumber(left-timelineArrowSize), svgNumber(middle),
		)
	} else {
		fmt.Fprintf(&path, " H%s A%s,%s 0 0 1 %s,%s V%s A%s,%s 0 0 1 %s,%s Z",
			svgNumber(left+r),
			svgNumber(r), svgNumber(r),
			svgNumber(left), svgNumber(bottom-r),
			svgNumber(top+r),
			svgNumber(r), svgNumber(r),
			svgNumber(left+r), svgNumber(top),
		)
	}

	return path.String()
}
