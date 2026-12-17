---
description: "Rules for examples of the Anthropic provider that the CRD schema doesn't tell: deletion protection, names that stay reserved, JSON strings, federation rules"
tags: [task/e2e, task/config]
verified: 2026-12-17
---

- `deletionProtection: false` on every kind that has the field. Upstream defaults it
  to `true`, and the delete step then fails.
- Names of service accounts, federation issuers and federation rules stay reserved
  after archiving. Use `${Rand.RFC1123Subdomain}`.
- `inputSchema` of a custom tool and inline JWKS `keys` are JSON documents in a
  string.
- A `FederationRule` needs a workspace or `appliesToAllWorkspaces: true` when it's
  created. A `FederationRuleWorkspace` adds another workspace, not the first one.
- An example that needs an existing user takes the ID from the data source,
  `${data.anthropic_user_id}`.
- The `admin-federation` configuration works only in a Kind cluster created with the
  repository's signing key. A 401 in all federation examples at once points to that
  key, not to the change under test.
