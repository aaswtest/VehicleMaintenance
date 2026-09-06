package httpx

import (
	"fmt"
	"strings"
	"time"
)

// DateLayout is the only date format the API accepts or emits.
const DateLayout = "2006-01-02"

// Date is a calendar date with no time or zone.
//
// A service was performed on a day, not at an instant: encoding these as RFC
// 3339 timestamps invites off-by-one-day bugs the moment a client in a negative
// UTC offset renders one.
type Date struct{ time.Time }

func DateOf(t time.Time) Date { return Date{t} }

// NullableDate converts a database pointer into an API pointer.
func NullableDate(t *time.Time) *Date {
	if t == nil {
		return nil
	}
	return &Date{*t}
}

// TimePtr converts an API pointer back into a database pointer.
func (d *Date) TimePtr() *time.Time {
	if d == nil {
		return nil
	}
	t := d.Time
	return &t
}

func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(`"` + d.Format(DateLayout) + `"`), nil
}

func (d *Date) UnmarshalJSON(data []byte) error {
	raw := strings.Trim(string(data), `"`)
	if raw == "" || raw == "null" {
		d.Time = time.Time{}
		return nil
	}
	parsed, err := time.Parse(DateLayout, raw)
	if err != nil {
		return fmt.Errorf("date must be formatted %s", DateLayout)
	}
	d.Time = parsed
	return nil
}

// IsZero reports whether no date was supplied.
func (d Date) IsZero() bool { return d.Time.IsZero() }
