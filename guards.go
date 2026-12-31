package exchanger

import (
	"encoding/json"
	"strconv"
)

// guard inspects the exact JSON representation before decoding a typed result.
// Keeping wire checks separate lets zero-valued booleans and empty lists pass
// without accepting absent or null decision fields by accident.
type guard func(any) bool

// members lists mandatory fields and their checks. Extra keys are deliberately
// ignored so the raw result can carry future server extensions.
type members map[string]guard

// record verifies the presence and shape of all named fields. A nullable
// member must still be present even when its value is explicitly null.
func record(required members) guard {
	return func(value any) bool {
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		for key, check := range required {
			member, exists := object[key]
			if !exists || !check(member) {
				return false
			}
		}
		return true
	}
}

// optional applies a guard only if the server includes the named projection.
// An explicitly null projection is valid only when the guard permits it.
func optional(key string, check guard) guard {
	return func(value any) bool {
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		member, exists := object[key]
		return !exists || check(member)
	}
}

// nullable accepts an explicit null or a value that passes the supplied
// guard. The containing record separately enforces field presence.
func nullable(check guard) guard {
	return func(value any) bool {
		return value == nil || check(value)
	}
}

// all combines independent conditions on a single resource. Stop at the
// first failure to avoid examining members of an invalid shape.
func all(checks ...guard) guard {
	return func(value any) bool {
		for _, check := range checks {
			if !check(value) {
				return false
			}
		}
		return true
	}
}

// collection checks every member, including those after a valid first item.
// An empty array represents a successful query with no matching resources.
func collection(check guard) guard {
	return func(value any) bool {
		items, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			if !check(item) {
				return false
			}
		}
		return true
	}
}

// page bounds the work performed for each paged resource before decoding its
// members into models. The protocol allows at most 100 records per response.
func page(check guard) guard {
	sequence := collection(check)
	return func(value any) bool {
		items, ok := value.([]any)
		return ok && len(items) <= 100 && sequence(value)
	}
}

// text accepts string fields where the empty string is meaningful, for
// example a hidden contact value or a translated status without a name.
func text(value any) bool {
	_, ok := value.(string)
	return ok
}

// nonempty requires actual text for identifiers, decision codes and opaque
// proofs. Whitespace cannot identify a resource.
func nonempty(value any) bool {
	str, ok := value.(string)
	return ok && present(str)
}

// flag checks for an explicit decision without treating false as absent.
// Null and numeric substitutes are rejected.
func flag(value any) bool {
	_, ok := value.(bool)
	return ok
}

// integer recognizes JSON integers that can be represented in Go's int64
// range. It never rounds large identifiers through a floating-point value.
func integer(value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	_, err := number.Int64()
	return err == nil
}

// positiveID distinguishes a real resource identifier from a missing or
// zero identifier, including in a partially populated list.
func positiveID(value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	id, err := number.Int64()
	return err == nil && id > 0
}

// equalID binds an expected numeric path identity to a resource, avoiding
// accidental acceptance of a response for another route.
func equalID(id int64) guard {
	expected := json.Number(strconv.FormatInt(id, 10))
	return func(value any) bool { return value == expected }
}

// withResourceID binds a validated nested resource to the caller's selector.
// An omitted selector lets the server resolve a currency pair to a route.
// Each component of path names an object, ending with the owner of the ID.
func withResourceID(check guard, id int64, path ...string) guard {
	if id == 0 {
		return check
	}
	match := record(members{"id": equalID(id)})
	for index := len(path) - 1; index >= 0; index-- {
		match = record(members{path[index]: match})
	}
	return all(check, match)
}

// objectOrEmpty recognizes a keyed collection, including the API's empty
// array representation. A populated array cannot substitute for an object.
func objectOrEmpty(value any) bool {
	if objectOnly(value) {
		return true
	}
	items, ok := value.([]any)
	return ok && len(items) == 0
}

var (
	objectOnly        = record(nil)
	identifier        = record(members{"id": positiveID})
	statusKey         = record(members{"key": nonempty})
	stringList        = collection(text)
	checkPing         = record(members{"status": nonempty, "site_name": text, "time": nonempty})
	checkHealthReport = record(members{"health": record(members{
		"version": nonempty, "status": nonempty, "client": objectOnly,
		"token": nullable(objectOnly), "quota": nullable(objectOnly), "security": nullable(objectOnly),
		"webhooks": objectOnly, "contracts": objectOnly, "time": nonempty,
	})})
	checkScopeList = record(members{"scopes": collection(record(members{
		"scope": nonempty, "group": text, "title": text, "description": text,
		"risk": text, "grantable": flag, "endpoints": stringList,
	}))})
	usagePeriod = record(members{
		"limit": nullable(integer), "used": integer, "remaining": nullable(integer), "resets_at": nonempty,
	})
	checkUsageSummary = record(members{
		"api_token": nullable(record(members{
			"id": positiveID, "name": text, "status": nonempty, "plan": text, "billable": flag,
		})),
		"quota": nullable(record(members{"day": usagePeriod, "month": usagePeriod})),
		"billing": nullable(record(members{
			"currency": text, "unit_price": nonempty, "billable_units": integer, "estimated_amount": nonempty,
		})),
		"usage": objectOrEmpty,
	})
	contractVersion = record(members{
		"key": nonempty, "version": nonempty, "title": text, "status": nonempty,
		"stability": text, "description": text, "headers": stringList, "schemas": stringList,
	})
	checkContractList   = record(members{"contracts": collection(contractVersion)})
	checkContractRecord = record(members{"contract": contractVersion})
	checkSchemaList     = record(members{"schemas": collection(record(members{
		"key": nonempty, "title": text, "version": nonempty, "contract": nonempty,
		"content_type": nonempty, "endpoint": nonempty,
	}))})
	checkSchemaDocument = record(members{"schema": objectOnly})
)
