---
description: What the example selection covers on its own, when to name a resource yourself, and how the denylist keeps costly examples out of the automatic tests
tags: [task/e2e, task/bump, task/triage]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/uptest
---

The factory starts the end-to-end tests of its own pull requests.
`factory examples select <provider> <base> <head>` prints the comments to post.

**What it does**
- A kind is tested when its CRD, its reconciler settings or one of its examples
  changed. All cluster-scoped examples of the kind run.
- Files that define the same object go into separate runs, because uptest applies all
  files of a run together.
- An example doesn't run if any of its manifests has
  `upjet.upbound.io/manual-intervention`, or if the denylist names it.

**What it can't see:** a change of hand-written Go, such as a client or an external
name. Name the affected kinds with `--resource=Kind.group`.

**The denylist** is `.factory/test-examples-denylist.yaml` in the provider
repository. It's for examples that work but mustn't start on their own: costly
resources such as databases or Kafka clusters, and credentials that the test
repository doesn't have.

```yaml
examples:
- path: examples/cluster/msk/
  reason: A Kafka cluster costs too much to create for every pull request.
```

A path is a glob, and a trailing slash covers a directory. The version on the main
branch counts, so a pull request can't lift its own ban. A maintainer can still start
a denied example with a comment.

If a changed kind isn't tested, label the pull request
`needs:maintainer-intervention` and list the kind with the reason. The other examples
still run.
