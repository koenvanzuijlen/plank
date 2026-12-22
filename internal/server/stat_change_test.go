package server

import (
	"bytes"
	"strings"
	"testing"
)

// TestStatChange checks the direction, the amount and the label of an increase, a decrease and no change.
func TestStatChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		diff          int
		wantDirection string
		wantAmount    int
		wantLabel     string
	}{
		{5, "up", 5, "Up 5 from 2024"},
		{-3, "down", 3, "Down 3 from 2024"},
		{0, "", 0, "Same as 2024"},
	}
	for _, tt := range tests {
		change := statChange{Diff: tt.diff, Previous: "2024"}
		if got := change.Direction(); got != tt.wantDirection {
			t.Errorf("statChange{%d}.Direction() = %q, want %q", tt.diff, got, tt.wantDirection)
		}
		if got := change.Amount(); got != tt.wantAmount {
			t.Errorf("statChange{%d}.Amount() = %d, want %d", tt.diff, got, tt.wantAmount)
		}
		if got := change.Label(); got != tt.wantLabel {
			t.Errorf("statChange{%d}.Label() = %q, want %q", tt.diff, got, tt.wantLabel)
		}
	}
}

// TestStatChangeTextRenders checks that an increase and a decrease render a colored trend arrow, the amount without a
// sign and the label for screen readers, and that no change renders as plain text.
func TestStatChangeTextRenders(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		diff       int
		contains   []string
		notContain []string
	}{
		{
			"increase", 5,
			[]string{
				`class="stat-change stat-change--up"`,
				`lucide-trending-up`,
				`<span class="visually-hidden">Up 5 from 2024</span>`,
				` from 2024`,
			},
			nil,
		},
		{
			"decrease", -3,
			[]string{`class="stat-change stat-change--down"`, `lucide-trending-down`, `Down 3 from 2024`},
			[]string{"−", "-3"},
		},
		{"no change", 0, []string{"Same as 2024"}, []string{"stat-change", "lucide"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := statChangeText(statChange{Diff: tt.diff, Previous: "2024"}).Render(t.Context(), &buf); err != nil {
				t.Fatalf("statChangeText() Render failed: %v", err)
			}
			html := buf.String()
			for _, want := range tt.contains {
				if !strings.Contains(html, want) {
					t.Errorf("statChangeText() output does not contain %s", want)
				}
			}
			for _, unwanted := range tt.notContain {
				if strings.Contains(html, unwanted) {
					t.Errorf("statChangeText() output contains %s", unwanted)
				}
			}
		})
	}
}
