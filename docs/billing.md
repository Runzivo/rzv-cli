# Billing

| Command                                           | What it does                                                                                                                                                  |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `rzv billing`                                     | Minute balance for the period and the packs on sale.                                                                                                          |
| `rzv billing purchases`                           | Recent minute-pack orders.                                                                                                                                    |
| `rzv billing invoices`                            | Receipts and invoices. `--json` for the full rows.                                                                                                            |
| `rzv billing auto-recharge`                       | Auto-recharge settings. `set --enabled <true\|false> --threshold <minutes> --pack <id>` changes them (billing:write).                                         |
| `rzv billing country`                             | The workspace billing country. `set <code>` changes it for future purchases and `reset` clears it while the workspace has no credit purchase (billing:write). |
| `rzv billing marketplace`                         | The GitHub Marketplace plan for the workspace, if any.                                                                                                        |
| `rzv billing marketplace claimable`               | GitHub Marketplace purchases held because several workspaces are connected to the buying account, which this workspace can claim. Owner only.                 |
| `rzv billing marketplace claim --account-id <id>` | Links a held purchase to this workspace. Owner only; needs a recent sign-in.                                                                                  |
| `rzv billing checkout`                            | Starts a hosted checkout: `--pack <id> --operation-id <id>`. Reuse the same `--operation-id` when retrying.                                                   |
| `rzv billing portal`                              | A link to the payment provider's billing portal. Do not store it.                                                                                             |
| `rzv billing cancel --yes`                        | Cancels the Team or Business plan at the end of the current billing period. See [Cancelling a plan](#cancelling-a-plan).                                      |
| `rzv billing resume`                              | Keeps the plan: withdraws a scheduled cancellation before the period ends.                                                                                    |
| `rzv billing codes redeem --code-file <path>`     | Redeem a promo code or prepaid voucher.                                                                                                                       |

Checkout and portal links are sign-in capabilities. Live payments stay off until Runzivo enables them.

Save a redemption code in a file and pass its path with `--code-file`. The code may contain at most 64 bytes. The command does not store the input and only displays the safe code representation returned by the service.

Code redemption requires the workspace's `billing:write` permission. It works with a human sign-in or with an API key that has the `all:all` scope and whose creator still has that permission.

## GitHub Marketplace purchases held for several workspaces

- When several workspaces are connected to the same GitHub account, its Marketplace purchase is held until one of them claims it.
- `rzv billing marketplace claimable` lists the held purchases (`ACCOUNT ID`, `ACCOUNT`) that this workspace can claim, or says none is waiting.
- `--json` prints `{"workspace_id", "claimable":[{"account_id","account_login"}]}`.
- `rzv billing marketplace claim --account-id <id>` links the held purchase of that GitHub account to this workspace. The plan applies after the next billing check.
- `--json` prints `{"workspace_id", "marketplace_claim":{"account_id","account_login","already_linked"}}`.
- Repeating a claim reports that the purchase is already linked and changes nothing (`already_linked` is true).
- Both need a workspace owner signed in as a person. API keys are refused.
- `claim` also needs a fresh confirmation, as do `country set`, `country reset`, `auto-recharge set` and `portal`. In a terminal, `rzv` asks for a code sent to your email; see [Confirming an action with an emailed code](step-up.md).
- Refusals: this workspace is not connected to that GitHub account, no held purchase for that account (linked elsewhere, cancelled or none), or the workspace already has another active plan. Each exits non-zero with a one-line reason.

## Cancelling a plan

- `rzv billing cancel --yes` cancels the workspace's Team or Business plan. The cancellation takes effect at the end of the current billing period, and the command prints that date. Without `--yes` it only explains what would happen.
- The plan, its included minutes and credit stay usable until the period ends. No automatic prorated refund is issued, subject to Runzivo's refund policy and applicable law.
- Owners and admins get a confirmation email for each cancellation and each resumption.
- Optional exit survey: `--reason <too_expensive|missing_feature|switching_provider|not_using_enough|performance_reliability|temporary_pause|other>`, `--feedback <text>` (at most 1000 characters) and `--come-back <yes|maybe|no>`.
- `rzv billing resume` withdraws the cancellation before the period ends, so the plan renews as usual.
- Both need a workspace owner or administrator signed in as a person and a fresh confirmation; API keys are refused.
- `--operation-id <id>` makes a retry safe; `rzv` generates one when it is omitted and prints it with every failure. After `provider_unavailable`, retry with the same ID.
- `--json` prints `{"workspace_id", "operation_id", "subscription_change":{"operation_id","subscription_id","action","cancel_at_period_end","cancels_at","period_end"}}`.
- Refusals: a GitHub Marketplace plan (change it on GitHub), a complimentary plan (contact support), no plan, a plan still waiting for its first payment, a resume when the plan is not cancelled (`subscription_not_cancelled`), or a request overtaken by a newer change of the plan (`operation_superseded`).
- Messages follow `LANG` (English or Canadian French).

Back to [Workspace commands](workspace-commands.md).
