package schedule

import (
	"strings"
	"testing"
	"time"
)

// TestParse checks which values Parse accepts, the next time of each accepted value, and the error text of each refused
// value.
func TestParse(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)

	tests := []struct {
		value          string
		wantExpression string
		wantNext       time.Time // zero for a schedule without times
		wantErr        string    // empty for a value that Parse accepts
	}{
		{value: "0 4 * * *", wantExpression: "0 4 * * *", wantNext: time.Date(2026, 12, 23, 4, 0, 0, 0, time.UTC)},
		{value: " 0 4 * * * ", wantExpression: "0 4 * * *", wantNext: time.Date(2026, 12, 23, 4, 0, 0, 0, time.UTC)},
		{value: "@daily", wantExpression: "@daily", wantNext: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)},
		{value: "off"},
		{value: "61 4 * * *", wantErr: `"61 4 * * *" is not a cron expression`},
		{value: "", wantErr: `"" is not a cron expression`},
		{value: "0 0 30 2 *", wantErr: `"0 0 30 2 *" has no time in the future`},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(tt.value)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("Parse(%q) error = %v, want %q", tt.value, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) error = %v, want nil", tt.value, err)
			}
			if got.String() != tt.wantExpression {
				t.Errorf("Parse(%q).String() = %q, want %q", tt.value, got.String(), tt.wantExpression)
			}
			next, ok := got.Next(now)
			if wantOK := !tt.wantNext.IsZero(); ok != wantOK || !next.Equal(tt.wantNext) {
				t.Errorf("Parse(%q).Next() = %v, %v, want %v, %v", tt.value, next, ok, tt.wantNext, wantOK)
			}
		})
	}
}

// TestNextLocation checks that Next computes the time in the location of its argument, not in UTC.
func TestNextLocation(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("LoadLocation() failed: %v", err)
	}
	s, err := Parse("0 4 * * *")
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	next, ok := s.Next(time.Date(2026, 12, 22, 5, 0, 0, 0, loc))
	want := time.Date(2026, 12, 23, 4, 0, 0, 0, loc)
	if !ok || !next.Equal(want) {
		t.Errorf("Next() = %v, %v, want %v, true", next, ok, want)
	}
	if next.Location() != loc {
		t.Errorf("Next() location = %v, want %v", next.Location(), loc)
	}
}

// TestZeroSchedule checks that the zero Schedule has no times and no expression.
func TestZeroSchedule(t *testing.T) {
	t.Parallel()
	var s Schedule
	if next, ok := s.Next(time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)); ok {
		t.Errorf("Next() = %v, true, want false", next)
	}
	if got := s.String(); got != "" {
		t.Errorf("String() = %q, want %q", got, "")
	}
}
