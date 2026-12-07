package application

import (
	"testing"
	"time"
)

func TestReportBucketsUseCalendarBoundaries(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 3, 7, 0, 0, 0, 0, zone)
	last := first.AddDate(0, 0, 3)
	start, end, labels := (reportSpan{first, last}).buckets("day")
	if len(labels) != 3 || labels[1] != "2026-03-08" || end[1].Sub(start[1]) != 23*time.Hour {
		t.Fatal("day buckets must follow local dates across daylight saving time")
	}
	_, _, weeks := (reportSpan{first, last}).buckets("week")
	if len(weeks) != 2 || weeks[1] != "2026-03-09" {
		t.Fatal("weeks must start on Monday and respect partial periods")
	}
	_, _, months := (reportSpan{first, first.AddDate(0, 1, 0)}).buckets("month")
	if len(months) != 2 || months[1] != "2026-04-01" {
		t.Fatal("months must follow calendar boundaries")
	}
	apia, err := time.LoadLocation("Pacific/Apia")
	if err != nil {
		t.Fatal(err)
	}
	december := func(day int) time.Time { return time.Date(2011, 12, day, 0, 0, 0, 0, time.UTC) }
	span := reportSpan{localBoundary(december(29), apia), localBoundary(december(31), apia)}
	_, _, dates := span.buckets("day")
	if len(dates) != 1 || dates[0] != "2011-12-29" {
		t.Fatal("a skipped civil date cannot produce a duplicate or zero-length bucket")
	}
}
