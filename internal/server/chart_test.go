package server

import (
	"bytes"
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
	}
}

// TestNewColumnChartEdgeCases checks a chart without items, a chart where every value is 0, and a chart with one item.
func TestNewColumnChartEdgeCases(t *testing.T) {
	t.Parallel()
	t.Run("no items", func(t *testing.T) {
		chart := newColumnChart("Empty", nil)
		if len(chart.Bars) != 0 {
			t.Errorf("newColumnChart() has %d bars, want 0", len(chart.Bars))
		}
	})

	t.Run("all zero", func(t *testing.T) {
		chart := newColumnChart("Zero", []columnChartItem{{Value: 0}, {Value: 0}})
		if len(chart.Bars) != 2 {
			t.Fatalf("newColumnChart() has %d bars, want 2", len(chart.Bars))
		}
		for i, bar := range chart.Bars {
			if svgNumber(bar.Height) != "0" || svgNumber(bar.Y) != "190" {
				t.Errorf("newColumnChart() bar %d height = %s, y = %s, want 0, 190",
					i, svgNumber(bar.Height), svgNumber(bar.Y))
			}
		}
	})

	t.Run("one item", func(t *testing.T) {
		chart := newColumnChart("One", []columnChartItem{{Value: 3}})
		if len(chart.Bars) != 1 {
			t.Fatalf("newColumnChart() has %d bars, want 1", len(chart.Bars))
		}
		bar := chart.Bars[0]
		if svgNumber(bar.Width) != "56" || svgNumber(bar.X) != "272" || svgNumber(bar.Height) != "166" {
			t.Errorf("newColumnChart() bar width = %s, x = %s, height = %s, want 56, 272, 166",
				svgNumber(bar.Width), svgNumber(bar.X), svgNumber(bar.Height))
		}
	})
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
// fills the plot, and the tooltips open below the row, or above it near the bottom of the chart.
func TestNewBarChart(t *testing.T) {
	t.Parallel()
	items := []barChartItem{
		{Label: "a", Value: 12, Tooltip: []string{"a", "12 playthroughs"}},
		{Label: "b", Value: 3, Tooltip: []string{"b", "3 playthroughs"}},
		{Label: "c", Value: 0, Tooltip: []string{"c", "0 playthroughs"}},
		{Label: "d", Value: 6, Tooltip: []string{"d", "6 playthroughs"}},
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
		{"d", "112", "119", "135", "190", "356", "40", true, "d, 6 playthroughs"},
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

// TestNewBarChartEdgeCases checks a chart without items, a chart with one row, which is still high enough for its
// tooltip, a chart where every value is 0, and a label that is too long for its column.
func TestNewBarChartEdgeCases(t *testing.T) {
	t.Parallel()
	t.Run("no items", func(t *testing.T) {
		chart := newBarChart("Empty", nil)
		if len(chart.Rows) != 0 || svgNumber(chart.Height) != "72" {
			t.Errorf("newBarChart() = %d rows, height %s, want 0 rows, height 72", len(chart.Rows), svgNumber(chart.Height))
		}
	})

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

	t.Run("long label", func(t *testing.T) {
		chart := newBarChart("Long", []barChartItem{{Label: strings.Repeat("a", 30)}})
		if len(chart.Rows) != 1 {
			t.Fatalf("newBarChart() has %d rows, want 1", len(chart.Rows))
		}
		want := strings.Repeat("a", 21) + "…"
		if got := chart.Rows[0].Label; got != want {
			t.Errorf("newBarChart() label = %q, want %q", got, want)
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

// TestPlaceChartTooltip checks that placeChartTooltip centers the tooltip on its bar, lines it up with the bar near an
// edge of the chart, and keeps it inside the top of the chart.
func TestPlaceChartTooltip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		barX      float64
		barTop    float64
		wantX     string
		wantY     string
		wantAlign chartTooltipAlign
	}{
		{"centered", 197, 107, "125", "29", chartTooltipCenter},
		{"left edge", 47, 107, "47", "29", chartTooltipStart},
		{"right edge", 497, 107, "353", "29", chartTooltipEnd},
		{"no room above", 197, 24, "125", "0", chartTooltipCenter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := placeChartTooltip(tt.barX, 56, tt.barTop, 600, nil)
			if svgNumber(got.X) != tt.wantX || svgNumber(got.Y) != tt.wantY || got.Align != tt.wantAlign {
				t.Errorf("placeChartTooltip() = x %s, y %s, %s, want x %s, y %s, %s",
					svgNumber(got.X), svgNumber(got.Y), got.Align, tt.wantX, tt.wantY, tt.wantAlign)
			}
			if !got.Above {
				t.Errorf("placeChartTooltip() Above = false, want true")
			}
		})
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
		{"Short", 30, "Short"},
		{strings.Repeat("a", 30), 30, strings.Repeat("a", 30)},
		{strings.Repeat("a", 31), 30, strings.Repeat("a", 29) + "…"},
		{strings.Repeat("é", 31), 30, strings.Repeat("é", 29) + "…"},
	}
	for _, tt := range tests {
		if got := truncateLabel(tt.in, tt.max); got != tt.want {
			t.Errorf("truncateLabel(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

// TestSvgNumber checks that svgNumber rounds to one decimal and leaves out trailing zeros.
func TestSvgNumber(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value float64
		want  string
	}{
		{24, "24"},
		{33.333333, "33.3"},
		{107.25, "107.3"},
		{0, "0"},
		{82.96, "83"},
	}
	for _, tt := range tests {
		if got := svgNumber(tt.value); got != tt.want {
			t.Errorf("svgNumber(%v) = %q, want %q", tt.value, got, tt.want)
		}
	}
}

// TestSvgPoints checks that svgPoints rounds each coordinate and separates the points with a space, and that no points
// give an empty string.
func TestSvgPoints(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		points []svgPoint
		want   string
	}{
		{"no points", nil, ""},
		{"two points", []svgPoint{{10, 0}, {20, 5.55}}, "10,0 20,5.6"},
	}
	for _, tt := range tests {
		if got := svgPoints(tt.points...); got != tt.want {
			t.Errorf("svgPoints() with %s = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestColumnChartRenders checks that columnChart renders the accessible name, the highlight, the tooltip classes, the
// focusable bars and the change in the tooltip, and that a bar without tooltip lines renders without a panic.
func TestColumnChartRenders(t *testing.T) {
	t.Parallel()
	items := []columnChartItem{
		{Label: "2024", Value: 9, Tooltip: []string{"2024", "9 playthroughs completed"}},
		{
			Label: "2025", Value: 14, Highlight: true, Tooltip: []string{"2025", "14 playthroughs completed"},
			Change: &statChange{Diff: 5, Previous: "2024"},
		},
		{Label: "2026", Value: 0},
	}
	var buf bytes.Buffer
	if err := columnChart(newColumnChart("Test chart", items)).Render(t.Context(), &buf); err != nil {
		t.Fatalf("columnChart() Render failed: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`aria-label="Test chart"`,
		`class="chart__bar chart__bar--highlight"`,
		`<foreignObject class="chart__tooltip chart__tooltip--center chart__tooltip--above"`,
		`<line class="chart__axis" x1="0" x2="600" y1="190" y2="190"></line>`,
		`tabindex="0"`,
		`class="stat-change stat-change--up"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("columnChart() output does not contain %s", want)
		}
	}
}

// TestBarChartRenders checks that barChart renders the accessible name, the shapes hidden from screen readers, the cut
// label, the value of an empty bar, the tooltips, and one focusable hit area over the full width of each row.
func TestBarChartRenders(t *testing.T) {
	t.Parallel()
	items := []barChartItem{
		{Label: strings.Repeat("a", 30), Value: 2, Tooltip: []string{"Long name", "2 playthroughs"}},
		{Label: "b", Value: 0, Muted: true, Tooltip: []string{"b", "0 playthroughs"}},
	}
	var buf bytes.Buffer
	if err := barChart(newBarChart("Test chart", items)).Render(t.Context(), &buf); err != nil {
		t.Fatalf("barChart() Render failed: %v", err)
	}
	html := strings.Join(strings.Fields(buf.String()), " ")
	for _, want := range []string{
		`viewBox="0 0 600 80" role="group" aria-label="Test chart"`,
		`<g aria-hidden="true">`,
		`<text class="chart__row-label" text-anchor="end" x="150" y="27">` + strings.Repeat("a", 21) + `…</text>`,
		`<rect class="chart__bar chart__bar--highlight" x="160" y="11" width="380" height="22" rx="3">`,
		`<rect class="chart__bar" x="160" y="47" width="0" height="22" rx="3">`,
		`<text class="chart__value" x="166" y="63">0</text>`,
		`<g class="chart__hit" tabindex="0" role="img" aria-label="b, 0 playthroughs">`,
		`<rect class="chart__hit-area" x="0" y="40" width="600" height="36" rx="4">`,
		`<foreignObject class="chart__tooltip chart__tooltip--start`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("barChart() output does not contain %s", want)
		}
	}
}
