---
description: When the factory opens a pull request for an issue - only after a maintainer asks with /factory-implement - and what makes that request void
tags: [task/triage]
verified: 2026-12-17
---

`factory issue next <provider> <number>` decides. Don't open a pull request when it
says anything but `implement`.

Every issue is triaged, and no triage leads to a pull request by itself, whoever
opened the issue and however sure the triage is.

**The request** is a comment with `/factory-implement` at the start of a line, from a
person in `CODEOWNERS` or `OWNERS.md`. From somebody else it doesn't count. Labels
never count, because others can add them.

- It has to be newer than the triage comment.
- It's void when the title or the text of the issue changes. The factory triages
  again, and a maintainer asks again.
- The last comment of a maintainer counts. Any other comment after the request takes it
  back, and leads to a new triage that takes the comment into account.
- It works for every result of a triage. With low confidence, the maintainer took the
  look that the triage asked for.
- The rest of the comment, and earlier ones of maintainers, are guidance for the pull
  request.
- An issue gets one pull request. If a maintainer closes it, the factory doesn't open
  another one.

**The claim** is a comment of the factory at the start of the work. It names the run, the
commit of the factory and the request. While it says that the factory is working, other
runs leave the issue alone, at most for three hours. The end of the run goes into the
same comment, whether it opened a pull request, gave up or failed.

**Only for the test phase.** Asking every time is more manual work on purpose. The plan
for later is a list of approved contributors: for their issues, the factory starts the
pull request by itself when the triage has high confidence. Nothing of that exists yet.

**The triage comment** starts with the marker that the command looks for. With high
confidence it ends with what the pull request would change, so that a maintainer knows
what the request is for.
