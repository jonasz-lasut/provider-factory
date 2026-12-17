---
description: Upjet ignores provider configuration keys that the Terraform provider's schema doesn't have, so a renamed upstream argument silently configures the provider without it
tags: [task/config, task/bump]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

Upjet converts the configuration map with unknown attributes ignored. When upstream
renames a provider argument, nothing fails: the provider starts without the value and
may fall back to an environment variable or a default endpoint.

**How to apply:** keep a test that builds the configuration and checks every key
against the real provider schema. On a bump, compare the provider block of the schema
as well as the resources.
