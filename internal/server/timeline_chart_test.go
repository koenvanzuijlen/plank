package server

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// timelineDate returns the calendar date s, in the form 2006-01-02, at midnight UTC.
func timelineDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatalf("time.Parse(%q) failed: %v", s, err)
	}
	return d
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
		timelineBar(t, "B", "2026-12-20", "2027-01-05"),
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
		{"A X", svgNumber(a.X), "230"},
		{"A Width", svgNumber(a.Width), "202.5"},
		{"A StartArrow", a.StartArrow, "230,14 224,23 230,32"},
		{"A EndArrow", a.EndArrow, ""},
		{"A RowY", svgNumber(a.RowY), "8"},
		{"A description", aHit.Description, "A"},
		{"A tooltip X", svgNumber(aHit.Tooltip.X), "230"},
		{"A tooltip Y", svgNumber(aHit.Tooltip.Y), "38"},
		{"A tooltip Align", string(aHit.Tooltip.Align), "start"},
		{"A tooltip Above", boolString(aHit.Tooltip.Above), "false"},
		{"A tooltip size", svgNumber(aHit.Tooltip.Width) + "x" + svgNumber(aHit.Tooltip.Height), "320x96"},
		{"A Item", a.Item.Label, "A"},
		{"B X", svgNumber(b.X), "771.6"},
		{"B Width", svgNumber(b.Width), "18.4"},
		{"B StartArrow", b.StartArrow, ""},
		{"B EndArrow", b.EndArrow, "790,44 796,53 790,62"},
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
		{"D X", svgNumber(d.X), "320.5"},
		{"D Width", svgNumber(d.Width), "4"},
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

// boolString returns "true" or "false", so a table of strings can hold a bool.
func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// TestNewTimelineChartHeight checks that a short timeline is still high enough for one tooltip.
func TestNewTimelineChartHeight(t *testing.T) {
	t.Parallel()
	tests := []struct {
		items int
		want  string
	}{
		{1, "96"},
		{4, "152"},
	}
	for _, tt := range tests {
		items := make([]timelineItem, 0, tt.items)
		for range tt.items {
			items = append(items, timelineBar(t, "A", "2026-03-01", "2026-04-01"))
		}
		chart := newTimelineChart("Timeline", 2026, items, nil)
		if got := svgNumber(chart.Height); got != tt.want {
			t.Errorf("newTimelineChart() with %d items: Height = %s, want %s", tt.items, got, tt.want)
		}
	}
}

// TestNewTimelineChartFullYear checks that a bar from 1 January to 31 December fills the plot without arrows, in a
// year with 365 days and in a leap year.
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
	for _, tt := range tests {
		chart := newTimelineChart("Timeline", tt.year, []timelineItem{timelineBar(t, "A", tt.start, tt.end)}, nil)
		row := chart.Rows[0]
		got := []string{svgNumber(row.X), svgNumber(row.Width), row.StartArrow, row.EndArrow}
		want := []string{"230", "560", "", ""}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("newTimelineChart(%d) X, Width, StartArrow, EndArrow = %q, want %q", tt.year, got, want)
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
	}
	for _, tt := range tests {
		chart := newTimelineChart("Timeline", 2026, []timelineItem{timelineBar(t, "A", tt.start, tt.end)}, nil)
		row := chart.Rows[0]
		if got := row.StartArrow != ""; got != tt.wantStart {
			t.Errorf("newTimelineChart() %s: start arrow = %v, want %v", tt.name, got, tt.wantStart)
		}
		if got := row.EndArrow != ""; got != tt.wantEnd {
			t.Errorf("newTimelineChart() %s: end arrow = %v, want %v", tt.name, got, tt.wantEnd)
		}
	}
}

// TestNewTimelineChartMarkerTooltip checks that the tooltip of a diamond lines up with the left edge of the diamond when
// the chart has room to the right.
func TestNewTimelineChartMarkerTooltip(t *testing.T) {
	t.Parallel()
	marker := timelineItem{Label: "A", Start: timelineDate(t, "2026-03-01"), Marker: true, Tooltip: []string{"A"}}
	chart := newTimelineChart("Timeline", 2026, []timelineItem{marker}, nil)
	tooltip := chart.Hits[0].Tooltip
	if svgNumber(tooltip.X) != "314.3" || tooltip.Align != chartTooltipStart {
		t.Errorf("newTimelineChart() tooltip = x %s, %s, want x 314.3, start", svgNumber(tooltip.X), tooltip.Align)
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

// TestTimelineChartRenders checks that timelineChart renders a bar and a diamond in the color of their outcome, the
// wide chart, the tooltips, and one hit area over the full width of each row.
func TestTimelineChartRenders(t *testing.T) {
	t.Parallel()
	diamond := timelineItem{
		Label:   "C",
		Start:   timelineDate(t, "2026-07-02"),
		Marker:  true,
		Outcome: database.PlaythroughOutcomePlaying,
		Tooltip: []string{"C"},
	}
	items := []timelineItem{timelineBar(t, "A", "2026-03-01", "2026-04-01"), diamond}

	var buf bytes.Buffer
	if err := timelineChart(newTimelineChart("Timeline", 2026, items, nil)).Render(t.Context(), &buf); err != nil {
		t.Fatalf("timelineChart() Render failed: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`class="chart__svg chart__svg--wide"`,
		`<rect class="chart__bar chart__bar--outcome outcome-color outcome-color--completed"`,
		`<polygon class="chart__bar chart__bar--outcome outcome-color outcome-color--playing" points="`,
		`width="320" height="96"`,
		`<rect class="chart__hit-area" x="0" y="8" width="800" height="30" rx="4">`,
		`<rect class="chart__hit-area" x="0" y="38" width="800" height="30" rx="4">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("timelineChart() output does not contain %s", want)
		}
	}
}
