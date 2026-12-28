package server

import (
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// TestNewTimelineChart checks the placement of a bar clipped at the start, a bar clipped at the end, a diamond and a
// one-day bar, the months and the line for today, in 2026. The tooltips cover each vertical placement: below the row,
// above it, and filling the chart from the bottom and from the top when neither side has room.
func TestNewTimelineChart(t *testing.T) {
	t.Parallel()
	diamond := timelineItem{
		Label:   "C",
		Start:   timelineDate(t, "2026-07-02"),
		Marker:  true,
		Outcome: database.PlaythroughOutcomeCompleted,
		Tooltip: []string{"C"},
	}
	items := []timelineItem{
		timelineBar(t, "A", "2025-11-10", "2026-05-12"),
		timelineBar(t, strings.Repeat("B", 31), "2026-12-20", "2027-01-05"),
		diamond,
		timelineBar(t, "D", "2026-03-01", "2026-03-01"),
	}
	today := timelineDate(t, "2026-12-14")

	chart := newTimelineChart("Timeline", 2026, items, &today)
	if len(chart.Rows) != len(items) || len(chart.Hits) != len(items) {
		t.Fatalf("newTimelineChart() has %d rows and %d hits, want %d of each",
			len(chart.Rows), len(chart.Hits), len(items))
	}
	if len(chart.Months) != 12 {
		t.Fatalf("newTimelineChart() has %d months, want 12", len(chart.Months))
	}

	a, b, c, d := chart.Rows[0], chart.Rows[1], chart.Rows[2], chart.Rows[3]
	aHit, bHit, cHit, dHit := chart.Hits[0], chart.Hits[1], chart.Hits[2], chart.Hits[3]
	jan, feb, dec := chart.Months[0], chart.Months[1], chart.Months[11]
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"Label", chart.Label, "Timeline"},
		{"Height", svgNumber(chart.Height), "152"},
		{"AxisY", svgNumber(chart.AxisY), "128"},
		{"A BarPath", a.BarPath, "M230,14 H429.5 A3,3 0 0 1 432.5,17 V29 A3,3 0 0 1 429.5,32 H230 L224,23 Z"},
		{"A RowY", svgNumber(a.RowY), "8"},
		{"A description", aHit.Description, "A"},
		{"A tooltip X", svgNumber(aHit.Tooltip.X), "230"},
		{"A tooltip Y", svgNumber(aHit.Tooltip.Y), "38"},
		{"A tooltip Align", string(aHit.Tooltip.Align), "start"},
		{"A tooltip Above", boolString(aHit.Tooltip.Above), "false"},
		{"A tooltip size", svgNumber(aHit.Tooltip.Width) + "x" + svgNumber(aHit.Tooltip.Height), "320x96"},
		{"A Item", a.Item.Label, "A"},
		{"B Label", b.Label, strings.Repeat("B", 29) + "…"},
		{
			"B BarPath", b.BarPath,
			"M774.6,44 H790 L796,53 L790,62 H774.6 A3,3 0 0 1 771.6,59 V47 A3,3 0 0 1 774.6,44 Z",
		},
		{"B tooltip X", svgNumber(bHit.Tooltip.X), "470"},
		{"B tooltip Y", svgNumber(bHit.Tooltip.Y), "56"},
		{"B tooltip Align", string(bHit.Tooltip.Align), "end"},
		{"B tooltip Above", boolString(bHit.Tooltip.Above), "false"},
		{"C MarkerPoints", c.MarkerPoints, "510,76 517,83 510,90 503,83"},
		{"C RowY", svgNumber(c.RowY), "68"},
		{"C Item Marker", boolString(c.Item.Marker), "true"},
		{"C tooltip X", svgNumber(cHit.Tooltip.X), "197"},
		{"C tooltip Y", svgNumber(cHit.Tooltip.Y), "0"},
		{"C tooltip Align", string(cHit.Tooltip.Align), "end"},
		{"C tooltip Above", boolString(cHit.Tooltip.Above), "true"},
		{
			"D BarPath", d.BarPath,
			"M322.5,104 H322.5 A2,2 0 0 1 324.5,106 V120 A2,2 0 0 1 322.5,122 " +
				"H322.5 A2,2 0 0 1 320.5,120 V106 A2,2 0 0 1 322.5,104 Z",
		},
		{"D tooltip X", svgNumber(dHit.Tooltip.X), "320.5"},
		{"D tooltip Y", svgNumber(dHit.Tooltip.Y), "2"},
		{"D tooltip Align", string(dHit.Tooltip.Align), "start"},
		{"D tooltip Above", boolString(dHit.Tooltip.Above), "true"},
		{"Months[0] X", svgNumber(jan.X), "230"},
		{"Months[0] LabelX", svgNumber(jan.LabelX), "253.8"},
		{"Months[0] Name", jan.Name, "Jan"},
		{"Months[1] X", svgNumber(feb.X), "277.6"},
		{"Months[11] X", svgNumber(dec.X), "742.4"},
		{"Months[11] LabelX", svgNumber(dec.LabelX), "766.2"},
		{"Months[11] Name", dec.Name, "Dec"},
		{"ShowToday", boolString(chart.ShowToday), "true"},
		{"TodayX", svgNumber(chart.TodayX), "763.9"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("newTimelineChart() %s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}

// timelineBar returns a completed timeline item from start to end, both in the form 2006-01-02.
func timelineBar(t *testing.T, label, start, end string) timelineItem {
	t.Helper()
	return timelineItem{
		Label:   label,
		Start:   timelineDate(t, start),
		End:     timelineDate(t, end),
		Outcome: database.PlaythroughOutcomeCompleted,
		Tooltip: []string{label},
	}
}

// boolString returns "true" or "false", so a table of strings can hold a bool.
func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// TestNewTimelineChartFullYear checks that a bar from 1 January to 31 December fills the plot without arrows, in a
// year with 365 days and in a leap year. A chart with one row is still high enough for its tooltip.
func TestNewTimelineChartFullYear(t *testing.T) {
	t.Parallel()
	tests := []struct {
		year  int
		start string
		end   string
	}{
		{2026, "2026-01-01", "2026-12-31"},
		{2028, "2028-01-01", "2028-12-31"},
	}
	const wantPath = "M233,14 H787 A3,3 0 0 1 790,17 V29 A3,3 0 0 1 787,32 " +
		"H233 A3,3 0 0 1 230,29 V17 A3,3 0 0 1 233,14 Z"
	for _, tt := range tests {
		chart := newTimelineChart("Timeline", tt.year, []timelineItem{timelineBar(t, "A", tt.start, tt.end)}, nil)
		if got := chart.Rows[0].BarPath; got != wantPath {
			t.Errorf("newTimelineChart(%d) BarPath = %q, want %q", tt.year, got, wantPath)
		}
		if got := svgNumber(chart.Height); got != "96" {
			t.Errorf("newTimelineChart(%d) Height = %q, want %q", tt.year, got, "96")
		}
	}
}

// TestNewTimelineChartArrows checks which ends of a bar in 2026 get an arrow. An end gets an arrow only when the
// playthrough goes on outside the year.
func TestNewTimelineChartArrows(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		start     string
		end       string
		wantStart bool
		wantEnd   bool
	}{
		{"inside the year", "2026-03-01", "2026-04-01", false, false},
		{"starts on 31 December of the year before", "2025-12-31", "2026-04-01", true, false},
		{"ends on 31 December", "2026-03-01", "2026-12-31", false, false},
		{"ends on 1 January of the next year", "2026-03-01", "2027-01-01", false, true},
		{"longer than the year", "2025-12-31", "2027-01-01", true, true},
	}
	for _, tt := range tests {
		chart := newTimelineChart("Timeline", 2026, []timelineItem{timelineBar(t, "A", tt.start, tt.end)}, nil)
		path := chart.Rows[0].BarPath
		if got := strings.Contains(path, "L224,23"); got != tt.wantStart {
			t.Errorf("newTimelineChart() %s: start arrow = %v, want %v", tt.name, got, tt.wantStart)
		}
		if got := strings.Contains(path, "L796,23"); got != tt.wantEnd {
			t.Errorf("newTimelineChart() %s: end arrow = %v, want %v", tt.name, got, tt.wantEnd)
		}
	}
}

// TestNewTimelineChartToday checks that the line for today shows only when today is in the year of the chart, from
// 1 January to 31 December.
func TestNewTimelineChartToday(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		today *time.Time
		want  bool
	}{
		{"last day of the year before", new(timelineDate(t, "2025-12-31")), false},
		{"first day of the year", new(timelineDate(t, "2026-01-01")), true},
		{"last day of the year", new(timelineDate(t, "2026-12-31")), true},
		{"first day of the next year", new(timelineDate(t, "2027-01-01")), false},
		{"no today", nil, false},
	}
	for _, tt := range tests {
		chart := newTimelineChart("Timeline", 2026, nil, tt.today)
		if chart.ShowToday != tt.want {
			t.Errorf("newTimelineChart() %s: ShowToday = %v, want %v", tt.name, chart.ShowToday, tt.want)
		}
	}
}
