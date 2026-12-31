package exchanger

import "strings"

var (
	balance             = record(members{"available": nonempty, "hold": nonempty, "currency": text})
	checkAccountProfile = all(identifier, optional("balance", nullable(balance)))
	review              = record(members{
		"id": positiveID, "status": record(members{"id": integer, "name": text}),
	})
	checkReviewPage    = page(review)
	checkReviewResult  = record(members{"review": review})
	checkPartnerReport = record(members{
		"balance": balance,
		"statistics": record(members{
			"exchanges": record(members{"total_bonus": nonempty, "avg_bonus": nonempty}),
			"payouts":   record(members{"paid_amount": nonempty, "pending_amount": nonempty}),
			"ledger": record(members{
				"referral_total_earned": nonempty, "referral_total_withdrawn": nonempty,
				"total_earned": nonempty, "total_withdrawn": nonempty,
			}),
		}),
	})
	checkPartnerOverview     = all(checkPartnerReport, record(members{"partner": identifier}))
	checkPartnerReferralPage = page(all(
		record(members{
			"id": positiveID, "orders": record(members{"total": integer, "completed": integer}),
		}),
		optional("client", nullable(identifier)),
	))
	checkPartnerExchangePage = page(all(
		record(members{
			"id": positiveID, "status": nonempty,
			"bonus": record(members{"amount": nonempty, "percent": nonempty}),
		}),
		optional("order", nullable(record(members{
			"id": positiveID, "public_id": nonempty, "amount_in": nonempty, "amount_out": nonempty,
		}))),
		optional("client", nullable(identifier)),
	))
	payoutFees         = record(members{"fixed": nonempty, "percent": nonempty})
	checkPayoutOptions = record(members{
		"confirmation_required": flag,
		"balance": record(members{
			"available": nonempty, "currency": text, "minimum_payout": nonempty,
			"can_request": flag, "precision": integer,
		}),
		"methods": collection(record(members{
			"currency_id": positiveID, "payment": text, "code": nonempty, "designation": text,
			"precision": integer, "fees": payoutFees,
			"wallet": record(members{"mask": text, "min_length": integer, "max_length": integer}),
		})),
	})
	payoutValue            = record(members{"requested": nonempty, "base": nonempty})
	payout                 = record(members{"id": positiveID, "status": nonempty, "amount": payoutValue})
	checkPartnerPayoutPage = page(payout)
	checkPayoutDetail      = record(members{"payout": payout, "confirmation_required": flag})
	withdrawalValue        = all(payoutValue, record(members{"base_currency": nonempty}))
	checkPreviewResult     = record(members{"preview": record(members{
		"amount": withdrawalValue, "fees": payoutFees, "precision": integer,
		"currency":              record(members{"id": positiveID, "code": nonempty}),
		"confirmation_required": flag, "calculated_at": nonempty,
	})})
	checkFieldResult = record(members{"file": record(members{
		"token": nonempty, "public_id": nonempty, "name": text, "extension": text,
		"mime_type": text, "size_bytes": integer, "expires_at": nonempty,
	})})
	verificationState       = record(members{"current": statusKey})
	requirements            = record(members{"identity": verificationState, "card": verificationState})
	orderRequirements       = all(requirements, record(members{"order": identifier}))
	checkOrderRequirements  = record(members{"requirements": orderRequirements})
	checkRequirementsResult = record(members{"requirements": all(requirements, func(value any) bool {
		object := value.(map[string]any)
		return positiveID(object["route_id"]) || identifier(object["order"])
	})})
	manualIdentity = all(record(members{
		"id": positiveID, "uuid": identityReference, "purpose": nonempty, "status": statusKey,
		"source": func(value any) bool { return value == "manual_kyc" },
	}), matchesIdentityStatus)
	checkVerificationReceipt = record(members{
		"requirements": orderRequirements,
		"submitted": all(objectOrEmpty, func(value any) bool {
			// The API can return an empty array when it has no submitted records.
			submitted, _ := value.(map[string]any)
			identity, included := submitted["identity"]
			return !included || manualIdentity(identity)
		}),
	})
	checkIdentityFormResult = record(members{"requirements": record(members{
		"mode": nonempty, "current": statusKey, "handoff_url": nullable(text),
		"form": nullable(record(members{
			"name": text, "purpose": nonempty, "version": integer, "fields": collection(record(members{
				"key": nonempty, "label": text, "type": nonempty, "required": flag,
				"options":    collection(record(members{"label": text, "value": text})),
				"validation": objectOrEmpty,
			})),
			"upload": objectOnly,
		})),
	})})
	checkIdentityResult = record(members{"verification": manualIdentity})
	checkCardResult     = record(members{"verification": record(members{
		"id": positiveID, "status": statusKey, "card_mask": text, "file": objectOnly,
		"additional_files": collection(objectOnly),
	})})
	decision                 = record(members{"allowed": flag})
	checkVerificationActions = record(members{"actions": record(members{
		"status":          statusKey,
		"allowed_actions": record(members{"wait_review": decision, "resubmit_after_reject": decision}),
	})})
	webhookVersion = func(value any) bool { return value == "v2" }
	endpoint       = all(record(members{
		"id": nonempty, "url": nonempty, "events": stringList,
		"status": nonempty, "signing_algorithm": func(value any) bool { return value == "hmac-sha256-v2" },
	}), optional("payload_version", webhookVersion))
	checkSubscriptionList = record(members{
		"endpoints": collection(endpoint), "events": collection(record(members{"event": nonempty, "title": text})),
		"limits": objectOnly,
	})
	checkEndpointResult      = record(members{"endpoint": endpoint})
	checkSubscriptionReceipt = record(members{"endpoint": all(endpoint, record(members{"secret": nonempty}))})
	checkDeletion            = record(members{"id": nonempty, "deleted": func(value any) bool { return value == true }})
	delivery                 = record(members{
		"id": nonempty, "status": nonempty,
		"payload_version": nullable(webhookVersion), "signature_version": nullable(webhookVersion),
		"retry_blocked_reason": nullable(func(value any) bool { return value == "protocol_retired" }),
	})
	checkDeliveryRecord = record(members{"delivery": delivery})
	checkDeliveryList   = record(members{"deliveries": page(delivery)})
	eventIdentity       = record(members{"id": nonempty, "type": nonempty, "status": nonempty})
	event               = all(eventIdentity, record(members{
		"payload": record(members{"payload_version": webhookVersion}), "deliveries_count": integer,
	}), optional("deliveries", collection(delivery)))
	checkEventRecord = record(members{"event": event})
	checkEventList   = record(members{"events": page(event)})
	// Test notifications always schedule current deliveries. Only the history
	// endpoints may omit version values for an archived delivery.
	checkWebhookTestResult = record(members{
		"event": all(eventIdentity, record(members{"type": func(value any) bool { return value == "api.test" }})),
		"deliveries": collection(record(members{
			"id": nonempty, "status": nonempty, "endpoint_id": text,
			"payload_version": webhookVersion, "signature_version": webhookVersion,
			"retry_blocked_reason": func(value any) bool { return value == nil },
		})),
	})
)

// identityReference distinguishes a manual submission's opaque public ID from
// an internal row number. Use the original spelling for requests and responses.
func identityReference(value any) bool {
	reference, ok := value.(string)
	return ok && strings.Trim(strings.TrimSpace(reference), "0123456789") != ""
}

// matchesIdentityStatus checks optional status references against the enclosing
// submission. The status ID itself denotes a review decision and must never be
// compared with the submission's database identifier.
func matchesIdentityStatus(value any) bool {
	identity := value.(map[string]any)
	status := identity["status"].(map[string]any)
	if id, supplied := status["verification_id"]; supplied && id != identity["id"] {
		return false
	}
	reference, supplied := status["verification_uuid"]
	return !supplied || reference == identity["uuid"]
}

// checkIdentityFor verifies the public submission reference before exposing
// its review details. Opaque identifiers are case-sensitive.
func checkIdentityFor(reference string) guard {
	return all(checkIdentityResult, func(value any) bool {
		identity := value.(map[string]any)["verification"].(map[string]any)
		return identity["uuid"] == reference
	})
}

// checkIdentityActionsFor binds a decision to its submission. The action
// endpoint carries the public reference inside status instead of returning
// the full identity document.
func checkIdentityActionsFor(reference string) guard {
	return all(checkVerificationActions, func(value any) bool {
		actions := value.(map[string]any)["actions"].(map[string]any)
		status := actions["status"].(map[string]any)
		return status["verification_uuid"] == reference
	})
}

// checkPayoutReceiptFor ties the destination currency to the submitted
// withdrawal. A historical payout may have no surviving currency relation.
// When the server returns one, its ID must match the caller's original choice.
func checkPayoutReceiptFor(currencyID int64) guard {
	return record(members{
		"payout": all(
			payout,
			record(members{"amount": withdrawalValue}),
			optional("currency", nullable(record(members{"id": equalID(currencyID)}))),
		),
		"confirmation_required": flag,
		"replayed":              flag,
	})
}
