package calendar

import (
	"time"
)

// DateKey formats a time.Time as YYYY-MM-DD in its location for holiday lookup.
func DateKey(t time.Time) string {
	return t.Format("2006-01-02")
}

// BusinessCalendar calculates deadlines using either Calendar Days (D04 aging,
// payment due dates) or Business Days (internal pending SLA, DPJP telaah SLA),
// accounting for weekends (Saturday, Sunday) and RSAS public_holidays.
type BusinessCalendar struct {
	holidays map[string]struct{}
	loc      *time.Location
}

// NewBusinessCalendar initializes a calendar with the given holiday dates and timezone.
// If loc is nil, Asia/Makassar (WITA) is attempted with UTC fallback.
func NewBusinessCalendar(holidays []time.Time, loc *time.Location) *BusinessCalendar {
	if loc == nil {
		var err error
		loc, err = time.LoadLocation("Asia/Makassar")
		if err != nil {
			loc = time.UTC
		}
	}
	hmap := make(map[string]struct{}, len(holidays))
	for _, h := range holidays {
		hmap[DateKey(h.In(loc))] = struct{}{}
	}
	return &BusinessCalendar{
		holidays: hmap,
		loc:      loc,
	}
}

// IsBusinessDay returns true if date is Monday-Friday and not in public_holidays.
func (c *BusinessCalendar) IsBusinessDay(date time.Time) bool {
	d := date.In(c.loc)
	wd := d.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return false
	}
	_, isHoliday := c.holidays[DateKey(d)]
	return !isHoliday
}

// AddBusinessDays returns the date after advancing n business days from start.
// If n <= 0, returns the normalized start date (00:00:00 in calendar timezone).
func (c *BusinessCalendar) AddBusinessDays(start time.Time, n int) time.Time {
	cur := normalizeDate(start.In(c.loc))
	if n <= 0 {
		return cur
	}
	added := 0
	for added < n {
		cur = cur.AddDate(0, 0, 1)
		if c.IsBusinessDay(cur) {
			added++
		}
	}
	return cur
}

// AddCalendarDays returns the date after advancing n calendar days from start.
func (c *BusinessCalendar) AddCalendarDays(start time.Time, n int) time.Time {
	cur := normalizeDate(start.In(c.loc))
	return cur.AddDate(0, 0, n)
}

// CalendarDaysBetween returns whole calendar days between start and end (end - start).
func (c *BusinessCalendar) CalendarDaysBetween(start, end time.Time) int {
	s := normalizeDate(start.In(c.loc))
	e := normalizeDate(end.In(c.loc))
	return int(e.Sub(s).Hours() / 24)
}

// BusinessDaysBetween counts business days strictly after start up to and including end.
// Returns 0 if end <= start.
func (c *BusinessCalendar) BusinessDaysBetween(start, end time.Time) int {
	s := normalizeDate(start.In(c.loc))
	e := normalizeDate(end.In(c.loc))
	if !e.After(s) {
		return 0
	}
	count := 0
	for cur := s.AddDate(0, 0, 1); !cur.After(e); cur = cur.AddDate(0, 0, 1) {
		if c.IsBusinessDay(cur) {
			count++
		}
	}
	return count
}

func normalizeDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
