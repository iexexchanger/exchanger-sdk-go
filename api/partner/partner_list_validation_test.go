package partner

import "testing"

// TestPayoutListRejectsMalformedItems verifies a valid empty page and a
// historical missing currency while rejecting unusable payout identities.
func TestPayoutListRejectsMalformedItems(t *testing.T) {
	for _, result := range []string{
		`[{}]`,
		`[null]`,
		`[{"status":"paid","amount":{"requested":"10","base":"10"}}]`,
		`[{"id":9,"status":"paid","amount":{"base":"10"}}]`,
	} {
		t.Run(result, func(t *testing.T) {
			client := payoutReadClient(t, result)
			_, err := client.Payouts(t.Context(), nil)
			assertPayoutReadProtocolError(t, err, "invalid payout list result")
		})
	}

	for name, result := range map[string]string{
		"empty page":          `[]`,
		"historical currency": `[{"id":9,"status":"paid","amount":{"requested":"10","base":"10","base_currency":""},"currency":null}]`,
	} {
		t.Run(name, func(t *testing.T) {
			client := payoutReadClient(t, result)
			if _, err := client.Payouts(t.Context(), nil); err != nil {
				t.Fatalf("valid payout page rejected: %v", err)
			}
		})
	}
}

// TestReferralListRejectsMalformedItems preserves a nullable historical client
// while rejecting a relationship or present client without an identifier.
func TestReferralListRejectsMalformedItems(t *testing.T) {
	for _, result := range []string{
		`[{}]`,
		`[null]`,
		`[{"id":7,"client":{"name":"Client"}}]`,
	} {
		t.Run(result, func(t *testing.T) {
			client := payoutReadClient(t, result)
			_, err := client.Referrals(t.Context(), nil)
			assertPayoutReadProtocolError(t, err, "invalid partner referrals result")
		})
	}

	for name, result := range map[string]string{
		"empty page":        `[]`,
		"historical client": `[{"id":7,"client":null,"orders":{"total":0,"completed":0}}]`,
	} {
		t.Run(name, func(t *testing.T) {
			client := payoutReadClient(t, result)
			if _, err := client.Referrals(t.Context(), nil); err != nil {
				t.Fatalf("valid referral page rejected: %v", err)
			}
		})
	}
}

// TestExchangeListRejectsMalformedItems keeps historical nullable references
// and zero bonus values while checking each accrual's durable identity.
func TestExchangeListRejectsMalformedItems(t *testing.T) {
	for _, result := range []string{
		`[{}]`,
		`[null]`,
		`[{"id":8,"status":"confirmed","bonus":{"percent":"0"}}]`,
		`[{"id":8,"status":"confirmed","bonus":{"amount":"0","percent":"0"},"order":{"public_id":"order-10","amount_in":"1","amount_out":"1"}}]`,
		`[{"id":8,"status":"confirmed","bonus":{"amount":"0","percent":"0"},"client":{"name":"Client"}}]`,
	} {
		t.Run(result, func(t *testing.T) {
			client := payoutReadClient(t, result)
			_, err := client.Exchanges(t.Context(), nil)
			assertPayoutReadProtocolError(t, err, "invalid partner exchanges result")
		})
	}

	for name, result := range map[string]string{
		"empty page":    `[]`,
		"hidden order":  `[{"id":8,"status":"confirmed","bonus":{"amount":"0","currency":null,"percent":"0"},"order":null,"client":null}]`,
		"present order": `[{"id":8,"status":"confirmed","bonus":{"amount":"0","percent":"0"},"order":{"id":10,"public_id":"order-10","amount_in":"1","amount_out":"1"}}]`,
	} {
		t.Run(name, func(t *testing.T) {
			client := payoutReadClient(t, result)
			if _, err := client.Exchanges(t.Context(), nil); err != nil {
				t.Fatalf("valid exchange page rejected: %v", err)
			}
		})
	}
}
