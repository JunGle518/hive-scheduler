package scheduler

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCronParser_ValidExpressions(t *testing.T) {
	p := NewCronParser()
	cases := []string{
		"0 0 12 * * *",    // every day at 12:00:00
		"0 */5 * * * *",   // every 5 minutes
		"0 0 0 1 1 *",     // midnight on Jan 1
		"0 30 9 * * 1-5",  // weekdays at 9:30
		"15,45 0 * * * *", // at :15 and :45 every hour
		"0 0 0 * * 0",     // Sundays
		"* * * * * *",     // every second (6 fields all *)
	}
	for _, expr := range cases {
		t.Run(expr, func(t *testing.T) {
			cron, err := p.Parse(expr)
			if err != nil {
				t.Fatalf("parse %q failed: %v", expr, err)
			}
			if cron == nil {
				t.Fatalf("nil cron for %q", expr)
			}
		})
	}
}

func TestCronParser_InvalidFormat(t *testing.T) {
	p := NewCronParser()
	cases := []string{
		"",                // empty
		"0 0 12 * *",      // only 5 fields
		"0 0 12 * * * *",  // 7 fields
		"0 0 12 * * *  *", // 8 fields
		"a b c d e f",
	}
	for _, expr := range cases {
		t.Run(expr, func(t *testing.T) {
			_, err := p.Parse(expr)
			if err == nil {
				t.Errorf("expected error for %q, got nil", expr)
				return
			}
			if expr == "" {
				return
			}
			if !errors.Is(err, ErrInvalidCronFormat) && !strings.Contains(err.Error(), "invalid") {
				t.Errorf("expected format error for %q, got: %v", expr, err)
			}
		})
	}
}

func TestCronParser_InvalidFieldValues(t *testing.T) {
	p := NewCronParser()
	cases := []string{
		"60 0 12 * * *",  // second=60 (invalid)
		"0 60 12 * * *",  // minute=60
		"0 0 24 * * *",   // hour=24
		"0 0 12 32 * *",  // day=32
		"0 0 12 * 13 *",  // month=13
		"0 0 12 * * 7",   // weekday=7
		"abc 0 12 * * *", // non-numeric
	}
	for _, expr := range cases {
		t.Run(expr, func(t *testing.T) {
			_, err := p.Parse(expr)
			if err == nil {
				t.Errorf("expected error for %q, got nil", expr)
			}
		})
	}
}

func TestCronParser_Cache(t *testing.T) {
	p := NewCronParser()
	expr := "0 0 12 * * *"
	c1, err := p.Parse(expr)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := p.Parse(expr)
	if err != nil {
		t.Fatal(err)
	}
	if c1 != c2 {
		t.Error("expected cached result to be the same pointer")
	}
}

func TestCronExpression_Matches(t *testing.T) {
	// 0 30 9 * * * = every day at 9:30:00
	cron, err := NewCronParser().Parse("0 30 9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	matchingTime := time.Date(2026, 1, 15, 9, 30, 0, 0, time.UTC)
	if !cron.matches(matchingTime) {
		t.Errorf("expected 2026-01-15 09:30:00 to match")
	}
	nonMatchingTime := time.Date(2026, 1, 15, 9, 31, 0, 0, time.UTC)
	if cron.matches(nonMatchingTime) {
		t.Errorf("expected 2026-01-15 09:31:00 NOT to match")
	}
}

func TestCronExpression_Next_BasicCase(t *testing.T) {
	// 0 0 12 * * * = every day at 12:00:00
	cron, err := NewCronParser().Parse("0 0 12 * * *")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	next := cron.Next(start)
	expected := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	if !next.Equal(expected) {
		t.Errorf("Next() = %v, want %v", next, expected)
	}
}

func TestCronExpression_Next_DayRollover(t *testing.T) {
	// 0 0 9 * * * = every day at 9:00:00
	cron, err := NewCronParser().Parse("0 0 9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	// 10:00 should roll to next day 9:00
	start := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	next := cron.Next(start)
	expected := time.Date(2026, 1, 16, 9, 0, 0, 0, time.UTC)
	if !next.Equal(expected) {
		t.Errorf("Next() = %v, want %v", next, expected)
	}
}

func TestCronExpression_NextN(t *testing.T) {
	// Every minute at second 0
	cron, err := NewCronParser().Parse("0 * * * * *")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	times := cron.NextN(start, 5)
	if len(times) != 5 {
		t.Fatalf("expected 5 times, got %d", len(times))
	}
	for i := 1; i < len(times); i++ {
		if !times[i].After(times[i-1]) {
			t.Errorf("times must be strictly increasing: %v", times)
		}
	}
}

func TestCronExpression_Contains(t *testing.T) {
	cron := &CronExpression{
		Second: []int{0, 15, 30, 45},
	}
	if !cron.contains(cron.Second, 0) {
		t.Error("expected to contain 0")
	}
	if !cron.contains(cron.Second, 30) {
		t.Error("expected to contain 30")
	}
	if cron.contains(cron.Second, 10) {
		t.Error("expected NOT to contain 10")
	}
}

func TestCronExpression_String(t *testing.T) {
	cron, err := NewCronParser().Parse("0 0 12 * * *")
	if err != nil {
		t.Fatal(err)
	}
	s := cron.String()
	// String() output is the 6 fields: second minute hour day month weekday
	// For "0 0 12 * * *", expect "0" (second) and "12" (hour)
	if !strings.Contains(s, "0") || !strings.Contains(s, "12") {
		t.Errorf("expected String() to contain parsed values, got: %s", s)
	}
}

func BenchmarkCronParser_Parse(b *testing.B) {
	p := NewCronParser()
	for i := 0; i < b.N; i++ {
		_, _ = p.Parse("0 0 12 * * *")
	}
}

func BenchmarkCronExpression_Next(b *testing.B) {
	cron, _ := NewCronParser().Parse("0 0 12 * * *")
	start := time.Now()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = cron.Next(start)
	}
}

func TestCronParser_DedupAndSort(t *testing.T) {
	p := NewCronParser()
	c, err := p.Parse("1-5,3,4,1 * * * * *")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{1, 2, 3, 4, 5}
	if len(c.Second) != len(want) {
		t.Fatalf("got %v, want %v", c.Second, want)
	}
	for i, v := range want {
		if c.Second[i] != v {
			t.Errorf("Second[%d] = %d, want %d", i, c.Second[i], v)
		}
	}
}

func TestCronParser_DedupStarSlash(t *testing.T) {
	p := NewCronParser()
	c, err := p.Parse("*/10 * * * * *")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{0, 10, 20, 30, 40, 50}
	if len(c.Second) != len(want) {
		t.Fatalf("got %v, want %v", c.Second, want)
	}
	for i, v := range want {
		if c.Second[i] != v {
			t.Errorf("Second[%d] = %d, want %d", i, c.Second[i], v)
		}
	}
}
