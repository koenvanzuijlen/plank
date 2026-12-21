package server

import (
	"fmt"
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
// diamond, the points of the arrows at clipped ends (empty when not clipped), the top of the row, which is also the top
// of its hit area, the tooltip, and the description for screen readers.
type timelineRow struct {
	Item                 timelineItem
	Label                string
	LabelY               float64
	X, Y, Width          float64
	MarkerPoints         string
	StartArrow, EndArrow string
	RowY                 float64
	Tooltip              chartTooltipLayout
	Description          string
}

// timelineMonth is one month on the axis of the timeline: the x of its first day, the center of its label, and its
// short name.
type timelineMonth struct {
	X      float64
	LabelX float64
	Name   string
}

// timelineLayout is a timeline ready to render: the accessible name, the viewBox size, the plot edges, the axis and the
// month labels, the rows, and the x of the line for today when ShowToday is true.
type timelineLayout struct {
	Label                                string
	Width, Height                        float64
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

// placeTimelineTooltip returns the layout of the tooltip of a timeline row whose bar runs from left to right. The box
// lines up with the start of the bar, or with its end when it would cross the right edge of the chart. It opens below
// the row, or above it when the rows below cannot hold it.
func placeTimelineTooltip(left, right, rowY, axisY float64, lines []string) chartTooltipLayout {
	layout := chartTooltipLayout{
		Lines: lines,
	}

	if left+chartTooltipWidth <= timelineWidth {
		layout.X = left
		layout.Align = chartTooltipStart
	} else {
		layout.X = max(0, right-chartTooltipWidth)
		layout.Align = chartTooltipEnd
	}

	if rowY+timelineRowHeight+chartTooltipHeight <= axisY {
		layout.Y = rowY + timelineRowHeight
		layout.Above = false
	} else {
		layout.Y = max(0, rowY-chartTooltipHeight)
		layout.Above = true
	}

	return layout
}

// newTimelineChart returns the layout of the timeline of year with one row per item, in the order of items. The x axis
// runs from 1 January to the end of 31 December in UTC days. A bar covers its start day up to the end of its end day,
// clipped to the year, and is at least timelineMinBarWidth wide; a clipped end gets an arrow. A diamond marks the
// middle of its day. today, when not nil and in the year, gets a line at its end.
func newTimelineChart(label string, year int, items []timelineItem, today *time.Time) timelineLayout {
	yearStart := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	yearEnd := yearStart.AddDate(1, 0, 0)
	days := yearEnd.Sub(yearStart).Hours() / 24

	xOf := func(t time.Time) float64 {
		return timelinePlotX + t.Sub(yearStart).Hours()/24/days*timelinePlotWidth
	}

	axisY := timelineTop + float64(len(items))*timelineRowHeight
	layout := timelineLayout{
		AxisY:       axisY,
		MonthLabelY: axisY + 16,
		Height:      axisY + 24,
		Label:       label,
		Width:       timelineWidth,
		PlotX:       timelinePlotX,
		PlotRight:   timelinePlotX + timelinePlotWidth,
		Months:      []timelineMonth{},
		Rows:        []timelineRow{},
	}

	for m := time.January; m <= time.December; m++ {
		first := time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
		x := xOf(first)
		layout.Months = append(layout.Months, timelineMonth{
			X:      x,
			LabelX: (x + xOf(first.AddDate(0, 1, 0))) / 2,
			Name:   first.Format("Jan"),
		})
	}

	for i, item := range items {
		var left, right float64
		rowY := timelineTop + float64(i)*timelineRowHeight
		barY := rowY + (timelineRowHeight-timelineBarHeight)/2

		row := timelineRow{
			RowY:        rowY,
			LabelY:      rowY + 19,
			Label:       truncateLabel(item.Label, timelineLabelMaxRunes),
			Description: strings.Join(item.Tooltip, ", "),
			Item:        item,
		}

		if item.Marker {
			cx := xOf(item.Start) + (timelinePlotWidth/days)/2
			cy := rowY + timelineRowHeight/2
			points := make([]string, 4)
			points[0] = fmt.Sprintf("%s,%s", svgNumber(cx), svgNumber(cy-timelineMarkerSize))
			points[1] = fmt.Sprintf("%s,%s", svgNumber(cx+timelineMarkerSize), svgNumber(cy))
			points[2] = fmt.Sprintf("%s,%s", svgNumber(cx), svgNumber(cy+timelineMarkerSize))
			points[3] = fmt.Sprintf("%s,%s", svgNumber(cx-timelineMarkerSize), svgNumber(cy))
			row.MarkerPoints = strings.Join(points, " ")

			left = cx - timelineMarkerSize
			right = cx + timelineMarkerSize
		} else {
			start := item.Start
			if item.Start.Before(yearStart) {
				start = yearStart
			}
			itemEnd := item.End.AddDate(0, 0, 1)
			end := itemEnd
			if itemEnd.After(yearEnd) {
				end = yearEnd
			}
			row.X = xOf(start)
			row.Y = barY
			row.Width = max(xOf(end)-row.X, timelineMinBarWidth)

			if item.Start.Before(yearStart) {
				points := make([]string, 3)
				points[0] = fmt.Sprintf("%s,%s", svgNumber(row.X), svgNumber(barY))
				points[1] = fmt.Sprintf("%s,%s", svgNumber(row.X-timelineArrowSize), svgNumber(barY+timelineBarHeight/2))
				points[2] = fmt.Sprintf("%s,%s", svgNumber(row.X), svgNumber(barY+timelineBarHeight))
				row.StartArrow = strings.Join(points, " ")
			}
			if itemEnd.After(yearEnd) {
				points := make([]string, 3)
				points[0] = fmt.Sprintf("%s,%s", svgNumber(row.X+row.Width), svgNumber(barY))
				points[1] = fmt.Sprintf("%s,%s", svgNumber(row.X+row.Width+timelineArrowSize), svgNumber(barY+timelineBarHeight/2))
				points[2] = fmt.Sprintf("%s,%s", svgNumber(row.X+row.Width), svgNumber(barY+timelineBarHeight))
				row.EndArrow = strings.Join(points, " ")
			}

			left = row.X
			right = row.X + row.Width
		}

		row.Tooltip = placeTimelineTooltip(left, right, rowY, axisY, item.Tooltip)
		layout.Rows = append(layout.Rows, row)
	}

	if today != nil && !today.Before(yearStart) && today.Before(yearEnd) {
		layout.ShowToday = true
		layout.TodayX = xOf(today.AddDate(0, 0, 1))
	}

	return layout
}
