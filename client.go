package exchanger

// Client is the entry point for one installation and credential set. Create it
// with [New] and reuse its resources across goroutines. Leave the resource
// fields unchanged and use a concurrency-safe transport when supplying your
// own.
//
// Each REST method takes a context for cancellation and a deadline. Supply at
// most one [Options] value to set a locale or correlation ID for that call. A
// successful [Result] keeps typed data and response metadata together. Treat
// the raw envelope as private.
//
// Use errors.As to distinguish a local [ValidationError] from an [APIError], a
// [ProtocolError] or a [TransportError]. When a write times out, the server may
// already have accepted it. Keep the original payload and key to recover the
// same operation. The client does not automatically repeat requests.
type Client struct {
	nonBody

	// System checks availability and authentication independently. Inspect
	// token health and quota before scheduling a large import.
	System *System

	// Registry resolves contract versions and schema documents. Use the
	// matching public or signed index to discover available keys.
	Registry *Registry

	// Catalog locates enabled directions for the selected currencies. Read the
	// route capabilities to build the current exchange form.
	Catalog *Catalog

	// Exchange prices drafts, runs preflight and submits orders. Persist the
	// reviewed request and key before committing an exchange.
	Exchange *Exchange

	// Orders reads a single exchange and applies customer actions. Check the
	// permitted transitions before declaring payment or cancelling.
	Orders *Orders

	// History searches the client’s orders and lists status labels. Use bounded
	// page traversal to import matching records incrementally.
	History *History

	// Payments prepares instructions and reports provider progress. Attaching a
	// receipt and confirming payment are separate actions.
	Payments *Payments

	// Verification discovers identity and card requirements. Submit only the
	// evidence requested for the current account or order.
	Verification *Verification

	// Files uploads verification evidence and route attachments. Use intent
	// UUIDs for verification and scoped tokens for form fields.
	Files *Files

	// Account reads the customer profile and manages reviews. Inspect the
	// current token grants before offering a signed workflow.
	Account *Account

	// Partners reports referral activity and commission balances. Match each
	// bonus adjustment to its original exchange when reconciling.
	Partners *Partners

	// Payouts previews fees and submits partner withdrawals. Check confirmation
	// requirements before interpreting a pending request.
	Payouts *Payouts

	// Subscriptions configures webhook receivers and signing secrets. Save each
	// newly issued secret with its endpoint ID before leaving the setup flow.
	Subscriptions *Subscriptions

	// Notifications tracks events and delivery attempts. Verify inbound
	// signatures locally and deduplicate by event ID.
	Notifications *Notifications
}

// New validates config and binds the resource clients to a single HTTP session.
// Construction performs no network I/O and returns a nil client on invalid
// settings.
//
// Omit both credential fields for public discovery. To check a configured API
// key and secret, call [System.Authenticate] through the returned client.
// Incoming webhooks use their own endpoint secret with
// [Notifications.Verifier].
func New(config Config) (*Client, error) {
	session, err := newSession(config)
	if err != nil {
		return nil, err
	}
	return &Client{
		System:        &System{session: session},
		Registry:      &Registry{session: session},
		Catalog:       &Catalog{session: session},
		Exchange:      &Exchange{session: session},
		Orders:        &Orders{session: session},
		History:       &History{session: session},
		Payments:      &Payments{session: session},
		Verification:  &Verification{session: session},
		Files:         &Files{session: session},
		Account:       &Account{session: session},
		Partners:      &Partners{session: session},
		Payouts:       &Payouts{session: session},
		Subscriptions: &Subscriptions{session: session},
		Notifications: &Notifications{session: session},
	}, nil
}
