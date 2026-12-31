package exchanger_test

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// sandboxCredentials holds the synthetic partner and seeded resource
// identifiers. Treat the bearer token and signing secret as private even in
// test output.
type sandboxCredentials struct {
	Partner      string                    `json:"partner"`
	OwnerID      int64                     `json:"owner_id"`
	BearerToken  string                    `json:"bearer_token"`
	HMACSecret   string                    `json:"hmac_secret"`
	RouteID      int64                     `json:"route_id"`
	CardOrder    string                    `json:"card_order_tracking_id"`
	ReviewOrder  string                    `json:"review_order_tracking_id"`
	RouteFieldID int64                     `json:"route_field_id"`
	PayoutMethod int64                     `json:"payout_currency_id"`
	Webhooks     map[string]sandboxWebhook `json:"webhooks"`
}

// sandboxWebhook pairs a seeded subscription ID with its delivery secret. The
// receiver uses this secret independently of the REST credentials.
type sandboxWebhook struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

// sandboxScenario groups the loopback client, operator command and synthetic
// files for one partner. Mutations are confined to the seeded installation.
type sandboxScenario struct {
	client      *exchanger.Client
	credentials sandboxCredentials
	operator    []string
	cardFile    string
	fieldFile   string
	receiptFile string
	capture     string
}

// TestSandboxScenarios runs write scenarios against a freshly seeded and
// isolated partner sandbox. The origin must be a numeric loopback
// address. Configure the operator as a JSON array of executable and arguments.
// The sandbox runner supplies the test webhook sink and operator arguments.
func TestSandboxScenarios(t *testing.T) {
	fixture := os.Getenv("IEX_SDK_SANDBOX_CREDENTIALS")
	if fixture == "" {
		t.Skip("set IEX_SDK_SANDBOX_CREDENTIALS and the sandbox environment to opt in")
	}
	scenario := loadSandboxScenario(t, fixture)
	t.Run("platform_and_catalog", scenario.checkPlatform)
	t.Run("exchange_order_and_receipt", scenario.checkExchange)
	t.Run("simulation_and_both_cancellations", scenario.checkOrderVariants)
	t.Run("manual_identity", scenario.checkIdentity)
	t.Run("card_and_provider_confirmation", scenario.checkCardPayment)
	t.Run("linked_order_verification", checkOrderVerification)
	t.Run("partner_payout", scenario.checkPayout)
	t.Run("review", scenario.checkReview)
	t.Run("webhook_management", scenario.checkWebhookManagement)
	t.Run("webhook_delivery", scenario.checkWebhook)
}

// loadSandboxScenario validates the URL and loads an explicit sandbox partner.
// Secrets are read from the fixture and never written to test output.
func loadSandboxScenario(t *testing.T, fixture string) sandboxScenario {
	t.Helper()
	rawOrigin := os.Getenv("IEX_SDK_SANDBOX_ORIGIN")
	origin, err := url.Parse(rawOrigin)
	if err != nil {
		t.Fatal("sandbox origin must be a valid absolute HTTP URL")
	}
	address, err := netip.ParseAddr(origin.Hostname())
	if err != nil || !address.IsLoopback() {
		t.Fatal("sandbox writes require a numeric loopback origin")
	}

	payload, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal("could not read sandbox credentials fixture")
	}
	var credentials sandboxCredentials
	if err := json.Unmarshal(payload, &credentials); err != nil {
		t.Fatal("could not decode sandbox credentials fixture")
	}
	if credentials.Partner == "" || credentials.RouteID <= 0 ||
		!strings.HasPrefix(credentials.CardOrder, "SB-") ||
		credentials.BearerToken == "" || credentials.HMACSecret == "" {
		t.Fatal("sandbox credentials must describe a seeded synthetic partner")
	}

	var operator []string
	if err := json.Unmarshal([]byte(os.Getenv("IEX_SDK_SANDBOX_OPERATOR")), &operator); err != nil ||
		len(operator) == 0 || operator[0] == "" {
		t.Fatal("IEX_SDK_SANDBOX_OPERATOR must be a JSON command array")
	}
	client, err := exchanger.New(exchanger.Config{
		BaseURL: rawOrigin, APIKey: credentials.BearerToken, Secret: credentials.HMACSecret,
		AllowInsecureLoopback: true,
	})
	requireSandboxCall(t, "construct SDK client", err)

	capture := os.Getenv("IEX_SDK_SANDBOX_WEBHOOK_CAPTURE")
	if capture == "" {
		capture = filepath.Join(filepath.Dir(fixture), "webhooks", credentials.Partner+"-v2.ndjson")
	}
	return sandboxScenario{
		client: client, credentials: credentials, operator: operator,
		cardFile:    os.Getenv("IEX_SDK_SANDBOX_CARD_FILE"),
		fieldFile:   os.Getenv("IEX_SDK_SANDBOX_FIELD_FILE"),
		receiptFile: os.Getenv("IEX_SDK_SANDBOX_RECEIPT_FILE"),
		capture:     capture,
	}
}

// checkPlatform exercises actual public and signed gateway responses, plus a
// filtered listing and a typed lookup for the synthetic direction.
func (s sandboxScenario) checkPlatform(t *testing.T) {
	ctx := t.Context()
	published, err := s.client.Registry.PublicContracts(ctx)
	requireSandboxCall(t, "public contracts", err)
	private, err := s.client.Registry.Contracts(ctx)
	requireSandboxCall(t, "signed contracts", err)
	health, err := s.client.System.Health(ctx)
	requireSandboxCall(t, "client health", err)
	profile, err := s.client.Account.Profile(ctx)
	requireSandboxCall(t, "own client profile", err)
	if len(published.Data.Contracts) == 0 || len(private.Data.Contracts) == 0 ||
		health.Data.Health.Version == "" || profile.Data.ID != s.credentials.OwnerID {
		t.Fatal("platform responses did not describe the expected installation and partner")
	}

	routePage, err := s.client.Catalog.Routes(ctx, exchanger.RouteQuery{Window: exchanger.Window{PerPage: 1}, Sort: "-id"})
	requireSandboxCall(t, "route listing", err)
	capabilities, err := s.client.Catalog.Capabilities(ctx, s.credentials.RouteID)
	requireSandboxCall(t, "route capabilities", err)
	if routePage.Meta.Pagination == nil || routePage.Meta.Pagination.PerPage != 1 ||
		capabilities.Data.Capabilities.RouteID != s.credentials.RouteID {
		t.Fatal("catalog response lost pagination or route identity")
	}
}

// checkExchange verifies a priced snapshot, preflight, idempotent order
// creation, and an independently replayable multipart receipt.
func (s sandboxScenario) checkExchange(t *testing.T) {
	ctx := t.Context()
	input := s.orderRequest()
	if s.credentials.RouteFieldID > 0 && s.fieldFile != "" {
		file := sandboxUpload(t, s.fieldFile, "order-file.csv", "text/csv")
		result, err := s.client.Files.AttachField(ctx, s.credentials.RouteID,
			"in", s.credentials.RouteFieldID, file)
		requireSandboxCall(t, "custom route file upload", err)
		if result.Data.File.Token == "" || result.Data.File.SizeBytes != int64(len(file.Data)) {
			t.Fatal("field upload did not return the token and file size")
		}
	}

	quote, err := s.client.Exchange.Quote(ctx, input.QuoteInput)
	requireSandboxCall(t, "quote", err)
	amounts := quote.Data.Quote.Amounts
	if amounts.Give != "10" || amounts.Receive != "12.5" || len(quote.Data.Snapshot.Bytes()) == 0 {
		t.Fatal("quote lost exact amounts or the direction snapshot")
	}
	input.Snapshot = &quote.Data.Snapshot
	preflight, err := s.client.Exchange.Preflight(ctx, input)
	requireSandboxCall(t, "order preflight", err)
	if !preflight.Data.Preflight.CanCreateOrder {
		t.Fatalf("synthetic order failed preflight with %d validation issues", len(preflight.Data.Preflight.ValidationIssues))
	}

	key := "go-order-" + rand.Text()
	created, err := s.client.Exchange.Submit(ctx, input, key)
	requireSandboxCall(t, "create order", err)
	replay, err := s.client.Exchange.Submit(ctx, input, key)
	requireSandboxCall(t, "replay order creation", err)
	newOrder := created.Data.Order
	if newOrder.ID == 0 || newOrder.TrackingID == nil || replay.Data.Order.ID != newOrder.ID ||
		!replay.Meta.IdempotencyReplayed || replay.Meta.RequestID == created.Meta.RequestID {
		t.Fatal("order replay did not return the same order as a new signed request")
	}

	tracking := *newOrder.TrackingID
	summary, err := s.client.Orders.Summary(ctx, tracking)
	requireSandboxCall(t, "submitted order status summary", err)
	if summary.Data.Order.PublicID != newOrder.PublicID {
		t.Fatal("status summary referred to another order")
	}
	if s.receiptFile == "" {
		t.Log("receipt scenario needs IEX_SDK_SANDBOX_RECEIPT_FILE")
		return
	}

	pdf := sandboxUpload(t, s.receiptFile, "sandbox-receipt.pdf", "application/pdf")
	receiptKey := "go-receipt-" + rand.Text()
	receipt, err := s.client.Payments.AttachReceipt(ctx, tracking, pdf, receiptKey)
	requireSandboxCall(t, "attach receipt", err)
	receiptReplay, err := s.client.Payments.AttachReceipt(ctx, tracking, pdf, receiptKey)
	requireSandboxCall(t, "replay receipt attachment", err)
	list, err := s.client.Payments.Receipts(ctx, tracking, exchanger.ReceiptQuery{Limit: 1})
	requireSandboxCall(t, "list order receipts", err)
	if receipt.Data.Receipt.ID == 0 || receiptReplay.Data.Receipt.ID != receipt.Data.Receipt.ID ||
		!receiptReplay.Meta.IdempotencyReplayed || len(list.Data.Receipts) != 1 ||
		list.Data.Receipts[0].ID != receipt.Data.Receipt.ID {
		t.Fatal("multipart receipt replay produced or returned the wrong receipt")
	}
}

// orderRequest prepares the synthetic direction and payment inputs shared by
// the order variants. Its requisites do not address a real payment account.
func (s sandboxScenario) orderRequest() exchanger.OrderInput {
	return exchanger.OrderInput{
		QuoteInput:     exchanger.QuoteInput{RouteID: s.credentials.RouteID, Amount: "10"},
		IncomeAccount:  "synthetic-from-account",
		OutcomeAccount: "synthetic-to-account",
	}
}

// checkOrderVariants checks that simulation creates only an event, then calls
// each supported cancellation verb on a separate fresh order.
func (s sandboxScenario) checkOrderVariants(t *testing.T) {
	ctx := t.Context()
	input := s.orderRequest()
	simulated, err := s.client.Exchange.Simulate(ctx, input)
	requireSandboxCall(t, "simulate exchange order", err)
	result := simulated.Data.Simulation
	if result.ID == "" || result.EventID == "" || result.WillCreateOrder || result.CreatedTaskID != nil ||
		!result.Preflight.CanCreateOrder {
		t.Fatal("simulation did not return its preflight and independent event")
	}

	for _, variant := range []struct {
		name string
		run  func(context.Context, string, ...exchanger.Options) (*exchanger.Result[exchanger.OrderReceipt], error)
	}{
		{name: "post", run: s.client.Orders.Cancel},
		{name: "delete", run: s.client.Orders.CancelByDelete},
	} {
		t.Run(variant.name, func(t *testing.T) {
			ctx := t.Context()
			created, err := s.client.Exchange.Submit(ctx, input, "go-cancel-"+rand.Text())
			requireSandboxCall(t, "create order for cancellation", err)
			order := created.Data.Order
			if order.ID <= 0 || order.TrackingID == nil || *order.TrackingID == "" {
				t.Fatal("cancellation fixture did not return a tracked order")
			}
			canceled, err := variant.run(ctx, *order.TrackingID)
			requireSandboxCall(t, "cancel order", err)
			if canceled.Data.Order.ID != order.ID || canceled.Data.Order.Status.Key != "canceled_by_user" {
				t.Fatal("cancel did not move the created order to the customer-canceled state")
			}
		})
	}
}

// checkIdentity submits the active synthetic identity form and observes its
// operator-driven decision through the SDK.
func (s sandboxScenario) checkIdentity(t *testing.T) {
	ctx := t.Context()
	_, err := s.client.Verification.IdentityForm(ctx)
	requireSandboxCall(t, "identity verification form", err)
	submitted, err := s.client.Verification.SubmitIdentity(ctx, exchanger.IdentityInput{
		Fields: exchanger.Fields{"full_name": json.RawMessage(`"Synthetic SDK applicant"`)},
	})
	requireSandboxCall(t, "submit identity verification", err)
	if submitted.Data.Verification.UUID == nil || *submitted.Data.Verification.UUID == "" {
		t.Fatal("identity submission did not return a public verification identifier")
	}
	identifier := *submitted.Data.Verification.UUID
	s.runOperator(t, "approve-identity", s.credentials.Partner, identifier)
	result, err := s.client.Verification.Identity(ctx, identifier)
	requireSandboxCall(t, "read approved identity verification", err)
	if result.Data.Verification.Status.Key != "approved" {
		t.Fatalf("identity status = %q, want approved", result.Data.Verification.Status.Key)
	}
}

// checkCardPayment signs one JPEG upload and confirms that an owner's paid
// action does not set a provider confirmation before the sandbox operator acts.
func (s sandboxScenario) checkCardPayment(t *testing.T) {
	if s.cardFile == "" {
		t.Skip("set IEX_SDK_SANDBOX_CARD_FILE to test card verification")
	}
	ctx := t.Context()
	order := s.credentials.CardOrder
	awaiting, err := s.client.Payments.Instructions(ctx, order)
	requireSandboxCall(t, "payment instructions before card verification", err)
	if awaiting.Data.PaymentInstructions.Status != "verification_required" {
		t.Fatal("card-gated order did not require verification before issuing details")
	}
	identifier := s.commitSandboxCardPhoto(t, order)
	submitter := "Synthetic SDK card holder"
	card, err := s.client.Verification.SubmitCard(ctx, exchanger.CardInput{
		Order: &order, CardNumber: "4111 1111 1111 1111", Name: &submitter, FileIntent: identifier,
	})
	requireSandboxCall(t, "submit card verification", err)
	if card.Data.Verification.ID <= 0 {
		t.Fatal("card submission did not return a verification identifier")
	}

	s.runOperator(t, "approve-card", s.credentials.Partner, order)
	_, err = s.client.Payments.Prepare(ctx, order)
	requireSandboxCall(t, "prepare payment instructions", err)
	ready, err := s.client.Payments.Instructions(ctx, order)
	requireSandboxCall(t, "read prepared payment instructions", err)
	details := ready.Data.PaymentInstructions.Details
	if details == nil || details.Account != "sandbox-local-account" {
		t.Fatal("approved card did not expose the isolated payment account")
	}

	_, err = s.client.Orders.Confirm(ctx, order, exchanger.ConfirmInput{Type: "paid"})
	requireSandboxCall(t, "report customer payment", err)
	unconfirmed, err := s.client.Payments.Status(ctx, order)
	requireSandboxCall(t, "payment progress after customer action", err)
	if unconfirmed.Data.Payment.ProviderConfirmed {
		t.Fatal("customer payment declaration became a provider confirmation")
	}
	s.runOperator(t, "accept-payment", s.credentials.Partner, order)
	confirmed, err := s.client.Payments.Status(ctx, order)
	requireSandboxCall(t, "payment progress after provider confirmation", err)
	if !confirmed.Data.Payment.ProviderConfirmed || confirmed.Data.Payment.ProviderConfirmedAt == nil {
		t.Fatal("provider confirmation was not reflected in payment progress")
	}
}

// checkOrderVerification submits the card check through the order endpoint.
// It uses a separate partner so the standalone card scenario does not change
// the state of the order before this check.
func checkOrderVerification(t *testing.T) {
	fixture := os.Getenv("IEX_SDK_SANDBOX_ORDER_SUBMISSION_CREDENTIALS")
	if fixture == "" {
		t.Skip("set IEX_SDK_SANDBOX_ORDER_SUBMISSION_CREDENTIALS for the separate order check")
	}
	s := loadSandboxScenario(t, fixture)
	if s.cardFile == "" {
		t.Fatal("the order check requires IEX_SDK_SANDBOX_CARD_FILE")
	}
	order := s.credentials.CardOrder
	identifier := s.commitSandboxCardPhoto(t, order)
	result, err := s.client.Verification.Submit(t.Context(), order, exchanger.VerificationInput{
		Card: &exchanger.CardInput{
			CardNumber: "4111 1111 1111 1111",
			FileIntent: identifier,
		},
	})
	requireSandboxCall(t, "submit order card verification", err)
	if result.Data.Submitted.Card == nil || result.Data.Submitted.Card.ID <= 0 {
		t.Fatal("order submission did not return the created card verification")
	}
}

// commitSandboxCardPhoto uploads the synthetic JPEG and returns the committed
// intent identifier linked to the specified sandbox order.
func (s sandboxScenario) commitSandboxCardPhoto(t *testing.T, order string) string {
	t.Helper()
	ctx := t.Context()
	resourceType := "order"
	intent, err := s.client.Files.Begin(ctx, exchanger.UploadInput{
		Purpose: "card_verification", ResourceType: &resourceType, ResourceID: &order,
	})
	requireSandboxCall(t, "create upload intent", err)
	identifier := intent.Data.UploadIntent.UUID
	if identifier == "" {
		t.Fatal("missing card upload identifier")
	}
	file := sandboxUpload(t, s.cardFile, "synthetic-card.jpg", "image/jpeg")
	committed, err := s.client.Files.Commit(ctx, identifier, file)
	requireSandboxCall(t, "commit card photo", err)
	if committed.Data.UploadIntent.File.Size == nil || *committed.Data.UploadIntent.File.Size != int64(len(file.Data)) {
		t.Fatal("card upload returned the wrong file size")
	}
	return identifier
}

// checkPayout exercises preview and replay on a seeded synthetic test currency
// and checks the available balance to confirm the replay does not debit twice.
func (s sandboxScenario) checkPayout(t *testing.T) {
	if s.credentials.PayoutMethod <= 0 {
		t.Skip("the sandbox partner has no designated synthetic payout method")
	}
	ctx := t.Context()
	before, err := s.client.Payouts.Methods(ctx)
	requireSandboxCall(t, "discover available payout methods", err)
	syntheticMethod := false
	for _, method := range before.Data.Methods {
		if method.CurrencyID == s.credentials.PayoutMethod && method.Code == "XTS" {
			syntheticMethod = true
			break
		}
	}
	if !syntheticMethod {
		t.Fatal("refusing to submit a payout outside the seeded XTS test method")
	}

	amount := "10.125"
	request := exchanger.PayoutInput{
		CurrencyID: s.credentials.PayoutMethod,
		Wallet:     "synthetic-payout-account",
		Amount:     &amount,
	}
	preview, err := s.client.Payouts.Preview(ctx, request)
	requireSandboxCall(t, "preview synthetic payout", err)
	if preview.Data.Preview.Currency.ID != s.credentials.PayoutMethod {
		t.Fatal("payout preview changed its currency")
	}
	key := "go-payout-" + rand.Text()
	created, err := s.client.Payouts.Request(ctx, request, key)
	requireSandboxCall(t, "create synthetic payout", err)
	replay, err := s.client.Payouts.Request(ctx, request, key)
	requireSandboxCall(t, "replay payout creation", err)
	// A cached HTTP replay returns the original result with a replay header.
	// The durable payout fallback can instead mark the result itself as replayed.
	if created.Data.Payout.ID <= 0 || replay.Data.Payout.ID != created.Data.Payout.ID ||
		(!replay.Meta.IdempotencyReplayed && !replay.Data.Replayed) {
		t.Fatalf("payout replay did not recover the same receipt (HTTP %d, replay header %t, body flag %t)",
			replay.Meta.HTTPStatus, replay.Meta.IdempotencyReplayed, replay.Data.Replayed)
	}

	after, err := s.client.Payouts.Methods(ctx)
	requireSandboxCall(t, "read balance after payout and replay", err)
	starting := sandboxAmount(t, before.Data.Balance.Available)
	remaining := sandboxAmount(t, after.Data.Balance.Available)
	debit := sandboxAmount(t, created.Data.Payout.Amount.Base)
	if new(big.Rat).Sub(starting, remaining).Cmp(debit) != 0 {
		t.Fatal("payout and replay did not debit the expected accounting amount once")
	}
}

// checkReview submits a review for the synthetic completed order and requires a
// durable review ID. Partners without that fixture skip this check.
func (s sandboxScenario) checkReview(t *testing.T) {
	if !strings.HasPrefix(s.credentials.ReviewOrder, "SB-") {
		t.Skip("the sandbox partner has no synthetic completed order for review")
	}
	result, err := s.client.Account.Review(t.Context(), exchanger.ReviewInput{
		Name:       "Synthetic SDK reviewer",
		Text:       "Review created by the isolated Go SDK scenario.",
		Rating:     5,
		TrackingID: s.credentials.ReviewOrder,
	})
	requireSandboxCall(t, "submit synthetic review", err)
	if result.Data.Review.ID == 0 {
		t.Fatal("review creation did not return a review identity")
	}
}

// checkWebhookManagement exercises subscription lifecycle and proves secret
// retention on replay without displaying either secret in test output.
func (s sandboxScenario) checkWebhookManagement(t *testing.T) {
	ctx := t.Context()
	sink := os.Getenv("IEX_SDK_SANDBOX_WEBHOOK_SINK")
	if sink == "" {
		t.Fatal("the sandbox runner must supply its webhook sink")
	}
	destination := "go-management-" + strings.ToLower(rand.Text()[:10])
	input := exchanger.SubscriptionInput{
		Name:           "Synthetic Go subscription",
		URL:            sink + destination + "/v2",
		Events:         []string{"order.payment_received"},
		PayloadVersion: "v2",
	}
	createKey := exchanger.Options{IdempotencyKey: "go-webhook-create-" + rand.Text()}
	created, err := s.client.Subscriptions.Subscribe(ctx, input, createKey)
	requireSandboxCall(t, "create webhook subscription", err)
	replay, err := s.client.Subscriptions.Subscribe(ctx, input, createKey)
	requireSandboxCall(t, "replay webhook subscription creation", err)
	endpoint := created.Data.Endpoint
	if endpoint.ID == "" || endpoint.Secret == "" ||
		replay.Data.Endpoint.ID != endpoint.ID || replay.Data.Endpoint.Secret == "" ||
		replay.Data.Endpoint.Secret != endpoint.Secret || !replay.Meta.IdempotencyReplayed {
		t.Fatal("webhook creation replay failed to recover its original subscription secret")
	}

	name := "Updated synthetic Go subscription"
	updated, err := s.client.Subscriptions.Update(ctx, endpoint.ID, exchanger.SubscriptionUpdate{Name: name})
	requireSandboxCall(t, "update webhook subscription", err)
	if updated.Data.Endpoint.ID != endpoint.ID || updated.Data.Endpoint.Name != name {
		t.Fatal("webhook update did not retain the subscription identifier and name")
	}

	rotationKey := exchanger.Options{IdempotencyKey: "go-webhook-rotate-" + rand.Text()}
	rotated, err := s.client.Subscriptions.RotateSecret(ctx, endpoint.ID, rotationKey)
	requireSandboxCall(t, "rotate webhook secret", err)
	rotationReplay, err := s.client.Subscriptions.RotateSecret(ctx, endpoint.ID, rotationKey)
	requireSandboxCall(t, "replay webhook secret rotation", err)
	if rotated.Data.Endpoint.Secret == "" ||
		rotated.Data.Endpoint.Secret == endpoint.Secret || rotationReplay.Data.Endpoint.Secret == "" ||
		rotationReplay.Data.Endpoint.Secret != rotated.Data.Endpoint.Secret || !rotationReplay.Meta.IdempotencyReplayed {
		t.Fatal("rotation did not return a new secret or recover it on replay")
	}

	deleted, err := s.client.Subscriptions.Unsubscribe(ctx, endpoint.ID)
	requireSandboxCall(t, "delete webhook subscription", err)
	if !deleted.Data.Deleted || deleted.Data.ID != endpoint.ID {
		t.Fatal("webhook deletion did not acknowledge the same subscription")
	}
	_, err = s.client.Subscriptions.Get(ctx, endpoint.ID)
	var apiError *exchanger.APIError
	if !errors.As(err, &apiError) || apiError.Meta.HTTPStatus != http.StatusNotFound {
		t.Fatal("deleted subscription did not become inaccessible")
	}
}

// checkWebhook queues a real test delivery, drains only the sandbox queue, and
// authenticates the captured HTTP headers and original serialized bytes.
func (s sandboxScenario) checkWebhook(t *testing.T) {
	ctx := t.Context()
	fixture := s.credentials.Webhooks["v2"]
	if fixture.ID == "" || fixture.Secret == "" {
		t.Fatal("sandbox credentials do not contain the v2 webhook subscription")
	}
	result, err := s.client.Subscriptions.Test(ctx, exchanger.TestEventInput{
		EndpointID: &fixture.ID, EventType: "order.payment_received",
	})
	requireSandboxCall(t, "queue signed webhook event", err)
	if result.Data.Event.ID == "" || len(result.Data.Deliveries) == 0 {
		t.Fatal("test webhook did not schedule a delivery")
	}
	deliveryID := result.Data.Deliveries[0].ID
	retry, err := s.client.Notifications.Retry(ctx, deliveryID)
	requireSandboxCall(t, "retry the scheduled webhook delivery", err)
	if retry.Data.Delivery.ID != deliveryID || retry.Data.Delivery.SignatureVersion == nil ||
		*retry.Data.Delivery.SignatureVersion != "v2" {
		t.Fatal("delivery retry changed the delivery identifier or signing version")
	}
	s.runOperator(t, "drain-webhooks")
	verifier, err := s.client.Notifications.Verifier(fixture.Secret)
	requireSandboxCall(t, "configure webhook verifier", err)

	capture, err := os.Open(s.capture)
	if err != nil {
		t.Fatal("could not open the sandbox webhook capture")
	}
	t.Cleanup(func() {
		if err := capture.Close(); err != nil {
			t.Error("could not close the sandbox webhook capture")
		}
	})
	rows := bufio.NewScanner(capture)
	rows.Buffer(make([]byte, 4096), 1<<20)
	for rows.Scan() {
		var delivery struct {
			Headers http.Header `json:"headers"`
			Body    string      `json:"body"`
		}
		if err := json.Unmarshal(rows.Bytes(), &delivery); err != nil {
			t.Fatal("captured webhook record is not valid JSON")
		}
		var identity struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(delivery.Body), &identity); err != nil ||
			identity.ID != result.Data.Event.ID {
			continue
		}
		event, err := verifier.Verify(delivery.Headers, []byte(delivery.Body))
		requireSandboxCall(t, "authenticate captured webhook payload", err)
		if !event.Test || event.ID != identity.ID || event.Type != "api.test" || event.PayloadVersion != "v2" ||
			event.SampleOf != "order.payment_received" {
			t.Fatal("verified webhook did not match the requested sample event")
		}
		return
	}
	if err := rows.Err(); err != nil {
		t.Fatal("could not read the sandbox webhook capture")
	}
	t.Fatal("test webhook was not delivered to the sandbox capture")
}

// runOperator executes a sandbox action as separate command arguments.
// Cancellation follows the test context and failures disclose only the command
// name.
func (s sandboxScenario) runOperator(t *testing.T, arguments ...string) {
	t.Helper()
	operatorArguments := append([]string(nil), s.operator[1:]...)
	operatorArguments = append(operatorArguments, arguments...)
	command := exec.CommandContext(t.Context(), s.operator[0], operatorArguments...)
	if err := command.Run(); err != nil {
		t.Fatalf("sandbox operator command %s failed: %v", arguments[0], err)
	}
}

// sandboxUpload reads a nonempty synthetic fixture once so an explicit retry
// can reuse the original filename, content type and exact file bytes.
func sandboxUpload(t *testing.T, path, filename, contentType string) exchanger.Upload {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil || len(contents) == 0 {
		t.Fatalf("could not read the synthetic %s fixture", filename)
	}
	return exchanger.Upload{Filename: filename, ContentType: contentType, Data: contents}
}

// sandboxAmount converts the server's decimal text to an exact rational number.
// This keeps balance assertions independent of floating-point rounding.
func sandboxAmount(t *testing.T, value string) *big.Rat {
	t.Helper()
	amount, ok := new(big.Rat).SetString(value)
	if !ok {
		t.Fatal("sandbox payout returned a non-decimal accounting amount")
	}
	return amount
}

// requireSandboxCall identifies a failed operation at its call site. It reports
// the SDK error without dumping partner credentials or request bodies.
func requireSandboxCall(t *testing.T, operation string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", operation, err)
	}
}
