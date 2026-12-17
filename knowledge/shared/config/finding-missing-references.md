---
description: Which arguments of a resource need a reference to another kind, where generated references come from, and which extractor returns the right value
tags: [task/bump, task/triage, task/config, task/review]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

An argument needs a reference when it takes the ID, name or ARN of an object that this
provider also generates. Without one, users have to copy the value by hand.

**Find them**
- `factory resource audit` lists fields that end in an ID or ARN and have no `Ref`.
- Read the docs of the remaining arguments too. A `name`, a `parent` or a `members`
  list can refer to another object as well.
- Nested arguments count the same as top-level ones.

**A hint isn't a missing reference** when no generated kind has that ID: users, files,
accounts, or objects of another system.

**Generated references** come from the upstream docs example: an interpolation such as
`${example_vpc.main.id}` becomes a reference to that kind. So:
- check that the kind is the right one, not only the one the example happened to use;
- remove a wrong one with `delete(r.References, "<path>")`;
- a docs example without interpolations generates none. Set them by hand.

**The extractor:** the default returns the external name of the target. Set one when the
argument takes something else, such as an ARN, a name, or an ID in another format than
the external name. With the wrong one the API refuses the value, or the field changes
back and forth between two spellings.

**One field, one kind.** A field that accepts several kinds can't have a reference to
each of them. Leave it without one, and say so in a comment.
