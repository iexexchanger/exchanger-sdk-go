package exchanger

import (
	"encoding/json"
	"net/url"
)

// ConfirmInput reports whether the customer paid. Only a provider can
// acknowledge settlement. Use Payments.Status to inspect that decision.
type ConfirmInput struct {
	confidential
	Type string `json:"type"`
}

// validate prevents an unspecified decision from being submitted as a
// customer declaration.
func (input ConfirmInput) validate() error {
	if input.Type != "paid" && input.Type != "unpaid" {
		return validationError("confirmation must be paid or unpaid")
	}
	return nil
}

// ReviewInput associates one review with either an order or a tracking code.
// Optional ratings use a scale of one to five. Zero omits a rating.
type ReviewInput struct {
	confidential
	Name       string `json:"name"`
	Text       string `json:"text"`
	Rating     int    `json:"rating,omitempty"`
	RateSpeed  int    `json:"rate_speed,omitempty"`
	OrderID    string `json:"order_id,omitempty"`
	TrackingID string `json:"tracking_id,omitempty"`
}

// validate enforces mutually exclusive order references and rejects
// out-of-range ratings before transmitting the review.
func (input ReviewInput) validate() error {
	if !present(input.Name, input.Text) || present(input.OrderID) == present(input.TrackingID) {
		return validationError("a review requires a name, text and one order reference")
	}
	if min(input.Rating, input.RateSpeed) < 0 || max(input.Rating, input.RateSpeed) > 5 {
		return validationError("invalid review rating")
	}
	return nil
}

// UploadInput reserves a temporary upload with the declared purpose and
// optional resource binding. Use the returned identifier with Files.Commit.
type UploadInput struct {
	confidential
	Purpose           string   `json:"purpose"`
	ResourceType      *string  `json:"resource_type,omitempty"`
	ResourceID        *string  `json:"resource_id,omitempty"`
	FieldKey          *string  `json:"field_key,omitempty"`
	AllowedExtensions []string `json:"allowed_extensions,omitempty"`
	MaxBytes          *int64   `json:"max_bytes,omitempty"`
}

// validate checks the upload purpose and rejects an invalid explicit
// size limit before allocating an upload intent.
func (input UploadInput) validate() error {
	if !present(input.Purpose) || (input.MaxBytes != nil && *input.MaxBytes <= 0) {
		return validationError("invalid upload purpose or file size")
	}
	return nil
}

// IdentityInput supplies values and committed upload identifiers grouped by
// the field keys advertised by Verification.IdentityForm.
type IdentityInput struct {
	confidential
	Fields             Fields              `json:"fields,omitempty"`
	FileIntentsByField map[string][]string `json:"file_intents_by_field,omitempty"`
}

// validate ensures a submission contains data from at least one identity
// field. Installation-specific field rules are checked by the server.
func (input IdentityInput) validate() error {
	if len(input.Fields) == 0 && len(input.FileIntentsByField) == 0 {
		return validationError("identity fields or file intents are required")
	}
	return nil
}

// CardInput references committed upload intents for a card check. Supply
// Order when creating a separate check for an existing order.
type CardInput struct {
	confidential
	Order                 *string  `json:"order,omitempty"`
	CurrencyID            *int64   `json:"currency_id,omitempty"`
	CardNumber            string   `json:"card_number"`
	Name                  *string  `json:"name,omitempty"`
	FileIntent            string   `json:"file_intent"`
	AdditionalFileIntents []string `json:"additional_file_intents,omitempty"`
}

// validate prevents a card verification without the required number and
// photo reference. The server controls allowed secondary photos.
func (input CardInput) validate() error {
	if !present(input.CardNumber, input.FileIntent) {
		return validationError("card number and file intent are required")
	}
	return nil
}

// VerificationInput submits one or both checks required for an order.
// Omitted checks do not resend previously submitted private information.
type VerificationInput struct {
	confidential
	Identity *IdentityInput `json:"identity,omitempty"`
	Card     *CardInput     `json:"card,omitempty"`
}

// validate applies the same input checks for linked and individual
// submissions and prevents an empty verification request.
func (input VerificationInput) validate() error {
	if input.Identity == nil && input.Card == nil {
		return validationError("select at least one verification")
	}
	if input.Identity != nil {
		if err := input.Identity.validate(); err != nil {
			return err
		}
	}
	if input.Card != nil {
		return input.Card.validate()
	}
	return nil
}

// SubscriptionInput creates a receiver for the selected webhook events.
// The returned signing secret is separate from the REST API credentials.
type SubscriptionInput struct {
	confidential
	Name           string   `json:"name"`
	URL            string   `json:"url"`
	Events         []string `json:"events"`
	PayloadVersion string   `json:"payload_version,omitempty"`
}

// validate checks the receiver and protocol before exposing its URL to
// the installation. The server enforces its destination policy.
func (input SubscriptionInput) validate() error {
	if !present(input.Name) || len(input.Events) == 0 || !present(input.Events...) {
		return validationError("a webhook name and events are required")
	}
	return validateDestination(input.URL, input.PayloadVersion)
}

// SubscriptionUpdate patches the supplied properties of a receiver.
// Leave the remaining properties unset to preserve their current values.
type SubscriptionUpdate struct {
	confidential
	Name           string   `json:"name,omitempty"`
	URL            string   `json:"url,omitempty"`
	Events         []string `json:"events,omitempty"`
	Status         string   `json:"status,omitempty"`
	PayloadVersion string   `json:"payload_version,omitempty"`
}

// validate rejects empty patches and invalid receiver settings. A patch
// may update the subscription without changing its destination.
func (input SubscriptionUpdate) validate() error {
	if input.Name == "" && input.URL == "" && len(input.Events) == 0 && input.Status == "" && input.PayloadVersion == "" {
		return validationError("supply at least one subscription change")
	}
	if input.URL != "" {
		return validateDestination(input.URL, input.PayloadVersion)
	}
	return validateVersion(input.PayloadVersion)
}

// validateDestination rejects a malformed receiver URL without copying
// any URL components, including private query values, into diagnostics.
func validateDestination(raw, version string) error {
	destination, err := url.Parse(raw)
	if err != nil || destination.Scheme != "https" || destination.Hostname() == "" ||
		destination.User != nil || destination.Fragment != "" {
		return validationError("a valid HTTPS receiver URL is required")
	}
	return validateVersion(version)
}

// validateVersion allows omission for the installation default. Explicit
// subscription versions must select the supported v2 protocol.
func validateVersion(version string) error {
	if version != "" && version != "v2" {
		return validationError("unsupported webhook payload version")
	}
	return nil
}

// TestEventInput requests a sample notification. Set EndpointID to limit
// delivery to one receiver and EventType to select an event sample.
type TestEventInput struct {
	confidential
	EndpointID *string         `json:"endpoint_id,omitempty"`
	EventType  string          `json:"event_type,omitempty"`
	Payload    json.RawMessage `json:"payload,omitempty"`
}

// validate allows an empty request to select the installation's default
// event. Explicit sample data must be a JSON object.
func (input TestEventInput) validate() error {
	if len(input.Payload) > 0 {
		var payload Fields
		if json.Unmarshal(input.Payload, &payload) != nil || payload == nil {
			return validationError("invalid sample payload")
		}
	}
	return nil
}

// SecretEndpoint includes a one-time signing secret. Explicitly store Secret
// in the receiver's secret store. Ordinary endpoint reads omit this field.
type SecretEndpoint struct {
	WebhookEndpoint
	Secret string `json:"secret"`
}

// SubscriptionReceipt is returned only on creation and secret rotation.
// Generic diagnostic output must never include this receipt's secret.
type SubscriptionReceipt struct {
	nonBody
	Endpoint SecretEndpoint `json:"endpoint"`
}
