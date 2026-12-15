package tasks

import (
	"fmt"
	"slices"
	"time"

	"github.com/teambition/rrule-go"
)

// ComputeNextDueDate computes the next occurrence from an RRULE string after the given time.
// When the rule includes an explicit DTSTART, it is preserved so that COUNT and UNTIL
// constraints are evaluated relative to the original start. For bare rules without
// DTSTART, `after` is used as the starting point.
func ComputeNextDueDate(rruleStr string, after time.Time) (time.Time, error) {
	rule, err := parseTaskRRule(rruleStr)
	if err != nil {
		return time.Time{}, err
	}
	if rule.OrigOptions.Dtstart.IsZero() {
		rule.DTStart(after)
	}
	next := rule.After(after, false)
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("no next occurrence for recurrence rule %q after %s", rruleStr, after.Format("2006-01-02"))
	}
	return next, nil
}

// nextTaskDueDate computes the next stored calendar date for a recurring task.
func nextTaskDueDate(rule, dueDate string) (string, error) {
	date, err := time.Parse(time.DateOnly, dueDate)
	if err != nil {
		return "", fmt.Errorf("cannot parse due_date %q: %w", dueDate, err)
	}
	next, err := ComputeNextDueDate(rule, date)
	if err != nil {
		return "", err
	}
	return next.Format(time.DateOnly), nil
}

// ValidateRRule checks whether a rule can be used with date-only task occurrences.
func ValidateRRule(rruleStr string) error {
	_, err := parseTaskRRule(rruleStr)
	return err
}

func parseTaskRRule(rruleStr string) (*rrule.RRule, error) {
	rule, err := rrule.StrToRRule(rruleStr)
	if err != nil {
		return nil, fmt.Errorf("invalid recurrence rule: %w", err)
	}
	opts := rule.OrigOptions
	if opts.Freq > rrule.DAILY {
		return nil, fmt.Errorf("task recurrence frequency must be DAILY, WEEKLY, MONTHLY, or YEARLY")
	}
	// The recurrence cursor is a UTC date, so every occurrence must land at UTC midnight.
	if start := opts.Dtstart; !start.IsZero() &&
		(start.Location() != time.UTC || start != start.Truncate(24*time.Hour)) {
		return nil, fmt.Errorf("task recurrence DTSTART must be a date or midnight UTC")
	}
	for _, values := range [][]int{opts.Byhour, opts.Byminute, opts.Bysecond} {
		if slices.ContainsFunc(values, func(value int) bool { return value != 0 }) {
			return nil, fmt.Errorf("task recurrence time selectors must be zero")
		}
	}
	return rule, nil
}
