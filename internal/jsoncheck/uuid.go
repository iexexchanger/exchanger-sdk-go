package jsoncheck

import "regexp"

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-(?:[0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)

// UUID accepts the five hexadecimal groups used by file reservations and
// webhook identifiers. Compare UUIDs without regard to case for lookups,
// but keep the exact signed header text for delivery verification.
func UUID(value string) bool {
	return uuidShape.MatchString(value)
}
