package cli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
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
		return usageError("%s", a.text(
			"--reason must be one of too_expensive, missing_feature, switching_provider, not_using_enough, performance_reliability, temporary_pause, other.",
			"--reason doit être too_expensive, missing_feature, switching_provider, not_using_enough, performance_reliability, temporary_pause ou other."))
	}
	if survey.ComeBack != "" && survey.ComeBack != "yes" && survey.ComeBack != "maybe" && survey.ComeBack != "no" {
		return usageError("%s", a.text("--come-back must be yes, maybe or no.", "--come-back doit être yes, maybe ou no."))
	}
	if utf8.RuneCountInString(survey.Improvement) > maxFeedbackChars {
		return usageError("%s", fmt.Sprintf(a.text("--feedback can be at most %d characters.", "--feedback peut contenir au plus %d caractères."), maxFeedbackChars))
	}
	if *survey == (api.CancellationSurvey{}) {
		survey = nil
	}
	if !cmd.flags["yes"] {
		return usageError("%s", a.text(
			"This cancels the workspace's plan. The cancellation takes effect at the end of the current billing period; the plan, its included minutes and credit stay usable until then. No automatic prorated refund is issued, subject to our refund policy and applicable law. Run again with --yes to cancel.",
			"Cette commande annule le forfait de l’espace de travail. L’annulation prend effet à la fin de la période de facturation en cours; le forfait, ses minutes incluses et le crédit restent utilisables d’ici là. Aucun remboursement automatique au prorata n’est émis, sous réserve de notre politique de remboursement et des lois applicables. Relancez la commande avec --yes pour annuler.")+"\n"+billingCancelUsage)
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
		return a.subscriptionChangeError(err, operationID)
	}
	ends := result.CancelsAt
	if ends == nil {
		ends = result.PeriodEnd
	}
	text := fmt.Sprintf(a.text(
		"We're sorry to see you go. The plan for workspace %s is cancelled. The cancellation takes effect at the end of the current billing period, on %s; its included minutes and credit stay usable until then. No automatic prorated refund is issued, subject to our refund policy and applicable law.\nChanged your mind? Run `rzv billing resume` before then.",
		"Nous sommes désolés de vous voir partir. Le forfait de l’espace de travail %s est annulé. L’annulation prend effet à la fin de la période de facturation en cours, le %s; ses minutes incluses et le crédit restent utilisables d’ici là. Aucun remboursement automatique au prorata n’est émis, sous réserve de notre politique de remboursement et des lois applicables.\nVous avez changé d’avis? Lancez `rzv billing resume` avant cette date."),
		display(id), a.endsOn(ends))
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
		return a.subscriptionChangeError(err, operationID)
	}
	a.output(cmd, map[string]any{"workspace_id": id, "operation_id": operationID, "subscription_change": result},
		fmt.Sprintf(a.text("The plan for workspace %s will renew as usual.", "Le forfait de l’espace de travail %s sera renouvelé comme d’habitude."), display(id)))
	return nil
}

// subscriptionChangeError explains the refusals of a plan cancellation and
// always names the operation ID, so a retry or a support request can quote it.
func (a *app) subscriptionChangeError(err error, operationID string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	var cliErr *Error
	switch apiErr.Code {
	case "subscription_managed_by_github":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("This plan is billed through GitHub Marketplace. Change or cancel it on GitHub.", "Ce forfait est facturé par GitHub Marketplace. Modifiez-le ou annulez-le sur GitHub."))
	case "subscription_complimentary":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("Runzivo set up this plan for your workspace. Contact support to change it.", "Runzivo a configuré ce forfait pour votre espace de travail. Communiquez avec le soutien pour le modifier."))
	case "subscription_not_found":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("This workspace has no Team or Business plan to change.", "Cet espace de travail n’a pas de forfait Team ou Business à modifier."))
	case "subscription_not_cancelled":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("This plan isn't cancelled, so there is nothing to resume.", "Ce forfait n’est pas annulé, il n’y a donc rien à garder."))
	case "subscription_not_cancellable":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("The plan cannot be changed now: it is waiting for its first payment or has already ended.", "Le forfait ne peut pas être modifié maintenant : il attend son premier paiement ou a déjà pris fin."))
	case "subscription_change_requires_person":
		cliErr = newError(apiErr.Code, exitAccessDenied, "%s", a.text("Cancelling or resuming a plan needs a person signed in, not an API key.", "Annuler ou garder un forfait exige une personne connectée, pas une clé d’API."))
	case "operation_conflict":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("That --operation-id was already used for a different request. Use a new one.", "Cet --operation-id a déjà servi pour une autre demande. Utilisez-en un nouveau."))
	case "operation_superseded":
		cliErr = newError(apiErr.Code, exitFailure, "%s", a.text("The plan changed since this request started. Check `rzv billing` and run the command again with a new --operation-id if needed.", "Le forfait a changé depuis le début de cette demande. Vérifiez `rzv billing` et relancez la commande avec un nouvel --operation-id au besoin."))
	case "provider_unavailable":
		cliErr = newError(apiErr.Code, exitUnavailable, "%s", a.text("The payment provider did not confirm the change. It may still go through; retry with the same --operation-id.", "Le fournisseur de paiement n’a pas confirmé la modification. Elle pourrait tout de même aboutir; réessayez avec le même --operation-id."))
	case "permission_required":
		cliErr = newError(apiErr.Code, exitAccessDenied, "%s", a.text("Only workspace owners and administrators can cancel or resume the plan.", "Seuls les propriétaires et les administrateurs de l’espace de travail peuvent annuler ou garder le forfait."))
	default:
		mapped := apiError(err, "")
		if !errors.As(mapped, &cliErr) {
			return mapped
		}
	}
	cliErr.Message += "\n" + fmt.Sprintf(a.text("Operation ID: %s", "ID d’opération : %s"), display(operationID))
	return cliErr
}

// endsOn is the period end as a UTC date.
func (a *app) endsOn(value *string) string {
	if value == nil || *value == "" {
		return a.text("the end of the paid period", "la fin de la période payée")
	}
	if at, err := time.Parse(time.RFC3339, *value); err == nil {
		return at.UTC().Format(time.DateOnly) + " (UTC)"
	}
	return display(*value)
}

func newOperationID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	return "cli-" + hex.EncodeToString(raw[:])
}
