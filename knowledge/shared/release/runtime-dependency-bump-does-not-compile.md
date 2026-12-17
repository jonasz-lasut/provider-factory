---
description: When a bump of crossplane-runtime or controller-runtime breaks generated code, the fix belongs in upjet's templates, not in the provider
tags: [task/renovate, task/triage]
verified: 2026-12-17
---

Generated controllers call controller-runtime and crossplane-runtime directly. If
their signatures change, every generated file fails to compile, for example with
`not enough arguments in call to ctrl.NewWebhookManagedBy`.

- Don't edit the generated files: the next `make generate` undoes it.
- Look for an upjet version whose templates match. Until there is one, the bump
  waits, with the missing upjet change named in the pull request.
- Bump upjet, crossplane-runtime and the Kubernetes modules together, at the versions
  that upjet's own `go.mod` uses.
- Deprecated helpers in hand-written `register.go` files show up as lint errors after
  such a bump, and those are fixed in the provider.
