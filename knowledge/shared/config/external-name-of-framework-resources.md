---
description: Choosing the external name of a terraform-plugin-framework resource, and why the read before the create decides it
tags: [task/config, task/triage]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

Before it creates anything, upjet reads the resource. With the framework client that
read always goes out, also when there's no ID yet. What the upstream `Read` does with
an empty or made-up ID decides whether the create ever runs:

| Upstream answer to the first read | Result | Configuration |
| --- | --- | --- |
| Removes the resource from state | Works | Computed identifier |
| 404 as an error diagnostic | `observe failed` forever | `IsNotFoundDiagnosticFn` for that message |
| 400 "malformed ID" | `observe failed` forever | Answer the placeholder before the call, or `IsNotFoundDiagnosticFn` |
| Empty ID reaches the list endpoint, 200 | Looks like it exists, never created | Set the identifier argument to a placeholder |
| Can't parse the ID | `observe failed` forever | Build the ID from arguments with `TemplatedStringAsIdentifier` |

More rules:
- `GetIDFn` runs only if the schema has an `id` attribute. For other resources an
  override of it is dead code.
- `GetExternalNameFn` always runs, and the default needs `id` in the state. Override
  it when the identity is in another attribute.
- Listing a framework resource in the SDK map generates fine and panics at startup.

`IsNotFoundDiagnosticFn` is only asked after a read. It doesn't help with a 404 from
a create. Never match permission errors with it.
