---
description: A changed field type in a served CRD version makes objects stored by the previous release undecodable, so the kind's controller can't list any of its objects until all are converted
tags: [task/bump, task/release]
verified: 2026-12-17
sources:
  - https://github.com/crossplane-contrib/provider-upjet-aws/issues/1873
---

Terraform migrates old state with its state upgraders. Upjet never calls them: it
decodes the stored object straight into the new Go types. After a type change in the
same API version, one stored object in the old shape is enough for
`json: cannot unmarshal string into Go struct field ...`, and the list call behind
the controller's cache fails for the whole kind.

**Fields in `status.atProvider` count.** An object whose manifest never set the
field still has it in `status` when the API fills it in.

**How to apply**
- Treat every type change of a generated resource as breaking, `status` included.
- Alpha API versions change in place: no new version, no conversion webhook. Say so
  in the pull request and leave the decision to a maintainer.
- Put the way out into the upgrade notes: pause the affected objects, upgrade the
  provider, patch `spec` and `status.atProvider` to the new shape, remove the pause.
  The provider can't patch the status itself, because it can't read the object.
- If the repository has recorded manifests for diff tests, the ones of an affected
  kind stop decoding. Convert them to the new shape. A failure there confirms that
  stored objects break.
