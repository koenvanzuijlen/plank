package server

import (
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// TestNewColumnChart checks the placement of the bars and their tooltips in a chart with four values. The highest
// value fills the plot, and the bars are centered in equal slots.
func TestNewColumnChart(t *testing.T) {
	t.Parallel()
	items := []columnChartItem{
		{Label: "a", Value: 0},
		{Label: "b", Value: 5},
		{Label: "c", Value: 10},
		{Label: "d", Value: 10},
	}
	want := []struct {
		label    string
		x        string
		y        string
		height   string
		centerX  string
		hitX     string
		tooltipX string
		tooltipY string
		align    chartTooltipAlign
	}{
		{"a", "47", "190", "0", "75", "0", "47", "112", chartTooltipStart},
		{"b", "197", "107", "83", "225", "150", "125", "29", chartTooltipCenter},
		{"c", "347", "24", "166", "375", "300", "275", "0", chartTooltipCenter},
		{"d", "497", "24", "166", "525", "450", "353", "0", chartTooltipEnd},
	}

	chart := newColumnChart("Test chart", items)
	if len(chart.Bars) != len(want) || len(chart.Hits) != len(want) {
		t.Fatalf("newColumnChart() has %d bars and %d hits, want %d of each", len(chart.Bars), len(chart.Hits), len(want))
	}
	for i, w := range want {
		bar, hit := chart.Bars[i], chart.Hits[i]
		got := []string{
			bar.Item.Label, svgNumber(bar.X), svgNumber(bar.Y), svgNumber(bar.Height), svgNumber(bar.CenterX),
			svgNumber(hit.X), svgNumber(hit.Tooltip.X), svgNumber(hit.Tooltip.Y), string(hit.Tooltip.Align),
		}
		wantRow := []string{w.label, w.x, w.y, w.height, w.centerX, w.hitX, w.tooltipX, w.tooltipY, string(w.align)}
		if strings.Join(got, " ") != strings.Join(wantRow, " ") {
			t.Errorf("newColumnChart() bar %d = %v, want %v (label x y height centerX hitX tooltipX tooltipY align)",
				i, got, wantRow)
		}
		if svgNumber(bar.Width) != "56" {
			t.Errorf("newColumnChart() bar %d width = %s, want 56", i, svgNumber(bar.Width))
		}
		if svgNumber(hit.Y) != "0" || svgNumber(hit.Width) != "150" || svgNumber(hit.Height) != "190" {
			t.Errorf("newColumnChart() hit %d = y %s, %s x %s, want y 0, 150 x 190",
				i, svgNumber(hit.Y), svgNumber(hit.Width), svgNumber(hit.Height))
		}
		if !hit.Tooltip.Above {
			t.Errorf("newColumnChart() hit %d tooltip Above = %v, want %v", i, false, true)
		}
	}
}

// TestNewColumnChartAllZero checks a chart with 12 bars where every value is 0. The bars have no height, and they are
// narrower than their slot of 50.
func TestNewColumnChartAllZero(t *testing.T) {
	t.Parallel()
	chart := newColumnChart("Zero", make([]columnChartItem, 12))
	if len(chart.Bars) != 12 {
		t.Fatalf("newColumnChart() has %d bars, want 12", len(chart.Bars))
	}
	for i, bar := range chart.Bars {
		if svgNumber(bar.Height) != "0" || svgNumber(bar.Y) != "190" || svgNumber(bar.Width) != "30" {
			t.Errorf("newColumnChart() bar %d height = %s, y = %s, width = %s, want 0, 190, 30",
				i, svgNumber(bar.Height), svgNumber(bar.Y), svgNumber(bar.Width))
		}
	}
}

// TestNewColumnChartDescription checks that the description of a bar joins its tooltip lines and the label of its
// change, that the tooltip gets the change, and that the tooltip lines of the caller stay unchanged. The lines have
// spare capacity, so an append without a copy would write into the array of the caller.
func TestNewColumnChartDescription(t *testing.T) {
	t.Parallel()
	lines := make([]string, 2, 3)
	lines[0], lines[1] = "2025", "14 playthroughs completed"
	change := &statChange{Diff: 5, Previous: "2024"}
	chart := newColumnChart("Test chart", []columnChartItem{{Label: "2025", Value: 14, Tooltip: lines, Change: change}})

	hit := chart.Hits[0]
	want := "2025, 14 playthroughs completed, Up 5 from 2024"
	if hit.Description != want {
		t.Errorf("newColumnChart() description = %q, want %q", hit.Description, want)
	}
	if hit.Tooltip.Change != change || len(hit.Tooltip.Lines) != 2 {
		t.Errorf("newColumnChart() tooltip = %d lines, change %v, want 2 lines, change %v",
			len(hit.Tooltip.Lines), hit.Tooltip.Change, change)
	}
	if spare := lines[:3][2]; spare != "" {
		t.Errorf("newColumnChart() wrote %q into the tooltip lines of the caller, want them unchanged", spare)
	}

	plain := newColumnChart("Test chart", []columnChartItem{{Label: "2024", Tooltip: []string{"2024", "9 completed"}}})
	if got := plain.Hits[0].Description; got != "2024, 9 completed" {
		t.Errorf("newColumnChart() description without change = %q, want %q", got, "2024, 9 completed")
	}
}

// TestNewBarChart checks the placement of the rows and their tooltips in a chart with four values. The highest value
// fills the plot, and the tooltips open below the row, or above it near the bottom of the chart. The last label is too
// long for its column.
func TestNewBarChart(t *testing.T) {
	t.Parallel()
	items := []barChartItem{
		{Label: "a", Value: 12, Tooltip: []string{"a", "12 playthroughs"}},
		{Label: "b", Value: 3, Tooltip: []string{"b", "3 playthroughs"}},
		{Label: "c", Value: 0, Tooltip: []string{"c", "0 playthroughs"}},
		{Label: strings.Repeat("d", 23), Value: 6, Tooltip: []string{"d", "6 playthroughs"}},
	}
	want := []struct {
		label       string
		hitY        string
		y           string
		labelY      string
		width       string
		valueX      string
		tooltipY    string
		above       bool
		description string
	}{
		{"a", "4", "11", "27", "380", "546", "40", false, "a, 12 playthroughs"},
		{"b", "40", "47", "63", "95", "261", "76", false, "b, 3 playthroughs"},
		{"c", "76", "83", "99", "0", "166", "4", true, "c, 0 playthroughs"},
		{strings.Repeat("d", 21) + "…", "112", "119", "135", "190", "356", "40", true, "d, 6 playthroughs"},
	}

	chart := newBarChart("Test chart", items)
	if chart.Label != "Test chart" || svgNumber(chart.Width) != "600" || svgNumber(chart.Height) != "152" {
		t.Errorf("newBarChart() = %q, %s x %s, want \"Test chart\", 600 x 152",
			chart.Label, svgNumber(chart.Width), svgNumber(chart.Height))
	}
	if svgNumber(chart.LabelRight) != "150" || svgNumber(chart.PlotX) != "160" {
		t.Errorf("newBarChart() LabelRight = %s, PlotX = %s, want 150, 160",
			svgNumber(chart.LabelRight), svgNumber(chart.PlotX))
	}
	if len(chart.Rows) != len(want) || len(chart.Hits) != len(want) {
		t.Fatalf("newBarChart() has %d rows and %d hits, want %d of each", len(chart.Rows), len(chart.Hits), len(want))
	}
	for i, w := range want {
		row, hit := chart.Rows[i], chart.Hits[i]
		got := []string{
			row.Label, svgNumber(hit.Y), svgNumber(row.Y), svgNumber(row.LabelY), svgNumber(row.Width),
			svgNumber(row.ValueX), svgNumber(hit.Tooltip.Y),
		}
		wantRow := []string{w.label, w.hitY, w.y, w.labelY, w.width, w.valueX, w.tooltipY}
		if strings.Join(got, " ") != strings.Join(wantRow, " ") {
			t.Errorf("newBarChart() row %d = %v, want %v (label hitY y labelY width valueX tooltipY)", i, got, wantRow)
		}
		if hit.Tooltip.Above != w.above {
			t.Errorf("newBarChart() hit %d tooltip Above = %v, want %v", i, hit.Tooltip.Above, w.above)
		}
		if svgNumber(hit.Tooltip.X) != "160" || hit.Tooltip.Align != chartTooltipStart {
			t.Errorf("newBarChart() hit %d tooltip = x %s, %s, want x 160, start",
				i, svgNumber(hit.Tooltip.X), hit.Tooltip.Align)
		}
		if svgNumber(hit.Tooltip.Width) != "200" || svgNumber(hit.Tooltip.Height) != "72" {
			t.Errorf("newBarChart() hit %d tooltip size = %s x %s, want 200 x 72",
				i, svgNumber(hit.Tooltip.Width), svgNumber(hit.Tooltip.Height))
		}
		if hit.Description != w.description {
			t.Errorf("newBarChart() hit %d description = %q, want %q", i, hit.Description, w.description)
		}
	}
}

// TestNewBarChartEdgeCases checks a chart with one row, which is still high enough for its tooltip, and a chart where
// every value is 0.
func TestNewBarChartEdgeCases(t *testing.T) {
	t.Parallel()
	t.Run("one item", func(t *testing.T) {
		chart := newBarChart("One", []barChartItem{{Value: 3}})
		if len(chart.Hits) != 1 {
			t.Fatalf("newBarChart() has %d hits, want 1", len(chart.Hits))
		}
		tooltip := chart.Hits[0].Tooltip
		if svgNumber(chart.Height) != "72" || svgNumber(tooltip.Y) != "0" || tooltip.Above {
			t.Errorf("newBarChart() height = %s, tooltip y = %s, Above = %v, want 72, 0, false",
				svgNumber(chart.Height), svgNumber(tooltip.Y), tooltip.Above)
		}
	})

	t.Run("all zero", func(t *testing.T) {
		chart := newBarChart("Zero", []barChartItem{{Value: 0}, {Value: 0}})
		if len(chart.Rows) != 2 {
			t.Fatalf("newBarChart() has %d rows, want 2", len(chart.Rows))
		}
		for i, row := range chart.Rows {
			if svgNumber(row.Width) != "0" {
				t.Errorf("newBarChart() row %d width = %s, want 0", i, svgNumber(row.Width))
			}
		}
	})
}

// TestBarChartBarClass checks the color classes of a bar. The color of an outcome goes before the muted color.
func TestBarChartBarClass(t *testing.T) {
	t.Parallel()
	const completed = "chart__bar chart__bar--outcome outcome-color outcome-color--completed"
	tests := []struct {
		name string
		item barChartItem
		want string
	}{
		{"outcome", barChartItem{Outcome: database.PlaythroughOutcomeCompleted}, completed},
		{"outcome and muted", barChartItem{Outcome: database.PlaythroughOutcomeCompleted, Muted: true}, completed},
		{"muted", barChartItem{Muted: true}, "chart__bar"},
		{"neither", barChartItem{}, "chart__bar chart__bar--highlight"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := barChartBarClass(tt.item); got != tt.want {
				t.Errorf("barChartBarClass() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestOutcomeColorClasses checks that the stylesheet has a color class for every outcome. A bar without the class has no
// outcome color.
func TestOutcomeColorClasses(t *testing.T) {
	t.Parallel()
	css, err := staticFiles.ReadFile("static/css/app.css")
	if err != nil {
		t.Fatalf("ReadFile() failed: %v", err)
	}
	for _, outcome := range database.PlaythroughOutcomes {
		rule := ".outcome-color--" + string(outcome) + " {"
		if !strings.Contains(string(css), rule) {
			t.Errorf("app.css has no rule %q", rule)
		}
	}
}

// TestPlaceRowTooltip checks each placement of the tooltip of a chart row: at the start or the end of the bar, and
// below the row, above it, or filling the chart from the side with more room when neither side fits.
func TestPlaceRowTooltip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		chartHeight float64
		left        float64
		right       float64
		rowY        float64
		wantX       string
		wantY       string
		wantAlign   chartTooltipAlign
		wantAbove   bool
	}{
		{"room right and below", 152, 160, 540, 4, "160", "40", chartTooltipStart, false},
		{"fits exactly right and below", 188, 400, 420, 80, "400", "116", chartTooltipStart, false},
		{"no room right", 152, 500, 560, 40, "360", "76", chartTooltipEnd, false},
		{"no room below", 152, 160, 200, 112, "160", "40", chartTooltipStart, true},
		{"neither side, more room below", 100, 160, 200, 20, "160", "28", chartTooltipStart, false},
		{"neither side, more room above", 100, 160, 200, 60, "160", "0", chartTooltipStart, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			space := rowTooltipSpace{
				ChartWidth:    600,
				ChartHeight:   tt.chartHeight,
				RowHeight:     36,
				TooltipWidth:  200,
				TooltipHeight: 72,
			}
			got := placeRowTooltip(space, tt.left, tt.right, tt.rowY, []string{"Title"})
			if svgNumber(got.X) != tt.wantX || svgNumber(got.Y) != tt.wantY || got.Align != tt.wantAlign {
				t.Errorf("placeRowTooltip() = x %s, y %s, %s, want x %s, y %s, %s",
					svgNumber(got.X), svgNumber(got.Y), got.Align, tt.wantX, tt.wantY, tt.wantAlign)
			}
			if got.Above != tt.wantAbove {
				t.Errorf("placeRowTooltip() Above = %v, want %v", got.Above, tt.wantAbove)
			}
			if svgNumber(got.Width) != "200" || svgNumber(got.Height) != "72" {
				t.Errorf("placeRowTooltip() size = %s x %s, want 200 x 72", svgNumber(got.Width), svgNumber(got.Height))
			}
			if len(got.Lines) != 1 || got.Lines[0] != "Title" {
				t.Errorf("placeRowTooltip() Lines = %q, want [\"Title\"]", got.Lines)
			}
		})
	}
}

// TestTruncateLabel checks that a long label is cut by characters, not by bytes.
func TestTruncateLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{strings.Repeat("a", 30), 30, strings.Repeat("a", 30)},
		{strings.Repeat("é", 31), 30, strings.Repeat("é", 29) + "…"},
	}
	for _, tt := range tests {
		if got := truncateLabel(tt.in, tt.max); got != tt.want {
			t.Errorf("truncateLabel(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}
