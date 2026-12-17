---
description: A new Terraform release has a resource the provider doesn't generate yet. How to add it in the bump, what it needs to be complete, and when to leave it out
tags: [task/bump, task/triage]
verified: 2026-12-17
---

Add a new upstream resource in the pull request of the bump, in a commit of its own.

It needs:
- an entry in the external-name map of the right plugin library, and a group and kind
  for **every** resource, never derived from a `beta` prefix;
- references for arguments that hold the ID of another generated resource;
- one example per scope, linted with `make example-lint`;
- a row in the README and the resource count, where the README has them.

Check in the upstream source:
- **Create with two API calls.** See the note about creates that fail half way.
- **Private state** that a later read or delete depends on.
- **An API that has to be switched on** for the organization. The example then gets
  `upjet.upbound.io/manual-intervention` on every manifest in the file.

A resource that can't be tested end to end is untestable for the factory: label the
pull request `needs:maintainer-intervention` and say what access is missing. Leave a
resource out when it can't work under upjet, and write the reason next to the
external-name map.
