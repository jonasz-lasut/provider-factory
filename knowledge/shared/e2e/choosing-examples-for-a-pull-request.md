---
description: How to turn the changed CRDs of a pull request into /test-examples runs that cover every testable change and don't conflict with each other
tags: [task/e2e, task/bump]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/uptest
---

**Select**
1. List the changed cluster-scoped CRDs and drop those that differ only in
   descriptions.
2. Take the example whose **first** document has that kind and group. File names can
   mislead.
3. Drop every file in which **any** manifest has
   `upjet.upbound.io/manual-intervention`. uptest skips only the annotated manifest
   and tests the rest, which looks like a pass for something that wasn't tested. If
   all manifests are annotated, the run fails.
4. Drop examples whose credentials the repository doesn't have.
5. Drop an example whose resources another chosen file contains with the same spec.

Run the namespaced variant as well when the change touches scope-specific code.

**Group.** All files of one comment are applied together in one cluster, as one
test. Two files must not define the same object. Compare, for every document:
- kind, namespace and `metadata.name`, Secrets included;
- kind and `crossplane.io/external-name`;
- kind and a literal `spec.forProvider.name`: two objects can have different
  Kubernetes names and still collide in the API.

Files that share an object go into separate runs. Runs at the same time share the
test account, so the same comparison applies across them.

Put a new or doubtful example in a run of its own: one resource that can't be
created blocks the whole group until the timeout.

**Report** which changed kinds weren't tested, and why. If that list contains a kind
with a functional change, label the pull request `needs:maintainer-intervention`.
