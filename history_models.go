package exchanger

// OrderStatusDictionaryItem describes one configured status, its presentation and
// whether it permits further actions.
//
// Installations may publish different status sets.
type OrderStatusDictionaryItem struct {
	ID                    int64   `json:"id"`
	Key                   string  `json:"key"`
	Name                  string  `json:"name"`
	IsFinal               bool    `json:"is_final"`
	IsPaymentFlow         bool    `json:"is_payment_flow"`
	IsProblem             bool    `json:"is_problem"`
	Color                 *string `json:"color"`
	Class                 *string `json:"class"`
	AllowsOperatorActions bool    `json:"allows_operator_actions"`
	Sorting               int64   `json:"sorting"`
}

// StatusList groups the installation's configured order states.
//
// Index entries by their stable keys when rendering a local status dictionary.
type StatusList struct {
	Statuses []OrderStatusDictionaryItem `json:"statuses"`
}
