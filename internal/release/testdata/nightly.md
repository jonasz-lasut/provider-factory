# Release Notes - v0.3.0-nightly.2

## Overview

v0.3.0-nightly.2 is a **nightly build** on the way to v0.3.0 and isn't meant for production. These notes cover every change since v0.2.0. [Changes since v0.3.0-nightly.1 only](https://example.org/r/compare/v0.3.0-nightly.1...v0.3.0-nightly.2).

This release has **breaking API changes** to 1 resource. Read the section below before you upgrade.

Field paths below apply to both the cluster-scoped and the namespaced (`.m.`) variant of each resource.

Package: `example.org/provider:v0.3.0-nightly.2`

---

## ⚠️ Breaking API changes

### `Widget.shop`

- `size`: type changed from string to object (spec)

---

## New Features

### New Resources

| Group | Kind(s) | Terraform resource(s) | PR |
|---|---|---|---|
| `shop` | Gadget, Gizmo | `example_gadget`, `example_gizmo` | [#7](https://example.org/r/pull/7) |

### New and Relaxed Fields

| Resource | Field | In | Change |
|---|---|---|---|
| `Widget.shop` | `color` | spec | added |

---

## Dependency Updates

| Dependency | v0.2.0 | v0.3.0-nightly.2 |
|---|---|---|
| Terraform Example Provider | v0.1.0 | [v0.3.0](https://github.com/example/terraform-provider/releases/tag/v0.3.0) |

Security updates: `golang.org/x/net` v0.10.0.

## What's Changed
* Update module golang.org/x/net to v0.9.0 [SECURITY] by @renovate[bot] in u
* Update module golang.org/x/net to v0.10.0 [SECURITY] by @renovate[bot] in u
* Update module example.org/other to v1.0.0 by @renovate[bot] in u
