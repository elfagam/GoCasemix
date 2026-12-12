package calendar

import (
	"testing"
	"time"
)

func TestBusinessCalendar_AddBusinessDays(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Makassar")
	if err != nil {
		t.Fatalf("load Asia/Makassar: %v", err)
	}

	// Thursday 2027-01-14 is a holiday; 2027-01-16 (Sat) & 2027-01-17 (Sun) are weekend.
	holidays := []time.Time{
		time.Date(2027, 1, 14, 0, 0, 0, 0, loc),
	}
	cal := NewBusinessCalendar(holidays, loc)

	// Start: Tuesday 2027-01-12
	start := time.Date(2027, 1, 12, 10, 30, 0, 0, loc)

	// +3 business days (Admin/Koding pending SLA):
	// Wed 13 (1), Thu 14 (holiday), Fri 15 (2), Sat 16 (wknd), Sun 17 (wknd), Mon 18 (3)
	got3 := cal.AddBusinessDays(start, 3)
	want3 := time.Date(2027, 1, 18, 0, 0, 0, 0, loc)
	if !got3.Equal(want3) {
		t.Errorf("AddBusinessDays(+3) = %s, want %s", got3.Format("2006-01-02"), want3.Format("2006-01-02"))
	}

	// +5 business days (Medis pending SLA):
	// Mon 18 (3), Tue 19 (4), Wed 20 (5)
	got5 := cal.AddBusinessDays(start, 5)
	want5 := time.Date(2027, 1, 20, 0, 0, 0, 0, loc)
	if !got5.Equal(want5) {
		t.Errorf("AddBusinessDays(+5) = %s, want %s", got5.Format("2006-01-02"), want5.Format("2006-01-02"))
	}

	// +2 business days (DPJP telaah FRM-016):
	// Wed 13 (1), Thu 14 (holiday), Fri 15 (2)
	got2 := cal.AddBusinessDays(start, 2)
	want2 := time.Date(2027, 1, 15, 0, 0, 0, 0, loc)
	if !got2.Equal(want2) {
		t.Errorf("AddBusinessDays(+2) = %s, want %s", got2.Format("2006-01-02"), want2.Format("2006-01-02"))
	}
}

func TestBusinessCalendar_CalendarDaysAndBetween(t *testing.T) {
	loc := time.UTC
	holidays := []time.Time{
		time.Date(2027, 1, 14, 0, 0, 0, 0, loc),
	}
	cal := NewBusinessCalendar(holidays, loc)

	start := time.Date(2027, 1, 12, 0, 0, 0, 0, loc)
	// Payment due date: tgl_ba + 15 calendar days
	due := cal.AddCalendarDays(start, 15)
	wantDue := time.Date(2027, 1, 27, 0, 0, 0, 0, loc)
	if !due.Equal(wantDue) {
		t.Errorf("AddCalendarDays(+15) = %s, want %s", due.Format("2006-01-02"), wantDue.Format("2006-01-02"))
	}

	if diff := cal.CalendarDaysBetween(start, due); diff != 15 {
		t.Errorf("CalendarDaysBetween = %d, want 15", diff)
	}

	end := time.Date(2027, 1, 18, 0, 0, 0, 0, loc)
	if bdays := cal.BusinessDaysBetween(start, end); bdays != 3 {
		t.Errorf("BusinessDaysBetween(12..18 with 14 holiday) = %d, want 3", bdays)
	}
}
