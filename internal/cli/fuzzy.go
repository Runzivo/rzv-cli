package cli

import (
	"fmt"

	"github.com/Runzivo/rzv-cli/internal/api"
	fuzzyfinder "github.com/zsoftly/go-fuzzyfinder"
)

// selectWorkspaceFuzzy launches an interactive fuzzy finder for choosing a workspace.
func selectWorkspaceFuzzy(memberships []api.Membership) (api.Membership, error) {
	if len(memberships) == 0 {
		return api.Membership{}, fmt.Errorf("no workspaces available")
	}
	idx, err := fuzzyfinder.Find(
		memberships,
		func(i int) string {
			m := memberships[i]
			return fmt.Sprintf("%s (%s) [%s]", m.TenantName, m.TenantSlug, m.Role)
		},
		fuzzyfinder.WithPreviewWindow(func(i, w, h int) string {
			if i == -1 {
				return ""
			}
			m := memberships[i]
			return fmt.Sprintf("Name: %s\nSlug: %s\nID:   %s\nRole: %s\nKind: %s",
				m.TenantName, m.TenantSlug, m.TenantID, m.Role, m.Kind)
		}),
	)
	if err != nil {
		return api.Membership{}, err
	}
	return memberships[idx], nil
}
