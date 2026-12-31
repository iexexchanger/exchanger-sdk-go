package exchanger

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
	checkIntentResult = record(members{"upload_intent": record(members{
		"id": positiveID, "uuid": nonempty, "purpose": nonempty, "status": nonempty,
		"allowed_extensions": stringList, "max_bytes": integer,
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
	checkVerificationReceipt = record(members{"requirements": orderRequirements, "submitted": objectOrEmpty})
	checkIdentityFormResult  = record(members{"requirements": record(members{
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
	checkIdentityResult = record(members{"verification": record(members{
		"id": positiveID, "purpose": nonempty, "status": statusKey,
	})})
	checkCardResult = record(members{"verification": record(members{
		"id": positiveID, "status": statusKey, "card_mask": text, "file": objectOnly,
		"additional_files": collection(objectOnly),
	})})
	decision                 = record(members{"allowed": flag})
	checkVerificationActions = record(members{"actions": record(members{
		"status":          statusKey,
		"allowed_actions": record(members{"wait_review": decision, "resubmit_after_reject": decision}),
	})})
	endpoint = record(members{
		"id": nonempty, "url": nonempty, "events": stringList,
		"status": nonempty, "signing_algorithm": nonempty, "payload_version": nonempty,
	})
	checkSubscriptionList = record(members{
		"endpoints": collection(endpoint), "events": collection(record(members{"event": nonempty, "title": text})),
		"limits": objectOnly,
	})
	checkEndpointResult      = record(members{"endpoint": endpoint})
	checkSubscriptionReceipt = record(members{"endpoint": all(endpoint, record(members{"secret": nonempty}))})
	checkDeletion            = record(members{"id": nonempty, "deleted": func(value any) bool { return value == true }})
	delivery                 = record(members{"id": nonempty, "status": nonempty})
	checkDeliveryRecord      = record(members{"delivery": delivery})
	checkDeliveryList        = record(members{"deliveries": page(delivery)})
	eventIdentity            = record(members{"id": nonempty, "type": nonempty, "status": nonempty})
	event                    = all(eventIdentity, record(members{
		"payload": record(members{"payload_version": nonempty}), "deliveries_count": integer,
	}))
	checkEventRecord       = record(members{"event": event})
	checkEventList         = record(members{"events": page(event)})
	checkWebhookTestResult = record(members{"event": eventIdentity, "deliveries": collection(delivery)})
)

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
