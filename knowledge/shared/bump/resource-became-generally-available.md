---
description: When upstream adds a generally available twin of a beta resource, switch the existing kind to the new Terraform name and keep its group, kind and external name
tags: [task/bump]
verified: 2026-12-17
---

Generate one resource per API object. When a resource exists as beta and as
generally available, generate the latter and list the beta twin as left out on
purpose. A beta resource without such a twin is generated.

When the twin appears in a later release:
1. Replace the Terraform name in every table of `config/`: external names, groups,
   references, write-only secrets. A leftover old name is often not an error.
2. Keep group and kind. Users then keep their objects, because the external name is
   the ID of the same API object.
3. Compare the two schemas in the same release. Arguments that only the beta
   resource had disappear from the CRD, which is breaking for manifests that set
   them.
4. Plan an object in the old shape with the repository's diff tests and check that
   nothing would be updated or replaced.

Terraform users need a `moved` block for this. Upjet doesn't, because it keeps no
Terraform address.
