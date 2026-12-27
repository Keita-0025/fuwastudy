package family

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"
)

const (
	DefaultTimezone        = "Asia/Tokyo"
	DefaultDayRolloverHour = 4
)

func LearningDay(now time.Time, timezone string, rolloverHour int) (string, error) {
	loc, err := loadTimezone(timezone)
	if err != nil {
		return "", err
	}
	if rolloverHour < 0 || rolloverHour > 23 {
		return "", fmt.Errorf("invalid day_rollover_hour: %d", rolloverHour)
	}
	local := now.In(loc)
	y, m, d := local.Date()
	if local.Hour() < rolloverHour {
		return time.Date(y, m, d-1, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), nil
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), nil
}

func LearningDayOrDefault(now time.Time, timezone string, rolloverHour int) string {
	day, err := LearningDay(now, timezone, rolloverHour)
	if err == nil {
		return day
	}
	day, err = LearningDay(now, DefaultTimezone, DefaultDayRolloverHour)
	if err == nil {
		return day
	}
	local := now.In(jstLoc)
	y, m, d := local.Date()
	if local.Hour() < DefaultDayRolloverHour {
		return time.Date(y, m, d-1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func NextLearningDayStart(now time.Time, timezone string, rolloverHour int) (time.Time, error) {
	loc, err := loadTimezone(timezone)
	if err != nil {
		return time.Time{}, err
	}
	if rolloverHour < 0 || rolloverHour > 23 {
		return time.Time{}, fmt.Errorf("invalid day_rollover_hour: %d", rolloverHour)
	}
	local := now.In(loc)
	y, m, d := local.Date()
	targetDate := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if local.Hour() >= rolloverHour {
		targetDate = time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
	}
	wantDay := targetDate.Format("2006-01-02")
	ty, tm, td := targetDate.Date()
	cand := time.Date(ty, tm, td, rolloverHour, 0, 0, 0, loc)
	for step := 0; step < 16; step++ {
		candDay, dayErr := LearningDay(cand, timezone, rolloverHour)
		if dayErr == nil && candDay == wantDay && cand.After(now) {
			return cand, nil
		}
		cand = cand.Add(15 * time.Minute)
	}
	return cand, nil
}

func NextLearningDayStartOrDefault(now time.Time, timezone string, rolloverHour int) time.Time {
	next, err := NextLearningDayStart(now, timezone, rolloverHour)
	if err == nil {
		return next
	}
	next, err = NextLearningDayStart(now, DefaultTimezone, DefaultDayRolloverHour)
	if err == nil {
		return next
	}
	local := now.In(jstLoc)
	y, m, d := local.Date()
	if local.Hour() < DefaultDayRolloverHour {
		return time.Date(y, m, d, DefaultDayRolloverHour, 0, 0, 0, jstLoc)
	}
	return time.Date(y, m, d+1, DefaultDayRolloverHour, 0, 0, 0, jstLoc)
}

func loadTimezone(timezone string) (*time.Location, error) {
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		tz = DefaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return loc, nil
}
