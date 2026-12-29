package collector

import (
	"testing"
	"time"
)

func TestStandard5FieldCronAndShorthand(t *testing.T) {
	// 2026-12-29 is Tuesday (Weekday = 2)
	base := time.Date(2026, 12, 29, 3, 0, 0, 0, time.Local)

	if !MatchesCron5("0 3 * * *", base) {
		t.Fatalf("expected 0 3 * * * to match 03:00")
	}
	if MatchesCron5("15 3 * * *", base) {
		t.Fatalf("expected 15 3 * * * not to match 03:00")
	}
	if !MatchesCron5("*/15 0-6 * * 1,2,3", base) {
		t.Fatalf("expected */15 0-6 * * 1,2,3 to match Tue 03:00")
	}
	if MatchesCron5("0 3 * * 5", base) {
		t.Fatalf("expected Friday-only cron not to match Tuesday")
	}

	// Sunday 7 & 0 equivalence: 2026-12-27 is Sunday
	sun := time.Date(2026, 12, 27, 4, 30, 0, 0, time.Local)
	if !MatchesCron5("30 4 * * 7", sun) || !MatchesCron5("30 4 * * 0", sun) {
		t.Fatalf("expected Sunday 0 and 7 to both match")
	}

	// ShouldTriggerNow prevents double-fire in the same minute
	if !ShouldTriggerNow("0 3 * * *", nil, base) {
		t.Fatalf("expected first run to trigger")
	}
	sameMin := base.Add(15 * time.Second)
	if ShouldTriggerNow("0 3 * * *", &base, sameMin) {
		t.Fatalf("expected same minute not to trigger twice")
	}
	// Shorthand @every 30m
	earlier := base.Add(-31 * time.Minute)
	if !ShouldTriggerNow("@every 30m", &earlier, base) {
		t.Fatalf("expected @every 30m to trigger after 31m")
	}
}
