package scheduler

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CronExpression represents a parsed cron expression with second-level precision
type CronExpression struct {
	Second     []int
	Minute     []int
	Hour       []int
	DayOfMonth []int
	Month      []int
	DayOfWeek  []int
}

// CronParser parses cron expressions
type CronParser struct {
	expressions map[string]*CronExpression
}

// Errors
var (
	ErrInvalidCronFormat = errors.New("invalid cron expression format: expected 6 fields (second minute hour day month weekday)")
	ErrInvalidCronField  = errors.New("invalid cron field value")
)

// NewCronParser creates a new cron parser
func NewCronParser() *CronParser {
	return &CronParser{
		expressions: make(map[string]*CronExpression),
	}
}

// Parse parses a cron expression string into a CronExpression
// Format: "second minute hour day month weekday"
// All fields support: * (any), numbers, ranges (1-5), steps (*/5), and lists (1,3,5)
func (p *CronParser) Parse(expr string) (*CronExpression, error) {
	// Check cache
	if cron, ok := p.expressions[expr]; ok {
		return cron, nil
	}

	parts := strings.Split(strings.TrimSpace(expr), " ")
	if len(parts) != 6 {
		return nil, ErrInvalidCronFormat
	}

	second, err := p.parseField(parts[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("invalid second field: %w", err)
	}

	minute, err := p.parseField(parts[1], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("invalid minute field: %w", err)
	}

	hour, err := p.parseField(parts[2], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("invalid hour field: %w", err)
	}

	dayOfMonth, err := p.parseField(parts[3], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-month field: %w", err)
	}

	month, err := p.parseField(parts[4], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("invalid month field: %w", err)
	}

	dayOfWeek, err := p.parseField(parts[5], 0, 6)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-week field: %w", err)
	}

	cron := &CronExpression{
		Second:     second,
		Minute:     minute,
		Hour:       hour,
		DayOfMonth: dayOfMonth,
		Month:      month,
		DayOfWeek:  dayOfWeek,
	}

	p.expressions[expr] = cron
	return cron, nil
}

// parseField parses a single cron field
func (p *CronParser) parseField(field string, min, max int) ([]int, error) {
	var result []int

	// Handle wildcard
	if field == "*" {
		for i := min; i <= max; i++ {
			result = append(result, i)
		}
		return result, nil
	}

	// Handle step values (*/n)
	if strings.HasPrefix(field, "*/") {
		stepStr := strings.TrimPrefix(field, "*/")
		step, err := strconv.Atoi(stepStr)
		if err != nil || step <= 0 {
			return nil, fmt.Errorf("invalid step value: %s", stepStr)
		}
		for i := min; i <= max; i += step {
			result = append(result, i)
		}
		return result, nil
	}

	// Handle ranges and lists
	parts := strings.Split(field, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)

		// Check for range
		if strings.Contains(part, "-") {
			rangeParts := strings.Split(part, "-")
			if len(rangeParts) != 2 {
				return nil, fmt.Errorf("invalid range: %s", part)
			}
			start, err := strconv.Atoi(rangeParts[0])
			if err != nil {
				return nil, fmt.Errorf("invalid range start: %s", rangeParts[0])
			}
			end, err := strconv.Atoi(rangeParts[1])
			if err != nil {
				return nil, fmt.Errorf("invalid range end: %s", rangeParts[1])
			}
			if start < min || end > max || start > end {
				return nil, fmt.Errorf("range out of bounds: %d-%d (valid: %d-%d)", start, end, min, max)
			}
			for i := start; i <= end; i++ {
				result = append(result, i)
			}
		} else {
			// Single value
			val, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("invalid value: %s", part)
			}
			if val < min || val > max {
				return nil, fmt.Errorf("value out of bounds: %d (valid: %d-%d)", val, min, max)
			}
			result = append(result, val)
		}
	}

	return dedupAndSort(result), nil
}

// Next calculates the next time this cron expression matches
func (c *CronExpression) Next(now time.Time) time.Time {
	// Start from the next second
	t := now.Add(time.Second)
	t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, t.Location())

	// Max iterations to prevent infinite loops (search within 1 year)
	maxIterations := 366 * 24 * 60 * 60 // seconds in a year

	for i := 0; i < maxIterations; i++ {
		if c.matches(t) {
			return t
		}
		t = t.Add(time.Second)
	}

	// Should never reach here for valid cron expressions
	return time.Time{}
}

// NextN calculates the next N times this cron expression matches
func (c *CronExpression) NextN(now time.Time, n int) []time.Time {
	results := make([]time.Time, 0, n)
	t := now

	for len(results) < n {
		t = c.Next(t)
		if t.IsZero() {
			break
		}
		results = append(results, t)
	}

	return results
}

// matches checks if the given time matches this cron expression
func (c *CronExpression) matches(t time.Time) bool {
	if !c.contains(c.Second, t.Second()) {
		return false
	}

	if !c.contains(c.Minute, t.Minute()) {
		return false
	}

	if !c.contains(c.Hour, t.Hour()) {
		return false
	}

	if !c.contains(c.Month, int(t.Month())) {
		return false
	}

	// Day of month and day of week: typically OR behavior (either matches)
	// Standard cron: day-of-month OR day-of-week unless both are restricted
	dayMatches := c.contains(c.DayOfMonth, t.Day())
	weekdayMatches := c.contains(c.DayOfWeek, int(t.Weekday()))

	// If both fields have restrictions (not "*"), use OR logic
	dayRestricted := len(c.DayOfMonth) != (31 - 1 + 1) // not all 31 values
	weekdayRestricted := len(c.DayOfWeek) != 7         // not all 7 values

	if dayRestricted && weekdayRestricted {
		// OR: match if either day of month or day of week matches
		if !dayMatches && !weekdayMatches {
			return false
		}
	} else if dayRestricted {
		// Only day of month restricted
		if !dayMatches {
			return false
		}
	} else if weekdayRestricted {
		// Only day of week restricted
		if !weekdayMatches {
			return false
		}
	}
	// If neither is restricted, both pass

	return true
}

// contains checks if a value is in a sorted slice
func (c *CronExpression) contains(slice []int, val int) bool {
	// For fields that span full range (e.g., "*"), optimize
	if len(slice) == 0 {
		return false
	}

	// Binary search
	i := 0
	j := len(slice) - 1
	for i <= j {
		mid := (i + j) / 2
		if slice[mid] == val {
			return true
		}
		if slice[mid] < val {
			i = mid + 1
		} else {
			j = mid - 1
		}
	}
	return false
}

// String returns a string representation of the cron expression
func (c *CronExpression) String() string {
	return fmt.Sprintf("%v %v %v %v %v %v",
		intSliceToString(c.Second),
		intSliceToString(c.Minute),
		intSliceToString(c.Hour),
		intSliceToString(c.DayOfMonth),
		intSliceToString(c.Month),
		intSliceToString(c.DayOfWeek))
}

func intSliceToString(s []int) string {
	if len(s) == 0 {
		return ""
	}
	parts := make([]string, len(s))
	for i, v := range s {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

// dedupAndSort removes duplicate values from a slice and sorts it ascending.
// Used to normalize parseField output (e.g. "1-5,3" -> [1,2,3,4,5]).
func dedupAndSort(s []int) []int {
	if len(s) <= 1 {
		return s
	}
	seen := make(map[int]struct{}, len(s))
	out := make([]int, 0, len(s))
	for _, v := range s {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}
