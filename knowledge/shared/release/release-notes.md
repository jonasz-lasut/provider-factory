---
description: What the release command computes for the notes, which parts are written by hand, and the rules for that text
tags: [task/release]
verified: 2026-12-17
---

`templates/release-notes.md.tmpl` sets the layout, and a provider can replace it with
its own `release-notes.md.tmpl`. The command computes the breaking changes, new
resources and fields, dependency and security updates, and the list of pull requests.
`factory release notes <provider>` prints the result.

The rest is a JSON file with Markdown values. Leave a key out if there's nothing to
say. Nightlies have none of them.

| Key | Content |
| --- | --- |
| `summary` | Two or three sentences after "is a minor release on top of": what's new and who has to act |
| `upgradeNotes` | One `### ` heading per affected kind, named `Kind.group` |
| `features` | New behaviour that isn't a new resource or field |
| `bugFixes` | One bullet per fix: the kind, what was wrong for the user, and the links |
| `knownLimitations` | Kinds that haven't passed end-to-end tests, and known upstream defects |

**Upgrade notes.** Say what upstream changed, what **is removed from the CRD** and what
replaces it, and what happens to existing objects. Put the action in a quote with the
verb in bold. Name compositions that read a removed status field. Add an entry for a
behaviour change without a CRD change as well: the computed list can't show it. Look
for those in the upstream changelog of every release in the range.

Rules:
- A patch covers the step from the previous release of the same line. A nightly and
  the minor release after it cover everything since the last minor release: the notes
  of `v0.3.0-nightly.5` describe the whole way from `v0.2.0`.
- Don't repeat the migration of an older minor, and don't add an upgrade path from an
  older major version.
- Don't repeat what the command computes.
- Changes only for Go importers get their own entry that says so.
- State what was tested. Never turn an untested kind into a tested one.
