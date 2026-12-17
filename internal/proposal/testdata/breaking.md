### Description of your changes

Updates the Terraform provider.

Upstream releases: [v0.2.0](https://github.com/o/terraform-provider-x/releases/tag/v0.2.0), [v0.3.0](https://github.com/o/terraform-provider-x/releases/tag/v0.3.0). New kinds: `Gadget.shop`.

### Breaking changes

Set `size` as an object.

<details>
<summary>Every breaking change of a CRD, in both scopes</summary>

- `Widget.shop`
  - `size`: type changed from string to object (spec, status)

</details>

### For a maintainer to decide

- Keep the old name?

### How has this code been tested

The unit tests pass.

The factory starts uptest for these examples with the comments below:

- `examples/widget.yaml`
- `examples/other.yaml`
- `examples/widget-large.yaml`

Not tested end to end:

- `Gadget.shop`: there's no example for it
