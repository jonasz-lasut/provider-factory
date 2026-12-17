---
description: Reference keys are plain dotted snake_case Terraform paths. A key with [*] is dropped without an error and no Ref or Selector field is generated
tags: [task/config]
verified: 2026-12-17
---

`r.References["pools.id"]` is right, also when `pools` is a list.
`r.References["pools[*].id"]` is ignored: no error, no `idRef`, no `idSelector`.

**How to check:** look for `crossplane:generate:reference` above the field in the
generated types, and for `<field>Ref` in the CRD.

The default extractor resolves to the external name of the target. That's right when
the argument takes the same ID. Set an extractor only when it takes something else,
such as a name or an ARN.
