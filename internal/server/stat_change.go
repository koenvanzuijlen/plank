package server

import (
	"fmt"
)

// statChange is the change of a number from an earlier period: Diff is the new value minus the earlier value, and
// Previous is the name of the earlier period, such as "2025".
type statChange struct {
	Diff     int
	Previous string
}

// Direction returns "up" for an increase, "down" for a decrease and "" for no change. The value is also the name of the
// trend icon (trending-<direction>) and the CSS modifier stat-change--<direction>.
func (c statChange) Direction() string {
	if c.Diff > 0 {
		return "up"
	}
	if c.Diff < 0 {
		return "down"
	}
	return ""
}

// Amount returns the size of the change without its sign.
func (c statChange) Amount() int {
	return max(c.Diff, -c.Diff)
}

// Label returns the change as words for screen readers and descriptions, such as "Up 5 from 2024", "Down 3 from 2024"
// or "Same as 2024".
func (c statChange) Label() string {
	if c.Diff > 0 {
		return fmt.Sprintf("Up %d from %s", c.Amount(), c.Previous)
	}
	if c.Diff < 0 {
		return fmt.Sprintf("Down %d from %s", c.Amount(), c.Previous)
	}
	return "Same as " + c.Previous
}
