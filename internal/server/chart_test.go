package server

import "testing"

// TestSvgNumber checks that svgNumber rounds to one decimal and leaves out trailing zeros.
func TestSvgNumber(t *testing.T) {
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

// TestPlaceChartTooltip checks that placeChartTooltip centers the tooltip on its bar, lines it up with the bar near an
// edge of the chart, and keeps it inside the top of the chart.
func TestPlaceChartTooltip(t *testing.T) {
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
