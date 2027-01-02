package history

import (
	"database/sql/driver"
	"strings"
	"time"

	"modernc.org/sqlite"
)

const sortableDateTime = "2006-01-02T15:04:05.000000000Z"

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("actr_utc_datetime", 1, sqliteUTCDateTime)
}

func sqliteUTCDateTime(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	raw, ok := args[0].(string)
	if !ok {
		return nil, nil
	}
	// The driver historically wrote time.Time.String(), including monotonic data.
	raw, _, _ = strings.Cut(raw, " m=")
	for _, layout := range []string{
		"2006-01-02 15:04:05.999999999 -0700 MST",
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02",
	} {
		if timestamp, err := time.Parse(layout, raw); err == nil {
			return timestamp.UTC().Format(sortableDateTime), nil
		}
	}
	return nil, nil
}
