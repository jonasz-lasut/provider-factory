---
description: Who has to approve the triage of an issue before the factory opens a pull request, how, and what makes an approval void
tags: [task/triage]
verified: 2026-12-17
---

`factory issue next <provider> <number>` decides. Don't open a pull request when it
says anything but `implement`.

| Opened by | Confidence | What happens |
| --- | --- | --- |
| Maintainer | High | Pull request |
| Anyone else | High | Triage comment, then wait for the approval |
| Anyone | Low | Triage comment and `needs:maintainer-intervention`, no pull request |

**The approval** is the label `factory:approved`, added by a person from `CODEOWNERS`
or `OWNERS.md`. The same label from somebody else doesn't count.

- It has to be newer than the triage comment.
- It's void when the title or the text of the issue changes. The factory triages
  again, and a maintainer approves again.
- A comment of a maintainer without the label leads to a new triage that takes the
  comment into account. With the label, it's guidance for the pull request.
- An issue gets one pull request. If a maintainer closes it, the factory doesn't open
  another one.

**The triage comment** starts with the marker that the command looks for. It ends with
what the pull request would change, so that a maintainer knows what the approval is
for.
