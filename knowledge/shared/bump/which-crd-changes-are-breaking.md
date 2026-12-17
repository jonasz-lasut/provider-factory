---
description: Classifies CRD differences into breaking and not breaking, because crddiff also reports changes that no user notices, such as required to optional
tags: [task/bump, task/review]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/uptest
---

`crddiff` reports every deleted or changed OpenAPI property. Its exit code alone
isn't a verdict: a parameter that goes from required to optional is reported too,
and breaks nobody.

| Change | Breaking |
| --- | --- |
| Field removed from `spec` or `status` | Yes |
| Field type changed, object and array swapped | Yes |
| Field became required | Yes |
| Enum value removed, pattern or limit tightened | Yes |
| Plain field replaced by `<field>SecretRef` | Yes |
| Kind, group or served version removed or renamed | Yes |
| Field became optional | No |
| Field, kind or enum value added | No |
| Description changed | No |

Upjet doesn't put Terraform's required arguments in the OpenAPI `required` list. It
writes a validation rule on `spec` with the message `spec.forProvider.<field> is a
required parameter`. Compare those rules, or a field that became required is missed.

A changed default or a value that upstream stops accepting leaves the CRD as it is.
Look for both in the upstream changelog.

**How to apply:** a breaking change gets the label `needs:maintainer-intervention`
and isn't merged by the factory, also when every check is green. The pull request
names each affected kind, the field, and whether it's in `spec`, `status` or both.
