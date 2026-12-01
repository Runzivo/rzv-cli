package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestBillingCancelAndResume(t *testing.T) {
	h := selectedHarness(t)
	var seen []map[string]any
	h.routes["POST /v1/customer/tenants/t-1/billing/subscription/cancel"] = func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var value map[string]any
		_ = json.Unmarshal(body, &value)
		seen = append(seen, value)
		_, _ = w.Write([]byte(`{"operation_id":"op-1","subscription_id":"sub-1","action":"cancel","cancel_at_period_end":true,"cancels_at":"2026-12-31T00:00:00Z","period_end":"2026-12-31T00:00:00Z"}`))
	}
	// Without --yes nothing is sent.
	if code, _, errOut := h.run("billing", "cancel"); code != exitUsage || !strings.Contains(errOut, "--yes") || len(seen) != 0 {
		t.Fatalf("cancel without --yes: %d %q sent=%d", code, errOut, len(seen))
	}
	if code, out, errOut := h.run("billing", "cancel", "--yes", "--reason", "too_expensive", "--feedback", "Cheaper please", "--come-back", "maybe", "--operation-id", "op-1"); code != 0 || !strings.Contains(out, "at the end of the current billing period, on 2026-12-31 (UTC);") || !strings.Contains(out, "No automatic prorated refund is issued") || !strings.Contains(out, "rzv billing resume") {
		t.Fatalf("cancel: %d %q %q", code, out, errOut)
	}
	survey, _ := seen[0]["survey"].(map[string]any)
	if seen[0]["client_operation_id"] != "op-1" || survey["reason"] != "too_expensive" || survey["improvement"] != "Cheaper please" || survey["come_back"] != "maybe" {
		t.Fatalf("cancel body = %#v", seen[0])
	}
	// The survey is optional and an operation ID is generated.
	if code, out, _ := h.run("billing", "cancel", "--yes", "--json"); code != 0 || !strings.Contains(out, `"subscription_change"`) {
		t.Fatalf("cancel --json: %d %q", code, out)
	}
	if _, hasSurvey := seen[1]["survey"]; hasSurvey || !strings.HasPrefix(seen[1]["client_operation_id"].(string), "cli-") {
		t.Fatalf("plain cancel body = %#v", seen[1])
	}
	for _, args := range [][]string{
		{"billing", "cancel", "--yes", "--reason", "angry"},
		{"billing", "cancel", "--yes", "--come-back", "never"},
		{"billing", "cancel", "--yes", "--feedback", strings.Repeat("x", 1001)},
	} {
		if code, _, _ := h.run(args...); code != exitUsage {
			t.Fatalf("%v = %d; want usage", args, code)
		}
	}
	for code, want := range map[string]string{
		"subscription_managed_by_github": "Change or cancel it on GitHub",
		"subscription_complimentary":     "Contact support",
		"provider_unavailable":           "retry with the same --operation-id",
	} {
		status := 409
		if code == "provider_unavailable" {
			status = 502
		}
		h.json("POST /v1/customer/tenants/t-1/billing/subscription/cancel", status, `{"error":{"code":"`+code+`"}}`)
		if exit, _, errOut := h.run("billing", "cancel", "--yes", "--operation-id", "op-2"); exit == 0 || !strings.Contains(errOut, want) || !strings.Contains(errOut, "Operation ID: op-2") {
			t.Fatalf("%s: %d %q", code, exit, errOut)
		}
	}

	// Any other failure also names the operation ID.
	h.json("POST /v1/customer/tenants/t-1/billing/subscription/cancel", 500, `{"error":{"code":"internal_error"}}`)
	if exit, _, errOut := h.run("billing", "cancel", "--yes", "--operation-id", "op-4"); exit == 0 || !strings.Contains(errOut, "Operation ID: op-4") {
		t.Fatalf("internal error: %d %q", exit, errOut)
	}
	h.json("POST /v1/customer/tenants/t-1/billing/subscription/resume", 200, `{"operation_id":"op-3","subscription_id":"sub-1","action":"resume","cancel_at_period_end":false,"cancels_at":null,"period_end":"2026-12-31T00:00:00Z"}`)
	if code, out, _ := h.run("billing", "resume"); code != 0 || !strings.Contains(out, "will renew as usual") {
		t.Fatalf("resume: %d %q", code, out)
	}
	h.env["LANG"] = "fr_CA.UTF-8"
	if code, out, _ := h.run("billing", "resume"); code != 0 || !strings.Contains(out, "sera renouvelé comme d’habitude") {
		t.Fatalf("resume fr-CA: %d %q", code, out)
	}
	delete(h.env, "LANG")
	h.json("POST /v1/customer/tenants/t-1/billing/subscription/resume", 409, `{"error":{"code":"subscription_not_cancelled"}}`)
	if exit, _, errOut := h.run("billing", "resume", "--operation-id", "op-5"); exit != exitFailure || !strings.Contains(errOut, "nothing to resume") || !strings.Contains(errOut, "Operation ID: op-5") {
		t.Fatalf("resume of an active plan: %d %q", exit, errOut)
	}
	if code, _, _ := h.run("billing", "resume", "--reason", "other"); code != exitUsage {
		t.Fatalf("resume with a survey flag = %d; want usage", code)
	}
}
