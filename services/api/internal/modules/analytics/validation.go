package analytics

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRangeDays      = 30
	maxRangeDays          = 366
	maxHourlyRangeDays    = 7
	defaultPageLimit      = 10
	defaultInvPageLimit   = 20
	maxPageLimit          = 100
	defaultActivityLimit  = 20
	maxActivityLimit      = 50
	defaultLowStockThresh = 5
	maxLowStockThresh     = 1000
)

// ResolveLocation validates an IANA timezone name and falls back cleanly to UTC.
func ResolveLocation(tz string) (string, *time.Location) {
	cleaned := strings.TrimSpace(tz)
	if cleaned == "" {
		return "UTC", time.UTC
	}
	loc, err := time.LoadLocation(cleaned)
	if err != nil {
		return "UTC", time.UTC
	}
	return cleaned, loc
}

// ParseGranularity validates the requested time-series granularity (default: day).
func ParseGranularity(raw string) (Granularity, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return GranularityDay, nil
	}
	switch Granularity(s) {
	case GranularityHour, GranularityDay, GranularityWeek, GranularityMonth:
		return Granularity(s), nil
	default:
		return "", fmt.Errorf("%w: granularity must be one of hour, day, week, month", ErrInvalidInput)
	}
}

// ParseDateRange parses optional from/to strings (YYYY-MM-DD or RFC3339) in the store timezone.
// Semantics are strictly half-open [From, To):
//   - YYYY-MM-DD for `from` maps to 00:00:00 local time on that date (inclusive).
//   - YYYY-MM-DD for `to` maps to 00:00:00 local time on the FOLLOWING date (so `to` date is included).
//   - RFC3339 timestamps are used directly as exact instants.
func ParseDateRange(rawFrom, rawTo, rawTZ string, now time.Time, g Granularity) (DateRange, error) {
	tzName, loc := ResolveLocation(rawTZ)
	localNow := now.In(loc)
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)

	var fromTime, toTime time.Time
	var err error

	rf := strings.TrimSpace(rawFrom)
	rt := strings.TrimSpace(rawTo)

	if rf == "" && rt == "" {
		toTime = todayStart.AddDate(0, 0, 1)
		fromTime = toTime.AddDate(0, 0, -defaultRangeDays)
	} else {
		if rf == "" {
			toTime, err = parseBoundary(rt, loc, true)
			if err != nil {
				return DateRange{}, fmt.Errorf("%w: invalid 'to' date", ErrInvalidInput)
			}
			fromTime = toTime.AddDate(0, 0, -defaultRangeDays)
		} else {
			fromTime, err = parseBoundary(rf, loc, false)
			if err != nil {
				return DateRange{}, fmt.Errorf("%w: invalid 'from' date", ErrInvalidInput)
			}
			if rt == "" {
				toTime = todayStart.AddDate(0, 0, 1)
			} else {
				toTime, err = parseBoundary(rt, loc, true)
				if err != nil {
					return DateRange{}, fmt.Errorf("%w: invalid 'to' date", ErrInvalidInput)
				}
			}
		}
	}

	if !toTime.After(fromTime) {
		return DateRange{}, fmt.Errorf("%w: 'to' must be after 'from'", ErrInvalidInput)
	}

	span := toTime.Sub(fromTime)
	// Allow +1h margin for DST fall-back days across maxRangeDays.
	if span > time.Duration(maxRangeDays)*24*time.Hour+2*time.Hour {
		return DateRange{}, fmt.Errorf("%w: date range must not exceed %d days", ErrInvalidInput, maxRangeDays)
	}
	if g == GranularityHour && span > time.Duration(maxHourlyRangeDays)*24*time.Hour+2*time.Hour {
		return DateRange{}, fmt.Errorf("%w: hourly granularity supports at most %d days", ErrInvalidInput, maxHourlyRangeDays)
	}

	fromLocal := fromTime.In(loc)
	toLocalInclusive := toTime.Add(-time.Nanosecond).In(loc)

	return DateRange{
		From:     fromTime.UTC(),
		To:       toTime.UTC(),
		TimeZone: tzName,
		FromDate: fromLocal.Format("2006-01-02"),
		ToDate:   toLocalInclusive.Format("2006-01-02"),
	}, nil
}

func parseBoundary(raw string, loc *time.Location, isEnd bool) (time.Time, error) {
	if len(raw) == 10 {
		d, err := time.ParseInLocation("2006-01-02", raw, loc)
		if err != nil {
			return time.Time{}, err
		}
		if isEnd {
			return d.AddDate(0, 0, 1), nil
		}
		return d, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.In(loc), nil
}

// BuildPreviousRange returns the immediately preceding period with identical duration.
func BuildPreviousRange(dr DateRange) DateRange {
	_, loc := ResolveLocation(dr.TimeZone)
	span := dr.To.Sub(dr.From)
	prevTo := dr.From
	prevFrom := prevTo.Add(-span)
	return DateRange{
		From:     prevFrom.UTC(),
		To:       prevTo.UTC(),
		TimeZone: dr.TimeZone,
		FromDate: prevFrom.In(loc).Format("2006-01-02"),
		ToDate:   prevTo.Add(-time.Nanosecond).In(loc).Format("2006-01-02"),
	}
}

// ParsePagination validates page and limit query parameters strictly.
func ParsePagination(rawPage, rawLimit string, defaultLimit int) (page, limit int, err error) {
	page = 1
	limit = defaultLimit
	if s := strings.TrimSpace(rawPage); s != "" {
		n, pErr := strconv.Atoi(s)
		if pErr != nil || n < 1 || n > 100000 {
			return 0, 0, fmt.Errorf("%w: page must be a positive integer", ErrInvalidInput)
		}
		page = n
	}
	if s := strings.TrimSpace(rawLimit); s != "" {
		n, pErr := strconv.Atoi(s)
		if pErr != nil || n < 1 || n > maxPageLimit {
			return 0, 0, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxPageLimit)
		}
		limit = n
	}
	return page, limit, nil
}

// ParseLowStockThreshold validates optional low_stock_threshold parameter.
func ParseLowStockThreshold(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return defaultLowStockThresh, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxLowStockThresh {
		return 0, fmt.Errorf("%w: low_stock_threshold must be between 1 and %d", ErrInvalidInput, maxLowStockThresh)
	}
	return n, nil
}

// ParseActivityLimit validates optional limit parameter for recent activity.
func ParseActivityLimit(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return defaultActivityLimit, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxActivityLimit {
		return 0, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxActivityLimit)
	}
	return n, nil
}

// CompareMoney computes exact delta and percentage change using big.Rat (zero float64).
// Returns nil ChangePercent when previous is zero.
func CompareMoney(currentStr, previousStr string) MetricComparison {
	curr := parseRat(currentStr)
	prev := parseRat(previousStr)
	delta := new(big.Rat).Sub(curr, prev)

	comp := MetricComparison{
		Previous: prev.FloatString(2),
		Delta:    delta.FloatString(2),
	}
	if prev.Sign() != 0 {
		pct := new(big.Rat).Quo(delta, prev)
		pct.Mul(pct, big.NewRat(100, 1))
		formatted := pct.FloatString(2)
		comp.ChangePercent = &formatted
	}
	return comp
}

// CompareCount computes exact delta and percentage change for integer counts.
func CompareCount(current, previous int64) CountComparison {
	delta := current - previous
	comp := CountComparison{
		Previous: previous,
		Delta:    delta,
	}
	if previous != 0 {
		pct := new(big.Rat).Quo(big.NewRat(delta, 1), big.NewRat(previous, 1))
		pct.Mul(pct, big.NewRat(100, 1))
		formatted := pct.FloatString(2)
		comp.ChangePercent = &formatted
	}
	return comp
}

// FormatRatePercent computes numerator / denominator * 100 rounded to 2 decimal places ("0.00" when denom == 0).
func FormatRatePercent(numerator, denominator int64) string {
	if denominator <= 0 {
		return "0.00"
	}
	r := new(big.Rat).Quo(big.NewRat(numerator, 1), big.NewRat(denominator, 1))
	r.Mul(r, big.NewRat(100, 1))
	return r.FloatString(2)
}

func parseRat(s string) *big.Rat {
	r := new(big.Rat)
	if _, ok := r.SetString(strings.TrimSpace(s)); !ok {
		return new(big.Rat)
	}
	return r
}
