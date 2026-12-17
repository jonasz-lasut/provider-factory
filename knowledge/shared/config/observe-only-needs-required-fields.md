---
description: An observe-only managed resource has to set every field that Terraform requires. An error about a missing one isn't a bug, even though the CRD accepts the object without it
tags: [task/triage]
verified: 2026-12-17
---

Fields that Terraform requires are expected on every managed resource, also with
`managementPolicies: ["Observe"]`. A read that fails because one is missing is
intended behaviour, whether or not the field is part of the ID.

The CRD is more relaxed: its validation asks for these fields only when the policies
include Create, Update or `*`. That's a side effect of the generator, not a promise.

**How to apply:** answer the issue with the fields to set and label it
`is:triaged`. Don't open a pull request, don't relax the check and don't ask for a
CRD change.
