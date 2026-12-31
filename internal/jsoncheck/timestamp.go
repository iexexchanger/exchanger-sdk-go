package jsoncheck

import (
	"regexp"
	"time"
)

// timestampShape rules out clock and offset components accepted by time.Parse
// outside the API format. A fractional second always starts with a period.
var timestampShape = regexp.MustCompile(
	`^[0-9]{4}-[0-9]{2}-[0-9]{2}T` +
		`(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](?:\.[0-9]+)?` +
		`(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])$`,
)

// Timestamp parses the server's offset-qualified creation or response time.
// Check the calendar with the standard library after validating the wire
// format so a bad offset cannot silently move an event to another day.
func Timestamp(text string) (time.Time, bool) {
	if !timestampShape.MatchString(text) {
		return time.Time{}, false
	}
	value, err := time.Parse(time.RFC3339Nano, text)
	return value, err == nil
}
