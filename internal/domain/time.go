package domain

import (
	"time"
)

// Time is a convenience alias used to make JSON timestamps readable.
type Time = time.Time

// CreatedAt marshals time.Time to RFC3339 in JSON.
type CreatedAt struct {
	time.Time
}

// NewCreatedAt returns a CreatedAt for the current time.
func NewCreatedAt() CreatedAt {
	return CreatedAt{time.Now().UTC()}
}

// UnmarshalJSON implements json.Unmarshaler and accepts RFC3339 strings.
func (ct *CreatedAt) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) >= 2 && s[0] == '"' {
		s = s[1 : len(s)-1]
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return err
	}
	ct.Time = t
	return nil
}

// MarshalJSON implements json.Marshaler.
func (ct CreatedAt) MarshalJSON() ([]byte, error) {
	return []byte(`"` + ct.Time.UTC().Format(time.RFC3339) + `"`), nil
}