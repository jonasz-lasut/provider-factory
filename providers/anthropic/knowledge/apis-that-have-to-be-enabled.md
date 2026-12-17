---
description: Anthropic APIs that answer 403 or 404 until Anthropic enables them for an organization, and how to tell that from a provider defect
tags: [task/triage, task/e2e, task/bump]
verified: 2026-12-17
sources:
  - https://platform.claude.com/docs/en/agents-and-tools/mcp-tunnels/overview
---

| Resource | Answer without access |
| --- | --- |
| Tunnels | 403 "Tunnel management API is not enabled" |
| Spend limits | 403 "Managing spend limits through the Admin API is not enabled for this organization" |
| Organization webhooks | 404, the same as for a path that doesn't exist |
| RBAC, Claude Tag | Needs a Claude Enterprise organization |

A setting that works in the Console proves nothing: it can be another API. A spend
limit can be set in the Console while the Admin API still refuses it, and a webhook
created in the Console belongs to a workspace, not to the organization.

**How to apply**
- The 404 for organization webhooks comes from the create. It isn't a missing
  not-found check in the provider.
- The examples of these kinds are marked for manual intervention. A bump that changes
  one of them is untestable for the factory.
- Answer an issue with the missing access, and where to ask for it.
