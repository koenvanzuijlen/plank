// Package schedule computes the times of a cron expression.
package schedule

import (
	"fmt"
	"strings"
	"time"

	"github.com/adhocore/gronx"
)

// Schedule is a set of times from a cron expression. The zero value has no times. Create other values with Parse.
type Schedule struct {
	expression string
}

// Parse returns the schedule of the cron expression value, without leading and trailing spaces. The value "off" gives
// a schedule without times. Returns an error if value is not a cron expression, or if it has no time in the future,
// such as 30 February.
func Parse(value string) (Schedule, error) {
	value = strings.TrimSpace(value)

	if value == "off" {
		return Schedule{}, nil
	}

	if !gronx.IsValid(value) {
		return Schedule{}, fmt.Errorf("%q is not a cron expression", value)
	}

	s := Schedule{expression: value}
	_, ok := s.Next(time.Now())
	if !ok {
		return Schedule{}, fmt.Errorf("%q has no time in the future", value)
	}

	return s, nil
}

// Next returns the first time of the schedule after t, in the location of t. ok is false if the schedule has no such
// time.
func (s Schedule) Next(t time.Time) (next time.Time, ok bool) {
	if s.expression == "" {
		return time.Time{}, false
	}

	next, err := gronx.NextTickAfter(s.expression, t, false)
	if err != nil {
		return time.Time{}, false
	}

	return next, true
}

// String returns the cron expression, or an empty string for a schedule without times.
func (s Schedule) String() string {
	return s.expression
}
