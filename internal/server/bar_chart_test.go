package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
)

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
