package collector

import (
	"strconv"
	"strings"
	"time"
)

// ShouldTriggerNow evaluates both shorthand schedules (@hourly, @daily, @every 30m)
// AND standard 5-field Cron expressions ("min hour dom month dow", e.g. "0 3 * * *").
func ShouldTriggerNow(expr string, lastSynced *time.Time, now time.Time) bool {
	e := strings.TrimSpace(expr)
	if e == "" {
		return false
	}
	if interval := parseScheduleInterval(e); interval > 0 {
		return lastSynced == nil || now.Sub(*lastSynced) >= interval
	}
	if !MatchesCron5(e, now) {
		return false
	}
	if lastSynced == nil {
		return true
	}
	// Prevent double-firing within the same minute
	return now.Truncate(time.Minute).After(lastSynced.Truncate(time.Minute))
}

// MatchesCron5 matches standard 5-field Cron expressions:
// minute (0-59), hour (0-23), day-of-month (1-31), month (1-12), day-of-week (0-7, 0 & 7 = Sunday).
// Supports *, */step, a,b,c, a-b, and a-b/step.
func MatchesCron5(expr string, t time.Time) bool {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return false
	}
	dow := int(t.Weekday()) // 0=Sun..6=Sat
	return matchCronField(fields[0], t.Minute(), 0, 59, false) &&
		matchCronField(fields[1], t.Hour(), 0, 23, false) &&
		matchCronField(fields[2], t.Day(), 1, 31, false) &&
		matchCronField(fields[3], int(t.Month()), 1, 12, false) &&
		matchCronField(fields[4], dow, 0, 7, true)
}

func matchCronField(spec string, value, minVal, maxVal int, wrapSunday bool) bool {
	if spec == "*" {
		return true
	}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		step := 1
		rangeSpec := part
		if strings.Contains(part, "/") {
			sp := strings.SplitN(part, "/", 2)
			rangeSpec = sp[0]
			n, err := strconv.Atoi(strings.TrimSpace(sp[1]))
			if err != nil || n <= 0 {
				continue
			}
			step = n
		}
		if rangeSpec == "*" {
			if (value-minVal)%step == 0 {
				return true
			}
			continue
		}
		if strings.Contains(rangeSpec, "-") {
			bounds := strings.SplitN(rangeSpec, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || lo > hi || lo < minVal || hi > maxVal {
				continue
			}
			if value >= lo && value <= hi && (value-lo)%step == 0 {
				return true
			}
			if wrapSunday && value == 0 && 7 >= lo && 7 <= hi && (7-lo)%step == 0 {
				return true
			}
			continue
		}
		exact, err := strconv.Atoi(rangeSpec)
		if err != nil || exact < minVal || exact > maxVal {
			continue
		}
		if exact == value || (wrapSunday && value == 0 && exact == 7) {
			return true
		}
	}
	return false
}
