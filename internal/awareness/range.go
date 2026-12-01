package awareness

import (
	"strings"
	"time"
)

const (
	RangeToday = "today"
	Range1h = "1h"
	Range24h = "24h"
	Range7d    = "7d"
	Range30d   = "30d"
	RangeAll   = "all"
)

// Period describes a stats window in the app timezone.
type Period struct {
	Range      string
	Start      time.Time
	End        time.Time
	BucketKind string // two_hour | daily
	MaxBuckets int
}

// NormalizeRange returns a supported range key.
func NormalizeRange(raw string) string {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "", RangeToday:
		return RangeToday
	case Range1h:
		return Range1h
	case Range24h:
		return Range24h
	case Range7d, "7":
		return Range7d
	case Range30d, "30":
		return Range30d
	case RangeAll:
		return RangeAll
	default:
		return RangeToday
	}
}

// PeriodForRange builds inclusive [Start, End] bounds for aggregation.
func PeriodForRange(rangeKey string, now time.Time, loc *time.Location) Period {
	rangeKey = NormalizeRange(rangeKey)
	if loc == nil {
		loc = time.Local
	}
	now = now.In(loc)
	end := now

	switch rangeKey {
 case Range1h,Range24h:
  count,step,kind:=60,time.Minute,"minute"
  if rangeKey==Range24h{count,step,kind=24,time.Hour,"hour"}
  end=now.Truncate(time.Second)
  return Period{Range:rangeKey,Start:end.Add(time.Second).Add(-time.Duration(count)*step),End:end,BucketKind:kind,MaxBuckets:count}
	case Range7d:
		start := startOfDay(now.AddDate(0, 0, -6), loc)
		return Period{
			Range:      Range7d,
			Start:      start,
			End:        end,
			BucketKind: "daily",
			MaxBuckets: 7,
		}
	case Range30d:
		start := startOfDay(now.AddDate(0, 0, -29), loc)
		return Period{
			Range:      Range30d,
			Start:      start,
			End:        end,
			BucketKind: "daily",
			MaxBuckets: 30,
		}
	case RangeAll:
		start := startOfDay(now.AddDate(-1, 0, 0), loc) // up to 365 daily buckets
		return Period{
			Range:      RangeAll,
			Start:      start,
			End:        end,
			BucketKind: "daily",
			MaxBuckets: 366,
		}
	default:
		start := startOfDay(now, loc)
		return Period{
			Range:      RangeToday,
			Start:      start,
			End:        end,
			BucketKind: "two_hour",
			MaxBuckets: 12,
		}
	}
}

func startOfDay(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func dayIndex(start, t time.Time, loc *time.Location) int {
	s := startOfDay(start.In(loc), loc)
	tt := startOfDay(t.In(loc), loc)
	// Calendar days, not elapsed 24-hour intervals (DST days may be 23 or 25 hours).
	sy, sm, sd := s.Date()
	ty, tm, td := tt.Date()
	return int(time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC).Sub(time.Date(sy, sm, sd, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
}
