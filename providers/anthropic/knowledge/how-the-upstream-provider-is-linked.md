---
description: The Anthropic Terraform provider keeps its constructor in an internal package, so its source is extracted at a pinned commit and wrapped. What to check in the wrapper on a bump
tags: [task/bump, task/config]
verified: 2026-12-17
sources:
  - https://github.com/anthropics/terraform-provider-anthropic
---

`make provider-source` clones the pinned tag into the gitignored `xpprovider/`, fails
if the tag doesn't point at `TERRAFORM_PROVIDER_SHA`, and adds a package that exports
the constructor. `go.mod` replaces the module with that directory. Nothing compiles
before this has run.

`internal/upstream` changes two things for upjet:
- A read of the placeholder identifier is answered with "not found" without a call.
  The API answers a malformed ID with 400, and upstream treats only 404 as gone.
- The provider is configured once per distinct configuration. Upstream asks the API
  for the organization in `Configure`, and upjet calls that on every reconcile.

**On a bump**
- The wrapper embeds the upstream resource, which hides optional interfaces unless
  they're forwarded. A test compares the method sets. Forward a new one.
- Get the commit of a tag with `git ls-remote --tags` from the upstream repository. An
  annotated tag has a second line ending in `^{}`: that's the commit.
- Every resource uses terraform-plugin-framework. If upstream adds one that doesn't,
  it belongs in the other external-name map.
