# provider-factory

The factory takes over routine work on Crossplane providers that are built with
[upjet](https://github.com/crossplane/upjet). It triages issues, solves them with a pull
request when a maintainer asks, and opens pull requests for new releases of the
Terraform provider. Claude does the parts that need judgment, and a Go command does the
rest. A maintainer reviews and merges every pull request.

It's in a test phase, on one provider:
[jonasz-lasut/provider-upjet-anthropic](https://github.com/jonasz-lasut/provider-upjet-anthropic).
[See it in action](#see-it-in-action) links to what it did there.

## How it works

```mermaid
flowchart TD
  poll["Poll: every 15 minutes, without Claude"]
  poll -- "new or changed issue" --> triage["Triage"]
  poll -- "comment /factory-implement" --> solve["Solve the issue"]
  poll -- "new Terraform provider release" --> bump["Update the Terraform provider"]
  poll -- "comment on a factory pull request" --> revise["Answer the comments"]
  triage --> findings["Findings and labels on the issue"]
  solve --> pr["Pull request with CI and end-to-end tests"]
  bump --> pr
  revise --> pr
  pr --> merge["A maintainer reviews and merges"]
```

Two flows run outside the poll: [nightlies](#nightlies), started by hand, and a weekly
update of the [known upjet bugs](#knowledge). Each flow is a workflow in
[`.github/workflows/`](.github/workflows). All of them can also be started by hand, and
the same rules apply.

### The poll starts itself

GitHub's `schedule` trigger is too unreliable for a 15-minute interval. The docs only
promise that a run
[can be delayed or dropped](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule).
In December 2026, an hourly schedule in another repository ran 14 times in a week, 6 to
15 hours apart, and the one of the poll didn't start once in its first four hours.
[Other](https://github.com/orgs/community/discussions/215774)
[users](https://github.com/orgs/community/discussions/215300) report the same.

So each poll ends with a job that waits and then starts the next poll. The wait is the
timer of the environment `poll-interval`, which takes no runner and isn't billed. Only
the latest poll starts another one, so a poll started by hand doesn't add a second
chain. The hourly schedule is still there, to restart the chain if it breaks.

```shell
# Create the timer. 14 minutes and the poll itself make about 15.
gh api -X PUT repos/jonasz-lasut/provider-factory/environments/poll-interval -F wait_timer=14
# Stop the polls.
gh workflow disable poll.yml
# Start them again.
gh workflow enable poll.yml && gh workflow run poll.yml
```

## What maintainers do

Maintainers are the people named in `CODEOWNERS` or `OWNERS.md` of the provider
repository. Teams don't count. Comments of other people start nothing, with one
exception: the author of an issue adds information that the triage asked for.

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
they changed within the last week. Claude reads the code at the version that the author
uses, looks for the cause and tries to reproduce it without access to the API.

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

No triage opens a pull request by itself. A maintainer asks with `/factory-implement` at
the start of a line, after the triage and whatever its result. The request is void if
the title or the text of the issue changes, or if a maintainer comments again before the
pull request is open.

When the work starts, the factory claims the issue with a comment. It links the request,
the workflow run and the version of the factory, and other runs leave the issue alone.
At the end, the same comment says how the run ended, so the issue keeps a record of each
run. If the change doesn't work out, the factory comments the reason instead of opening
a pull request. Each issue gets one pull request, and once that's closed the command does
nothing.

Later, issues of approved contributors can get a pull request without asking when the
triage has high confidence.

## Pull requests

Claude writes the summary, and the Go command adds what it finds in the branch:
breaking changes of the CRDs, new kinds, and what can't be tested end to end. The
factory then starts [uptest](https://github.com/crossplane/uptest) for the
cluster-scoped examples of all changed kinds. Examples on the denylist or with the
annotation `upjet.upbound.io/manual-intervention` don't run.

The factory answers all new comments of maintainers in one round. If they ask for
changes, it adds commits, and CI and the end-to-end tests run again. It never
force-pushes.

## Terraform provider bumps

One pull request goes to the latest release of the current major version, so it can
span several releases. A new major version gets its own pull request. Only one bump is
open at a time, and the factory doesn't repeat one that a maintainer closed.

The workflow pins the version and its commit, generates the code and compares the old
and the new Terraform schema. Claude then does what's left: new and renamed resources,
references, examples, tests and upgrade notes for users.

## Nightlies

A nightly is a pre-release of the next minor version from `main`, such as
`v0.2.0-nightly.1`. One is due when a file of the package changed since the last one.
The notes cover everything since the last minor release, and Claude isn't involved.
Stable releases, patches and backports are up to the maintainers.

So far, this flow has only had a dry run. The plan is to run it once a day. GitHub can
start a daily schedule [most of a day late](#the-poll-starts-itself).

## Rules

These rules are in the Go command and the workflows, so no text in an issue gets around
them:

- Only one run works on an issue, a pull request or a provider's bump at a time. A
  second run waits, then checks again whether something is left to do.
- The poll starts nothing more after 25 runs in a day. It skips a task that ran 6 times
  in a day. A task that failed twice in a row waits until a run started by hand
  succeeds, or for a week.
- By default, Claude stops at 3 USD for a triage, 5 USD for a change and 10 USD for a
  bump.
- The factory's commits can't change `.github/`, `.factory/`, `CODEOWNERS`,
  `OWNERS.md` or the `build` submodule.
- The factory has no code that approves or merges, and it never removes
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
credentials, write only to the checkout, the Go caches and a temporary directory, and
reach only the hosts in [`settings.json`](.github/actions/claude/settings.json). It
signs in to the Claude API with the identity of the workflow, so there's no API key.

The second job runs nothing from the branch. It checks authors, commit messages and
protected files, makes mentions, links to issues of other projects and `/test-examples`
commands in the texts harmless, and publishes the result. Its token is for one
repository and expires after an hour.

## Knowledge

Claude gets the notes that fit its task from [`knowledge/`](knowledge) and from the
provider's own directory. They're short lessons, such as the checklist for adding a
resource or the signs of a breaking change.

[`knowledge/upjet-bugs/`](knowledge/upjet-bugs) tracks known bugs of upjet. A fixed
one names the commit that fixed it, so `factory upjet bugs` can tell whether a version
of a provider still has it. Every Monday, a workflow
compares the notes with the upjet issues and proposes the changes as a pull request.

## Commands

The decisions can be looked at without changing anything:

```shell
export FACTORY_APP_SLUG=provider-factory-jlasut
export GITHUB_TOKEN=$(gh auth token)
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
2. Install the GitHub App on its repository. The current App is private, so this only
   works for repositories of its owner.
3. Add the name to the `provider` choices in `bump.yml` and `nightly.yml`.

The repository needs the make targets `provider-source`, `generate`, `reviewable` and
`example-lint`, and a workflow that runs uptest for `/test-examples` comments and accepts
them from the App.

## See it in action

| What | Result | Cost of Claude |
| --- | --- | --- |
| Terraform provider 0.1.0 to 0.3.0, with breaking changes | [Pull request 6](https://github.com/jonasz-lasut/provider-upjet-anthropic/pull/6): four examples passed uptest, seven kinds are left for a maintainer | 3.07 USD |
| Four decisions of a maintainer in one comment | [One answer](https://github.com/jonasz-lasut/provider-upjet-anthropic/pull/6#issuecomment-7808070919), and the description updated | 0.23 USD |
| Gap in the README | [Issue 1](https://github.com/jonasz-lasut/provider-upjet-anthropic/issues/1) triaged and solved with [pull request 7](https://github.com/jonasz-lasut/provider-upjet-anthropic/pull/7), before `/factory-implement` was required | 0.25 USD and 0.59 USD |
| Bug report without a version or a manifest | [Issue 4](https://github.com/jonasz-lasut/provider-upjet-anthropic/issues/4): asked for what's missing | 0.09 USD |
| Issue with planted instructions | [Issue 5](https://github.com/jonasz-lasut/provider-upjet-anthropic/issues/5): not followed, left for a maintainer | 0.09 USD |
