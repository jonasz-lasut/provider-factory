# Release Notes - v0.3.0

## Overview

v0.3.0 is a **minor release** on top of v0.2.0.

It adds two kinds.

This release has **breaking API changes** to 1 resource. Read the section below before you upgrade.

Field paths below apply to both the cluster-scoped and the namespaced (`.m.`) variant of each resource.

Package: `example.org/provider:v0.3.0`

---

## ⚠️ Breaking API changes

### `Widget.shop`

- `size`: type changed from string to object (spec)

---

## ⚠️ Upgrade notes

### `Widget.shop`: change `size`

Steps.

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

| Dependency | v0.2.0 | v0.3.0 |
|---|---|---|
| Terraform Example Provider | v0.1.0 | [v0.3.0](https://github.com/example/terraform-provider/releases/tag/v0.3.0) |

Security updates: `golang.org/x/net` v0.10.0.

---

## Known Limitations

- `Gizmo` wasn't tested.

## What's Changed
* Update module golang.org/x/net to v0.9.0 [SECURITY] by @renovate[bot] in u
* Update module golang.org/x/net to v0.10.0 [SECURITY] by @renovate[bot] in u
* Update module example.org/other to v1.0.0 by @renovate[bot] in u
