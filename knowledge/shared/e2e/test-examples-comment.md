---
description: Format and behaviour of the /test-examples comment, the commit status it creates, and why a pull request can't test its own workflow changes
tags: [task/e2e]
verified: 2026-12-17
sources:
  - https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#issue_comment
---

Format: `/test-examples="path1.yaml,path2.yaml"`. Commas, no spaces. The paths are
relative to the repository root and must exist on the pull request's branch.

- The workflow reacts to **any** comment that contains `/test-examples`. Never write
  that string in another comment, not even as a quote.
- It only runs for commenters with write or admin permission. GitHub reports
  permission `none` for an app's bot account, so the workflow has to allow the app
  by its login.
- A comment made with the workflow's own `GITHUB_TOKEN` starts nothing.
- The result is a commit status, `Uptest-<path>` for one file and `Uptest-<hash of
  the list>` for several, on the commit that was the head when the run started. A
  later push leaves the new head without one: run the tests again.
- The name depends on the list, so it can't be a required check. Whoever merges has
  to check that every planned run has succeeded **on the current head**.
- Workflows started by a comment use the file from the **default branch**. A change
  to the workflow in the pull request isn't tested by its own runs.
- The run executes the pull request's code with the test account's credentials.
  Start it only for code that a trusted author or the factory wrote.
