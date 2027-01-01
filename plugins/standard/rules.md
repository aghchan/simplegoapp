These rules take precedence over any superpowers skill where they differ.
Anything more than a simple bug fix needs an approved design before code.
A simple bug fix makes the code do what it already promised, by a test, a doc, a spec or an API contract. It changes no API contract, no database schema, no config keys, no dependencies and no infrastructure.
When unsure whether a change is a simple bug fix, ask the owner before deciding.
Use the skill `standard:system-design` to write the design.
Run its builder lens in place of `superpowers:brainstorming`'s builder check.
In `superpowers:brainstorming`, once the what and why are agreed, write the design with `standard:system-design` instead of its design doc.
Invoke `superpowers:writing-plans` only after the design PR merges.
Never skip the design on your own.
When the owner says a change is an emergency, build it without a design and say the PR needs the owner's bypass on the Base to Base dashboard and then owes a short design.
Write a bypassed change's design with `standard:system-design`; its PR description says `For: #<n>`, the bypassed PR's number.
Open a code PR with a `Design: <path>` line in its description, or `Design: <path> §<n>` for one part of a design. Add a line per design when the PR delivers parts of several.
Before opening a code PR, run `/code-review high` on its branch, and fix or answer each Important finding.
Put `Review: /code-review high, <n> Important, <m> Nit` in the description, zeros included, or `Review: not run: <reason>` when it cannot run.
Answer each unfixed Important beneath that line by file:line and kind only, never quoting a secret, token or personal data value.
A real Important of the access-control, secret, personal-data or caller-input kind is fixed before the PR opens; one the code disproves is answered only with the file:line that disproves it.
Add a plan file only to a code PR with exactly one `Design:` line and a change outside `docs/superpowers/plans/`, never to a design PR: one `.md` file of at most 1 MiB directly under `docs/superpowers/plans/`, the `superpowers:writing-plans` plan for that line.
Keep writing-plans' header in it: line 1 `# <name> Implementation Plan`, and its first `**Spec:**` line before the first `## ` heading; trailing spaces and tabs on either line are ignored.
Start that line ``**Spec:** `<path>` §<n>`` for `Design: <path> §<n>`, or ``**Spec:** `<path>` `` for `Design: <path>`, then nothing, or a space (U+0020) and text that, past its spaces, does not start with `§`.
Never edit, rename or delete a plan file already on main; write a new plan.
Put no secrets, tokens or personal data in a plan, and no step outside its `Design:` part.
Before merging a PR that adds or changes a file under `docs/superpowers/plans/`, read each such file against these lines, do not merge on a breach, and post what you checked as a PR comment.
Open a simple bug fix's PR with a `Fixes: <path>` line naming the test, doc, spec or contract whose promise it restores.
Never edit a design file in a code PR.
