package api

import (
	"context"
	"net/http"
)

// CancellationSurvey is the optional exit survey sent with a cancellation.
// Empty answers are omitted.
type CancellationSurvey struct {
	Reason      string `json:"reason,omitempty"`
	Improvement string `json:"improvement,omitempty"`
	ComeBack    string `json:"come_back,omitempty"`
}

// SubscriptionChange is cancelCustomerDirectSubscription's and
// resumeCustomerDirectSubscription's result: Stripe's confirmation of one
// request. The subscription's state follows in billing/plans.
type SubscriptionChange struct {
	OperationID       string  `json:"operation_id"`
	SubscriptionID    string  `json:"subscription_id"`
	Action            string  `json:"action"`
	CancelAtPeriodEnd bool    `json:"cancel_at_period_end"`
	CancelsAt         *string `json:"cancels_at"`
	PeriodEnd         *string `json:"period_end"`
}

// CancelSubscription calls cancelCustomerDirectSubscription: the workspace's
// direct plan ends at the end of its paid period. Retry with the same
// operation ID.
func (c *Client) CancelSubscription(ctx context.Context, tenantID, operationID string, survey *CancellationSurvey) (*SubscriptionChange, error) {
	body := struct {
		ClientOperationID string              `json:"client_operation_id"`
		Survey            *CancellationSurvey `json:"survey,omitempty"`
	}{operationID, survey}
	return c.changeSubscription(ctx, tenantID, "cancel", body)
}

// ResumeSubscription calls resumeCustomerDirectSubscription: a scheduled
// cancellation is withdrawn and the plan renews as usual.
func (c *Client) ResumeSubscription(ctx context.Context, tenantID, operationID string) (*SubscriptionChange, error) {
	body := struct {
		ClientOperationID string `json:"client_operation_id"`
	}{operationID}
	return c.changeSubscription(ctx, tenantID, "resume", body)
}

func (c *Client) changeSubscription(ctx context.Context, tenantID, action string, body any) (*SubscriptionChange, error) {
	var out SubscriptionChange
	if err := c.do(ctx, http.MethodPost, tenantPath(tenantID, "/billing/subscription/"+action), nil, body, &out); err != nil {
		return nil, err
	}
	if err := required(out.OperationID != "" && out.Action == action); err != nil {
		return nil, err
	}
	return &out, nil
}
