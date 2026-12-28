package server

import "testing"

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
