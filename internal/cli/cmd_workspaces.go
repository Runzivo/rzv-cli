package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/Runzivo/rzv-cli/internal/api"
	"github.com/Runzivo/rzv-cli/internal/config"
)

const workspaceSelectionHint = "With a login session, a workspace can be an id, slug or display name.\nQuote names containing spaces. API keys require an exact workspace id."

const workspacesUsage = `Usage:
  rzv workspaces list [--json]                         Workspaces you belong to
  rzv workspaces select <workspace> [--json]        Use one for later commands
  rzv workspaces create --slug <slug> --name <name>    Create a workspace and select it
  rzv workspaces confirm-kind --kind <personal|organization> [--yes] [--workspace <id|slug|name>] [--json]
                                                        Confirm a workspace's type (owner only)
  rzv workspaces settings ...                           Read or update workspace settings
  rzv workspaces members ...                            List or manage workspace members
  rzv workspaces invitations ...                        Manage workspace invitations
  rzv workspaces closures list [--workspace <id>] [--json]
  rzv workspaces closures request --reason <text> --idempotency-key <key> [--workspace <id>] [--json]
  rzv workspaces closures cancel <request-id> --expected-version <n> [--workspace <id>] [--json]

` + workspaceSelectionHint + `

"rzv accounts ..." is accepted as an older name for "rzv workspaces ...".

` + workspaceAccessUsage

func init() {
	register("workspaces", "Manage workspaces, workspace access and closure requests", runWorkspaces)
	commandUsage["workspaces"] = workspacesUsage
}

func runWorkspaces(a *app, cmd *command) error {
	if len(cmd.args) == 0 {
		return usageError("%s", a.workspaceUsage())
	}
	switch cmd.args[0] {
	case "list":
		return workspacesList(a, cmd)
	case "select":
		return workspacesSelect(a, cmd)
	case "create":
		return workspacesCreate(a, cmd)
	case "confirm-kind":
		return workspacesConfirmKind(a, cmd)
	case "settings", "members", "invitations":
		return workspaceAccess(a, cmd)
	case "closures":
		return workspaceClosures(a, cmd)
	default:
		return usageError("%s", a.workspaceUsage())
	}
}

func workspaceClosures(a *app, cmd *command) error {
	if len(cmd.args) < 2 {
		return usageError("%s", a.workspaceUsage())
	}
	switch cmd.args[1] {
	case "list":
		return closuresList(a, cmd)
	case "request":
		return closuresRequest(a, cmd)
	case "cancel":
		return closuresCancel(a, cmd)
	}
	return usageError("%s", a.workspaceUsage())
}
func closuresList(a *app, cmd *command) error {
	if err := cmd.allow("workspace", "account"); err != nil {
		return err
	}
	if err := cmd.expectArgs(2, "rzv workspaces closures list [--workspace <id>] [--json]"); err != nil {
		return err
	}
	id, c, err := a.workspaceClient(cmd)
	if err != nil {
		return err
	}
	values, err := c.ClosureRequests(a.ctx, id)
	if err != nil {
		return apiError(err, "The closure request was not found in this workspace.")
	}
	a.output(cmd, map[string]any{"workspace_id": id, "requests": values}, renderClosures(values))
	return nil
}
func closuresRequest(a *app, cmd *command) error {
	if err := cmd.allow("workspace", "account", "reason", "idempotency-key"); err != nil {
		return err
	}
	if err := cmd.expectArgs(2, "rzv workspaces closures request --reason <text> --idempotency-key <key> [--workspace <id>] [--json]"); err != nil {
		return err
	}
	reason, err := cmd.required("reason")
	if err != nil {
		return err
	}
	key, err := cmd.required("idempotency-key")
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || strings.TrimSpace(key) != key || len(reason) > 1000 || len(key) < 8 || len(key) > 200 {
		return usageError("--reason must be 1 to 1000 bytes and --idempotency-key 8 to 200 bytes.")
	}
	id, c, err := a.workspaceClient(cmd)
	if err != nil {
		return err
	}
	var value *api.ClosureRequest
	err = a.withStepUp(cmd, c, api.StepUpAccountSecurity, func() (err error) {
		value, err = c.RequestClosure(a.ctx, id, api.ClosureRequestInput{Reason: reason, IdempotencyKey: key})
		return err
	})
	if err != nil {
		return apiError(err, "The closure request was not found in this workspace.")
	}
	a.output(cmd, map[string]any{"workspace_id": id, "request": value}, renderClosure(*value))
	return nil
}
func closuresCancel(a *app, cmd *command) error {
	if err := cmd.allow("workspace", "account", "expected-version"); err != nil {
		return err
	}
	if err := cmd.expectArgs(3, "rzv workspaces closures cancel <request-id> --expected-version <n> [--workspace <id>] [--json]"); err != nil {
		return err
	}
	requestID := strings.TrimSpace(cmd.args[2])
	raw, err := cmd.required("expected-version")
	if err != nil {
		return err
	}
	version, err := strconv.ParseInt(raw, 10, 64)
	if requestID == "" || len(requestID) > 64 || err != nil || version < 1 {
		return usageError("<request-id> must be at most 64 bytes and --expected-version must be at least 1.")
	}
	id, c, err := a.workspaceClient(cmd)
	if err != nil {
		return err
	}
	var value *api.ClosureRequest
	err = a.withStepUp(cmd, c, api.StepUpAccountSecurity, func() (err error) {
		value, err = c.CancelClosure(a.ctx, id, requestID, version)
		return err
	})
	if err != nil {
		return apiError(err, "The closure request was not found in this workspace.")
	}
	a.output(cmd, map[string]any{"workspace_id": id, "request": value}, renderClosure(*value))
	return nil
}
func renderClosures(values []api.ClosureRequest) string {
	if len(values) == 0 {
		return "No closure requests."
	}
	var table strings.Builder
	w := tabwriter.NewWriter(&table, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tSTATUS\tVERSION\tREQUESTED BY\tREQUESTED\tDECIDED BY\tDECIDED\tNOTE\tREASON")
	for _, v := range values {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n", display(v.ID), display(v.Status), v.Version, displayOrDash(v.RequestedBy.Email), display(v.RequestedAt), displayOrDash(v.DecidedByType), displayOrDash(v.DecidedAt), displayOrDash(v.DecisionNote), display(v.Reason))
	}
	_ = w.Flush()
	return "Closure requests:\n" + strings.TrimSuffix(table.String(), "\n")
}
func renderClosure(v api.ClosureRequest) string {
	return fmt.Sprintf("- %s: %s (version %d), requested %s by %s, reason: %s, decided %s by %s, note: %s", display(v.ID), display(v.Status), v.Version, display(v.RequestedAt), displayOrDash(v.RequestedBy.Email), display(v.Reason), displayOrDash(v.DecidedAt), displayOrDash(v.DecidedByType), displayOrDash(v.DecisionNote))
}

func workspacesList(a *app, cmd *command) error {
	if err := cmd.allow(); err != nil {
		return err
	}
	if err := cmd.expectArgs(1, "rzv workspaces list [--json]"); err != nil {
		return err
	}
	client, creds, err := a.humanClient()
	if err != nil {
		return err
	}
	memberships, err := client.Memberships(a.ctx)
	if err != nil {
		return apiError(err, "")
	}
	var selected any
	if creds.SelectedWorkspace != "" {
		selected = creds.SelectedWorkspace
	}
	if (len(memberships) == 0 || (isNonInteractive(a, cmd) && cmd.options["output"] == "" && !cmd.flags["wide"] && cmd.options["query"] == "" && a.Getenv("RZV_DEFAULT_OUTPUT") == "")) && !cmd.json() {
		a.output(cmd, map[string]any{"workspaces": memberships, "selected_workspace_id": selected},
			a.renderWorkspaces(memberships, creds.SelectedWorkspace))
		return nil
	}
	tbl := &TableDef{
		Columns:     []string{"NAME", "SLUG", "ROLE", "KIND", "ACTIVE"},
		WideColumns: []string{"ID", "NAME", "SLUG", "ROLE", "KIND", "ACTIVE"},
	}
	for _, m := range memberships {
		active := ""
		if m.TenantID == creds.SelectedWorkspace {
			active = "*"
		}
		kind := display(string(m.Kind))
		if kind == "" {
			kind = "-"
		}
		tbl.Rows = append(tbl.Rows, []string{display(m.TenantName), display(m.TenantSlug), display(m.Role), kind, active})
		tbl.WideRows = append(tbl.WideRows, []string{display(m.TenantID), display(m.TenantName), display(m.TenantSlug), display(m.Role), kind, active})
	}
	return a.outputResource(cmd, map[string]any{"workspaces": memberships, "selected_workspace_id": selected}, tbl)
}

func (a *app) renderWorkspaces(memberships []api.Membership, selected string) string {
	if len(memberships) == 0 {
		return "No workspaces are available. Create one with `rzv workspaces create` or in the Runzivo portal."
	}
	lines := []string{"Workspaces:"}
	for _, m := range memberships {
		mark := ""
		if m.TenantID == selected {
			mark = " (selected)"
		}
		kind := ""
		if label := a.kindLabel(m); label != "" {
			kind = ", " + label
		}
		lines = append(lines, fmt.Sprintf("- %s [%s] (%s, %s)%s%s", display(m.TenantName), display(m.TenantID), display(m.TenantSlug), display(m.Role), kind, mark))
	}
	return strings.Join(lines, "\n")
}

func workspacesSelect(a *app, cmd *command) error {
	if err := cmd.allow(); err != nil {
		return err
	}
	if len(cmd.args) != 1 && len(cmd.args) != 2 {
		return usageError("Usage: rzv workspaces select [<workspace>] [--json]")
	}
	client, _, err := a.humanClient()
	if err != nil {
		return err
	}
	memberships, err := client.Memberships(a.ctx)
	if err != nil {
		return apiError(err, "")
	}
	var id string
	if len(cmd.args) == 1 {
		if isNonInteractive(a, cmd) {
			return usageError("Usage: rzv workspaces select <workspace> [--json]")
		}
		chosen, fErr := selectWorkspaceFuzzy(memberships)
		if fErr != nil {
			return fErr
		}
		id = chosen.TenantID
	} else {
		// Resolve the reference before saving the id.
		id, err = a.matchWorkspace(memberships, cmd.args[1])
		if err != nil {
			return err
		}
		if id == "" {
			return accessError("You are not a member of workspace %s.", display(cmd.args[1]))
		}
	}
	if err := a.Store.Update(a.ctx, credentialLockWait, func(c *config.Credentials) error { c.SelectedWorkspace = id; return nil }); err != nil {
		return err
	}
	a.output(cmd, map[string]string{"selected_workspace_id": id}, a.text("Selected workspace: ", "Espace de travail sélectionné : ")+workspaceLabel(memberships, id))
	return nil
}

func workspacesCreate(a *app, cmd *command) error {
	if err := cmd.allow("slug", "name"); err != nil {
		return err
	}
	if err := cmd.expectArgs(1, "rzv workspaces create --slug <slug> --name <name> [--json]"); err != nil {
		return err
	}
	slug, err := cmd.required("slug")
	if err != nil {
		return err
	}
	name, err := cmd.required("name")
	if err != nil {
		return err
	}
	client, _, err := a.humanClient()
	if err != nil {
		return err
	}
	// Derived from slug and name, so retrying the same command replays the
	// original creation instead of conflicting.
	sum := sha256.Sum256([]byte(slug + "\n" + name))
	workspace, err := client.CreateWorkspace(a.ctx, api.CreateWorkspaceInput{Slug: slug, Name: name, IdempotencyKey: hex.EncodeToString(sum[:])})
	if err != nil {
		return createWorkspaceError(err, slug)
	}
	if err := a.Store.Update(a.ctx, credentialLockWait, func(c *config.Credentials) error { c.SelectedWorkspace = workspace.TenantID; return nil }); err != nil {
		return err
	}
	a.output(cmd, map[string]any{"workspace": workspace, "selected_workspace_id": workspace.TenantID},
		fmt.Sprintf("Created workspace %s [%s] and selected it.", display(workspace.TenantName), display(workspace.TenantID)))
	return nil
}

func createWorkspaceError(err error, slug string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch {
	case apiErr.Status == 403 && apiErr.Code == "signups_closed":
		return newError("registration_closed", exitAccessDenied, "Self-service sign-up is closed. Existing customers can still sign in and use their workspaces.")
	case apiErr.Status == 403 && apiErr.Code == "captcha_verification_failed":
		return accessError("Workspace sign-up needs a CAPTCHA check. Create the workspace in the Runzivo portal instead.")
	case apiErr.Status == 503 && apiErr.Code == "captcha_verification_unavailable":
		return newError(apiErr.Code, exitUnavailable, "Workspace protection is temporarily unavailable. Try again shortly.")
	case apiErr.Status == 409 && apiErr.Code == "workspace_slug_taken":
		return conflictError("The workspace slug %s is already taken. Choose a different --slug.", display(slug))
	case apiErr.Status == 409 && apiErr.Code == "idempotency_key_conflict":
		return conflictError("An earlier attempt with this slug used a different name. Retry with the original --name, or choose a new --slug.")
	case apiErr.Status == 400:
		return usageError("The slug or name was rejected. --slug must be lowercase letters, digits and inner hyphens (at most 63 characters); --name must not be empty (at most 255 characters).")
	}
	return apiError(err, "")
}

func (a *app) workspaceUsage() string {
	return strings.Replace(workspacesUsage, workspaceSelectionHint, a.text(workspaceSelectionHint, "Avec une session de connexion, utilisez un identifiant, un slug ou un nom d’espace de travail.\nMettez les noms contenant des espaces entre guillemets. Les clés API exigent un identifiant exact d’espace de travail."), 1)
}
