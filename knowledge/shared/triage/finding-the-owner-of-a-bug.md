---
description: Steps that tell whether a reported problem belongs to the provider's configuration, to upjet, to the Terraform provider, to the API or to the manifest
tags: [task/triage]
verified: 2026-12-17
---

Work from the outside in, and write down the evidence for each step.

1. **The manifest.** Does it validate against the CRD of the reported version? Do the
   upstream docs forbid the combination? Upjet doesn't run those checks.
2. **The API.** Does the error text come from the API? "Not enabled", or 404 for a
   whole path, is about the account. The same request without the provider, where
   that's possible, settles it.
3. **The Terraform provider.** Read `resource.go` at the **pinned** version: what
   does it send, and how does it treat a 404? Is it fixed in a newer release?
4. **Upjet.** Typical signs: update loops, missing references, a wrong external name,
   a secret that isn't sent, lost private state.
5. **The provider's `config/`.** What's left, and what the factory can fix.

| Owner | What the factory does |
| --- | --- |
| Manifest | Answers with the corrected field |
| API or account | Explains the access that's missing |
| Terraform provider, fixed in a newer release | Links the bump |
| Terraform provider, not fixed | Labels for a maintainer, with a draft of the upstream issue |
| Upjet | Workaround in `config/` if there's a clean one, otherwise a maintainer |
| Provider configuration | Opens a pull request |

Say what was checked and what wasn't. "I couldn't reproduce it" is a valid result,
"this is fixed" without a test isn't.
