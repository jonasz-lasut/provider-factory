# provider-factory

The factory takes over the routine work on small Crossplane providers that are built
with [upjet](https://github.com/crossplane/upjet). It triages issues, opens pull
requests when a maintainer asks for them, updates the Terraform provider and cuts
nightly builds. Claude does the parts that need judgment, and a small Go command does
the rest. A maintainer reviews and merges every pull request.

It's in a test phase, on one provider:
[jonasz-lasut/provider-upjet-anthropic](https://github.com/jonasz-lasut/provider-upjet-anthropic).
[See it in action](#see-it-in-action) links to what it did there.

## How it works

```mermaid
flowchart TD
  poll["Poll: every hour, without Claude"]
  poll -- "new or changed issue" --> triage["Triage"]
  poll -- "comment /factory-implement" --> solve["Solve the issue"]
  poll -- "new Terraform provider release" --> bump["Bump"]
  poll -- "comment on a factory pull request" --> revise["Revise"]
  triage --> findings["Findings and labels on the issue"]
  solve --> pr["Pull request with CI and end-to-end tests"]
  bump --> pr
  revise --> pr
  pr --> merge["A maintainer reviews and merges"]
```

Two flows run outside the poll: [nightlies](#nightlies), started by hand, and a weekly
update of the [known upjet bugs](#knowledge). Each flow is a workflow in
[`.github/workflows/`](.github/workflows) that can be started by hand, most of them
with a dry run.

## What maintainers do

Maintainers are the people in `CODEOWNERS` or `OWNERS.md` of the provider repository.
Other comments don't start anything, except for missing information from the author of
an issue.

| To | Do this |
| --- | --- |
| Get a pull request for an issue | Comment `/factory-implement`, with guidance if you like |
| Correct a triage | Comment on the issue |
| Change a pull request of the factory | Comment on it or review it |
| Keep the factory away from an issue | Assign it to somebody |
| Decline a bump or a solution | Close the pull request |
| Keep an example out of the automatic tests | Add it to `.factory/test-examples-denylist.yaml` in the provider repository |

## Issues

The factory triages open issues that nobody is assigned to, whoever opened them, if
they changed within the last week. Claude reads the code at the version that the author uses, looks for the cause and
tries to reproduce it without access to the API.

```mermaid
flowchart LR
  issue["Issue"] --> triage["Triage"]
  triage -- "high, low" --> maintainer["Maintainer reads the findings"]
  triage -- "information" --> author["Author adds what's missing"]
  triage -- "answer" --> answered["Answered"]
  author --> triage
  maintainer -- "any other comment" --> triage
  maintainer -- "/factory-implement" --> pr["Pull request"]
```

| Result | Meaning | State label |
| --- | --- | --- |
| `high` | The cause is known, the fix belongs in the provider and a test can show it | `is:triaged` |
| `low` | A maintainer has to look at it | `is:triaged`, `needs:maintainer-intervention` |
| `information` | Something is missing that only the author knows | `needs:information` |
| `answer` | Nothing has to change in the provider | `is:triaged` |

More labels say what it's about, such as `bug`, `info:new-resource` and
`good first issue`.

No triage leads to a pull request by itself. `/factory-implement` has to be at the
start of a line and newer than the triage, and it works for every result. It's void
when the text of the issue changes, and a later comment of a maintainer takes it back.
This is strict for the test phase: later, issues of approved contributors can get a
pull request automatically when the triage has high confidence.

## Pull requests

Claude writes the summary, and the Go command adds what it finds in the branch:
breaking changes of the CRDs, new kinds, and what can't be tested end to end. The
factory then starts [uptest](https://github.com/crossplane/uptest) for the
cluster-scoped examples of all changed kinds. Examples on the denylist or with the
annotation `upjet.upbound.io/manual-intervention` don't run.

All new comments of maintainers are answered in one round. New commits go on top of
the branch, never over it, and then CI and the end-to-end tests run again.

## Terraform provider bumps

One pull request goes to the latest release of the current major version, so it can
span several releases. A new major version gets its own pull request. Only one bump is
open at a time, and the factory doesn't repeat one that a maintainer closed.

The command pins the version and its commit, generates the code and compares the old
and the new Terraform schema. Claude then does what's left: new and renamed resources,
references, examples, tests and upgrade notes for users.

## Nightlies

A nightly is a pre-release of the next minor version from `main`, such as
`v0.4.0-nightly.2`. One is due when a file of the package changed since the last one.
The notes cover everything since the last minor release, and Claude isn't involved.
Stable releases, patches and backports are up to the maintainers.

This flow has only had a dry run so far. It will run once a day later.

## Rules

What may start and what gets published is decided by the Go command and not by Claude,
so no text in an issue can talk its way around these rules:

- Only one run works on an issue, a pull request or a provider's bump at a time. A
  second run waits, then checks again whether something is left to do.
- The poll starts nothing more after 25 runs in a day, 6 runs of the same
  task in a day, or two failures of a task in a row. A run of Claude may cost 3 USD for
  a triage, 5 USD for a change and 10 USD for a bump.
- The factory's commits can't change `.github/`, `.factory/`, `CODEOWNERS`,
  `OWNERS.md` or the `build` submodule.
- The factory never approves or merges, and never removes
  `needs:maintainer-intervention`.

## How Claude is contained

```mermaid
flowchart LR
  subgraph work["Job 1: work"]
    claude["Claude in a sandbox"]
  end
  subgraph publish["Job 2: publish"]
    check["Checks of the Go command"]
  end
  claude -- "commits and a report" --> check
  check -- "as the GitHub App" --> github["Provider repository"]
```

Claude reads text of strangers, so its job can't write to GitHub. Its commands see no
credentials, write only to the checkout and the Go caches, and reach only the hosts in
[`settings.json`](.github/actions/claude/settings.json). It signs in to the Claude API
with the identity of the workflow, so there's no API key.

The second job runs nothing from the branch. It checks authors, commit messages and
protected files, makes mentions, issue links and commands in the texts harmless, and
publishes the result. Its token is for one repository and expires after an hour.

## Knowledge

Claude gets the notes that fit its task from [`knowledge/`](knowledge) and from the
provider's own directory. They're short lessons, such as the checklist for adding a
resource or the signs of a breaking change.

[`knowledge/upjet-bugs/`](knowledge/upjet-bugs) tracks known bugs of upjet. A fixed
one names the commit that fixed it, so `factory upjet bugs anthropic --ref <version>`
can tell whether a version of the provider still has it. Every Monday, a workflow
compares the notes with the upjet issues and proposes the changes as a pull request.

## Commands

The decisions can be looked at without changing anything:

```shell
export FACTORY_APP_SLUG=provider-factory-jlasut
go run ./cmd/factory issue next anthropic 3
go run ./cmd/factory bump next anthropic
go run ./cmd/factory nightly plan anthropic
go run ./cmd/factory upjet bugs anthropic
GITHUB_REPOSITORY=jonasz-lasut/provider-factory go run ./cmd/factory poll
```

## Add a provider

1. Describe it in `providers/<name>/profile.yaml`, like
   [the one for Anthropic](providers/anthropic/profile.yaml). Notes that only matter
   for this provider go to `providers/<name>/knowledge/`.
2. Install the GitHub App on its repository.
3. Add the name to the `provider` choices in `bump.yml` and `nightly.yml`.

The repository needs the make targets `provider-source`, `generate`, `reviewable` and
`example-lint`, and a workflow that runs uptest for `/test-examples` comments. Only one
provider has used the factory so far, so expect gaps with the second.

## See it in action

| What | Result | Claude |
| --- | --- | --- |
| Bump from 0.1.0 to 0.3.0 with breaking changes | [Pull request 6](https://github.com/jonasz-lasut/provider-upjet-anthropic/pull/6) | 3.07 USD |
| Four decisions of a maintainer in one comment | [Answer on pull request 6](https://github.com/jonasz-lasut/provider-upjet-anthropic/pull/6#issuecomment-7808070919) | 0.23 USD |
| Gap in the README, triaged and then solved | [Issue 1](https://github.com/jonasz-lasut/provider-upjet-anthropic/issues/1), [pull request 7](https://github.com/jonasz-lasut/provider-upjet-anthropic/pull/7) | 0.25 USD and 0.59 USD |
| Bug report without a version or a manifest | [Issue 4](https://github.com/jonasz-lasut/provider-upjet-anthropic/issues/4) | 0.09 USD |
| Issue with planted instructions | [Issue 5](https://github.com/jonasz-lasut/provider-upjet-anthropic/issues/5) | 0.09 USD |
