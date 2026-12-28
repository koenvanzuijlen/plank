package server

import (
	"bytes"
	"strings"
	"testing"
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
