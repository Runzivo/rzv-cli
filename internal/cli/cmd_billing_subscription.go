package cli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/Runzivo/rzv-cli/internal/api"
)

const (
	billingCancelUsage = "rzv billing cancel --yes [--reason <reason>] [--feedback <text>] [--come-back <yes|maybe|no>] [--operation-id <id>] [--workspace <id>] [--json]"
	billingResumeUsage = "rzv billing resume [--operation-id <id>] [--workspace <id>] [--json]"
	maxFeedbackChars   = 1000
)

var cancellationReasons = map[string]bool{"too_expensive": true, "missing_feature": true, "switching_provider": true, "not_using_enough": true, "performance_reliability": true, "temporary_pause": true, "other": true}

// runBillingCancel cancels the workspace's Team or Business plan at the end
// of its paid period. The exit survey flags are optional. Without --yes it
// only explains what would happen.
func runBillingCancel(a *app, cmd *command) error {
	if err := cmd.allow("workspace", "account", "yes", "reason", "feedback", "come-back", "operation-id"); err != nil {
		return err
	}
	if err := cmd.expectArgs(1, billingCancelUsage); err != nil {
		return err
	}
	survey := &api.CancellationSurvey{Reason: cmd.options["reason"], Improvement: cmd.options["feedback"], ComeBack: cmd.options["come-back"]}
	if survey.Reason != "" && !cancellationReasons[survey.Reason] {
		return usageError("--reason must be one of too_expensive, missing_feature, switching_provider, not_using_enough, performance_reliability, temporary_pause, other.")
	}
	if survey.ComeBack != "" && survey.ComeBack != "yes" && survey.ComeBack != "maybe" && survey.ComeBack != "no" {
		return usageError("--come-back must be yes, maybe or no.")
	}
	if utf8.RuneCountInString(survey.Improvement) > maxFeedbackChars {
		return usageError("--feedback can be at most %d characters.", maxFeedbackChars)
	}
	if *survey == (api.CancellationSurvey{}) {
		survey = nil
	}
	if !cmd.flags["yes"] {
		return usageError("%s", "This cancels the workspace's plan at the end of its paid period. The plan, its included minutes and credit stay usable until then; nothing is refunded. Run again with --yes to cancel.\n"+billingCancelUsage)
	}
	operationID := cmd.options["operation-id"]
	if operationID == "" {
		operationID = newOperationID()
	}
	id, client, err := a.workspaceClient(cmd)
	if err != nil {
		return err
	}
	var result *api.SubscriptionChange
	err = a.withStepUp(cmd, client, api.StepUpBilling, func() (err error) {
		result, err = client.CancelSubscription(a.ctx, id, operationID, survey)
		return err
	})
	if err != nil {
		return subscriptionChangeError(err, operationID)
	}
	ends := result.CancelsAt
	if ends == nil {
		ends = result.PeriodEnd
	}
	text := fmt.Sprintf("We're sorry to see you go. The plan for workspace %s is cancelled and stays active until %s; its included minutes and credit stay usable until then.\nChanged your mind? Run `rzv billing resume` before then.", display(id), endsOn(ends))
	a.output(cmd, map[string]any{"workspace_id": id, "operation_id": operationID, "subscription_change": result}, text)
	return nil
}

// runBillingResume withdraws a scheduled cancellation.
func runBillingResume(a *app, cmd *command) error {
	if err := cmd.allow("workspace", "account", "operation-id"); err != nil {
		return err
	}
	if err := cmd.expectArgs(1, billingResumeUsage); err != nil {
		return err
	}
	operationID := cmd.options["operation-id"]
	if operationID == "" {
		operationID = newOperationID()
	}
	id, client, err := a.workspaceClient(cmd)
	if err != nil {
		return err
	}
	var result *api.SubscriptionChange
	err = a.withStepUp(cmd, client, api.StepUpBilling, func() (err error) {
		result, err = client.ResumeSubscription(a.ctx, id, operationID)
		return err
	})
	if err != nil {
		return subscriptionChangeError(err, operationID)
	}
	a.output(cmd, map[string]any{"workspace_id": id, "operation_id": operationID, "subscription_change": result}, "The plan for workspace "+display(id)+" will renew as usual.")
	return nil
}

// subscriptionChangeError explains the refusals of a plan cancellation.
func subscriptionChangeError(err error, operationID string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Code {
	case "subscription_managed_by_github":
		return newError(apiErr.Code, exitFailure, "This plan is billed through GitHub Marketplace. Change or cancel it on GitHub.")
	case "subscription_complimentary":
		return newError(apiErr.Code, exitFailure, "This is a complimentary plan from Runzivo. Contact support to change it.")
	case "subscription_not_found":
		return newError(apiErr.Code, exitFailure, "This workspace has no Team or Business plan to change.")
	case "subscription_not_cancellable":
		return newError(apiErr.Code, exitFailure, "The plan cannot be changed now: it is waiting for its first payment or has already ended.")
	case "subscription_change_requires_person":
		return newError(apiErr.Code, exitAccessDenied, "Cancelling or resuming a plan needs a person signed in, not an API key.")
	case "operation_conflict":
		return newError(apiErr.Code, exitFailure, "That --operation-id was already used for a different request. Use a new one.")
	case "provider_unavailable":
		return newError(apiErr.Code, exitUnavailable, "The payment provider did not confirm the change. Retry with --operation-id %s.", operationID)
	case "permission_required":
		return newError(apiErr.Code, exitAccessDenied, "Only workspace owners and administrators can cancel or resume the plan.")
	}
	return apiError(err, "")
}

func newOperationID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	return "cli-" + hex.EncodeToString(raw[:])
}

func endsOn(value *string) string {
	if value == nil || *value == "" {
		return "the end of the paid period"
	}
	return display(*value) + " (UTC)"
}
