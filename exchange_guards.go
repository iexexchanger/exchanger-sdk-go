package exchanger

import (
	"encoding/json"
	"strings"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
)

var (
	checkDynamicField = all(
		record(members{"key": nonempty, "type": nonempty, "required": flag}),
		optional("required_when", record(members{"field": nonempty, "value": text})),
		optional("options", collection(record(members{"label": text, "value": text}))),
	)
	checkPaymentSystemPage = page(record(members{
		"id": positiveID, "type": func(value any) bool { return value == "payment_system" },
	}))
	modeFees  = rateModes(record(members{"fee": nullable(text), "is_displayed": flag}))
	routeRate = all(
		record(members{
			"selectable": flag, "default": rateMode, "course": nullable(text),
			"modes": modeFees,
		}),
		consistentRateChoices,
	)
	exchangeRoute          = all(identifier, optional("rate", routeRate))
	checkExchangeRoutePage = page(exchangeRoute)
	selectorFees           = record(members{
		"mode": func(value any) bool { return value == "single" || value == "multi" },
		"options": collection(record(members{
			"id": positiveID, "name": text, "description": text,
			"scope": func(value any) bool { return value == "common" || value == "individual" },
		})),
	})
	capabilityRate = all(
		record(members{"selector_fees": all(selectorFees, record(members{"title": nullable(text), "text": nullable(text)}))}),
		optional("description", nullable(text)), optional("selectable", flag),
		optional("default", rateMode), optional("modes", modeFees), consistentRateChoices,
	)
	operationRules = all(
		optional("quote_endpoint", text), optional("preflight_endpoint", text),
		optional("order_endpoint", text), optional("currency_fields", stringList),
		optional("amount_side", func(value any) bool { return value == "give" }),
		optional("rate", all(record(members{"selector_fees": selectorFees}), optional("description", nullable(text)))),
	)
	checkOperationContract = all(
		record(members{
			"version": nonempty, "route": exchangeRoute, "operation": objectOnly,
			"snapshot": objectOnly, "contract": operationRules,
		}),
		snapshotMatchesRoute,
	)
	checkCapabilityReport = record(members{"capabilities": all(
		record(members{
			"version": nonempty, "route_id": positiveID, "status": objectOnly,
			"actions": objectOrEmpty, "amounts": objectOnly, "fields": collection(objectOnly),
			"rate":      capabilityRate,
			"endpoints": objectOnly, "snapshot": objectOnly,
		}),
		optional("operation_contract", checkOperationContract),
		func(value any) bool {
			object := value.(map[string]any)
			snapshot := object["snapshot"].(map[string]any)
			if snapshot["route_id"] != object["route_id"] {
				return false
			}
			contract, supplied := object["operation_contract"].(map[string]any)
			return !supplied || contract["route"].(map[string]any)["id"] == object["route_id"]
		},
	)})
	quoteRateOptions = all(
		record(members{"modes": rateModes(record(members{"value": text, "display": text}))}),
		optional("selected", nullable(rateMode)),
	)
	quote = all(
		record(members{
			"route":         exchangeRoute,
			"amounts":       record(members{"give": decimalText, "receive": decimalText}),
			"selector_fees": selectorFees,
			"rate": all(
				quoteRateOptions,
				optional("value", decimalText),
				optional("display", text),
				optional("source", func(value any) bool { return value == "calculation" }),
			),
		}),
		optional("base_rate", all(
			quoteRateOptions,
			optional("value", nullable(decimalText)),
			optional("display", nullable(text)),
			optional("available", flag),
			optional("note", text),
			optional("source", func(value any) bool { return value == "direction" }),
		)),
	)
	checkQuoteResult = all(record(members{"quote": quote, "snapshot": objectOnly}), snapshotMatchesQuote)
	preflight        = all(
		record(members{
			"allowed":        flag,
			"checks":         record(members{"local": nonempty, "external": nonempty}),
			"missing_fields": collection(objectOnly), "validation_errors": objectOrEmpty,
			"validation_issues": collection(record(members{"code": nonempty, "message": text})),
			"quote":             quote, "operation_contract": checkOperationContract,
			"requirements": objectOnly, "snapshot": objectOnly,
		}),
		snapshotMatchesQuote,
		func(value any) bool {
			object := value.(map[string]any)
			contract := object["operation_contract"].(map[string]any)
			return contract["route"].(map[string]any)["id"] == object["snapshot"].(map[string]any)["route_id"]
		},
	)
	checkPreflightResult  = record(members{"preflight": preflight})
	checkSimulationResult = record(members{"simulation": record(members{
		"id": nonempty, "event_id": nonempty,
		"will_create_order": func(value any) bool { return value == false },
		"created_task_id":   func(value any) bool { return value == nil },
		"preflight":         preflight,
	})})
	orderState = record(members{
		"id": integer, "key": nonempty, "name": text,
		"is_final": flag, "is_payment_flow": flag, "is_problem": flag,
	})
	checkOrder = record(members{
		"id": positiveID, "public_id": nonempty, "status": orderState,
		"amounts": record(members{
			"give": nonempty, "receive": nonempty, "rate": nullable(text),
			"give_with_commission": nullable(text), "receive_with_commission": nullable(text),
		}),
	})
	checkOrderPage    = page(checkOrder)
	checkOrderReceipt = record(members{"order": checkOrder})

	publicOrder                     = record(members{"public_id": nonempty, "tracking_id": nullable(text)})
	checkExchangeOrderStatusSummary = record(members{"order": publicOrder, "status": orderState, "updated_at": nullable(text)})
	checkStatusList                 = record(members{
		"statuses": collection(orderState),
	})
	checkActionReport = record(members{"actions": record(members{
		"status": record(members{"id": integer, "key": nonempty}), "allowed_actions": objectOrEmpty,
		"transitions": collection(objectOnly), "requirements": objectOnly,
	})})
	instructions = record(members{
		"tracking_id": text, "status": nonempty, "mode": nonempty, "amount": nonempty,
		"payment_expires_at": nullable(text), "currency": nullable(text),
		"network": nullable(text), "details": nullable(objectOnly),
	})
	checkPaymentInstructions = record(members{"payment_instructions": all(instructions, checkDestination)})
	checkPaymentPreparation  = record(members{"payment_instructions": all(instructions, func(value any) bool {
		return value.(map[string]any)["details"] == nil
	})})
	checkExchangeOrderPaymentStatus = record(members{
		"order": publicOrder,
		"payment": all(record(members{
			"checking": flag, "provider_confirmed": flag, "provider_confirmed_at": nullable(text),
			"current_status": nullable(record(members{"key": nonempty, "value": integer, "updated_at": nullable(text)})),
			"timeline": collection(record(members{
				"key": nonempty, "status_value": nullable(integer), "state": nonempty, "occurred_at": nullable(text),
			})),
			"timeline_truncated": flag,
		}), checkProviderConfirmation),
	})
	checkReceiptResult         = record(members{"receipt": identifier})
	checkExchangeOrderReceipts = record(members{"receipts": page(identifier), "next_after_id": nullable(positiveID)})
)

// checkProviderConfirmation ties the provider's decision to the recorded
// acceptance event. A customer declaration or a progress entry alone cannot
// establish settlement. A confirmed event must include a valid time and zone.
func checkProviderConfirmation(value any) bool {
	payment := value.(map[string]any)
	if !payment["provider_confirmed"].(bool) {
		return payment["provider_confirmed_at"] == nil
	}
	timestamp, ok := payment["provider_confirmed_at"].(string)
	if !ok {
		return false
	}
	_, valid := jsoncheck.Timestamp(timestamp)
	return valid
}

// checkDestination verifies the selected payment channel. A pending order
// can have no payment details. Nonempty details must identify a destination.
func checkDestination(value any) bool {
	object := value.(map[string]any)
	details := object["details"]
	if details == nil {
		return true
	}
	switch object["mode"] {
	case "checkout":
		return record(members{"checkout_url": nonempty})(details)
	case "requisites":
		return record(members{
			"account": nonempty, "memo": nullable(text), "bank": nullable(text),
			"fields": collection(record(members{"key": text, "name": text, "value": text, "comment": nullable(text)})),
		})(details)
	default:
		return false
	}
}

// decimalText checks a returned monetary string without converting it to a
// floating-point value. Server calculations can include zero or a negative
// adjustment even though an input amount must be strictly positive.
func decimalText(value any) bool {
	amount, ok := value.(string)
	return ok && decimalPattern.MatchString(strings.TrimPrefix(amount, "-"))
}

// consistentRateChoices compares the availability flag with the mode map
// only when both are present. A capability response can omit either hint,
// whereas a full route carries both fields.
func consistentRateChoices(value any) bool {
	rate := value.(map[string]any)
	selectable, hasFlag := rate["selectable"].(bool)
	modes, hasModes := rate["modes"].(map[string]any)
	return !hasFlag || !hasModes || selectable == (len(modes) > 0)
}

// rateMode checks the two names accepted by the pricing service. Applying
// the same rule to inputs and results keeps a returned selection reusable.
func rateMode(value any) bool {
	return value == "fixed" || value == "floating"
}

// rateModes validates the complete pair of prices or fees when both modes
// are offered. An empty object represents a route without a choice. A lone
// mode or an array cannot describe that decision.
func rateModes(entry guard) guard {
	return func(value any) bool {
		modes, ok := value.(map[string]any)
		if !ok {
			return false
		}
		if len(modes) == 0 {
			return true
		}
		return len(modes) == 2 && entry(modes["fixed"]) && entry(modes["floating"])
	}
}

// snapshotMatchesRoute compares the two exact JSON identifiers after the
// route and snapshot objects have passed their structural checks.
func snapshotMatchesRoute(value any) bool {
	object := value.(map[string]any)
	route := object["route"].(map[string]any)
	snapshot := object["snapshot"].(map[string]any)
	return snapshot["route_id"] == route["id"].(json.Number)
}

// snapshotMatchesQuote rejects a signed form issued for a different route.
// The caller first verifies the presence of the quote, route and snapshot.
func snapshotMatchesQuote(value any) bool {
	object := value.(map[string]any)
	route := object["quote"].(map[string]any)["route"].(map[string]any)
	snapshot := object["snapshot"].(map[string]any)
	return snapshot["route_id"] == route["id"].(json.Number)
}

// checkExchangeRouteFor ties the route projection to the requested identifier
// before returning any of the installation's exchange settings.
func checkExchangeRouteFor(routeID int64) guard {
	return all(exchangeRoute, record(members{"id": equalID(routeID)}))
}

// checkOperationContractFor checks both the URL identity and the route
// bound to the snapshot used to prepare an order.
func checkOperationContractFor(routeID int64) guard {
	return withResourceID(checkOperationContract, routeID, "route")
}

// checkCapabilityReportFor binds an explicit route ID to the capabilities
// matrix. When the caller supplied a pair, the server resolves the route and
// its snapshot must still identify that same route.
func checkCapabilityReportFor(routeID int64) guard {
	if routeID == 0 {
		return checkCapabilityReport
	}
	return all(checkCapabilityReport, record(members{"capabilities": record(members{"route_id": equalID(routeID)})}))
}
