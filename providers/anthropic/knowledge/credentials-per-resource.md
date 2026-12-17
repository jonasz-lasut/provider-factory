---
description: Which kind of Anthropic credential each API family needs, and where to look it up when a resource is new
tags: [task/bump, task/triage, task/e2e]
verified: 2026-12-17
sources:
  - https://platform.claude.com/docs/en/cli-sdks-libraries/sdks/terraform/behavior#credentials-for-each-resource
---

| API | Credential | Test configuration |
| --- | --- | --- |
| Managed Agents, except tunnels | Workspace API key | `default` |
| Workspaces, members, external keys, compliance settings | Admin API key | `admin` |
| Service accounts, federation, telemetry destinations, tunnels | Workload identity federation profile with `org:admin` | `admin-federation` |
| RBAC, Claude Tag, per-user spend limits | Enterprise Admin API key | `enterprise-admin` |

The table in the README is the reference. For a new resource, read "Credentials for
each resource" in the platform docs, not the Terraform provider's own docs: those
have been behind a change of the API before. Since 2026-12-09, API keys can only view
telemetry destinations.

A configuration needs exactly one credential. With none, upstream would fall back to
`ANTHROPIC_*` variables of the process, so the client code refuses that.

**401 or 403 in an issue:** compare the kind with this table first. The wrong kind of
key is the usual reason.
