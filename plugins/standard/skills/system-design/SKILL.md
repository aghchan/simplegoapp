---
name: system-design
description: Use after the what and why are agreed, before any code for a change bigger than a simple bug fix; also to revise an approved design, or to write the design a bypassed emergency change owes.
---

## Files
- Rules: `${CLAUDE_PLUGIN_ROOT}/rules.md`, for when a design is required and what a simple bug fix is.
- Template: `${CLAUDE_PLUGIN_ROOT}/skills/system-design/template.md`.
- Checklist: `${CLAUDE_PLUGIN_ROOT}/skills/system-design/precheck.md`.
- Contract: `${CLAUDE_PLUGIN_ROOT}/skills/system-design/lenses/_challenge.md`.
- Lens of role id `<id>`: `${CLAUDE_PLUGIN_ROOT}/skills/system-design/lenses/<id>.md`.
- Each heading of the template but "Design review" belongs to the one lens whose `Owns:` line names it.

## Size and panel
- Size: short for a chore, a dependency bump, a docs-only change or another small change; full for anything else.
- Full panel: every lens except `magic-carpet` and `bluebird`, which join only when the design adds or changes a screen.
- Short panel: `granite-chief`, each lens whose section is not "None", and `magic-carpet` and `bluebird` when the design adds or changes a screen.
- A lens's section: `corduroy` "Fit with existing features", `summit-six` "Scaling", `gold-coast` "Infrastructure and dependencies", `kt-22` "Security", `mainline` "How we'll know it works".
- Every panel: `builder`.
- Add any lens the owner names, and update the `Panel:` line.
- No Agent tool: tell the owner the panel cannot run; never play a lens yourself.

## Draft
- Fill in the template from the agreed what and why, reading the code each section touches.
- In a full design, write each element the design adds or changes in the template's element shape; in every design, write each **(designer's call)** as its decision line and follow its writing rules.
- Save it as `docs/superpowers/specs/YYYY-MM-DD-<topic>-design.md`.
- Leave no `>` line from the template, the size rules included.
- Under "Design review", write only `Panel: <prefixes>. Why: <reason>`, `<prefixes>` being each panel lens's challenge-id prefix, comma-separated.
- Set Status to `in review`; the draft is revision 1.
- Run the pre-check before the first sweep.

## Sweep
- Dispatch one Agent tool subagent per panel lens, all in one message, in parallel: `granite-chief` and `kt-22` on Opus, every other lens on Sonnet.
- Prompt each: `Sweep. Revision: <N>. Round: <n>. Lens: <lens path>. Contract: <contract path>. Design: <design path>. Changed: <headings>. Next id: <PREFIX>-<n>. Return only the JSON object.`
- `Round`: the number this sweep or re-check takes in the record.
- `Changed`: the headings changed since that lens last read the design; `all` on a design's first sweep and on every closing sweep; on a revision's first sweep, the headings the revision changes against the approved design.
- `Next id`: the lens's prefix and one more than that prefix's highest number in the review record, or 1 when it has none.
- Dispatch a lens again when its return is not one JSON object in the contract, or its `role` or `revision` differs from the dispatch.
- A return that lacks only `testNotes` is read with it empty.

## Answer
- Answer every `blocking` challenge. Never close one yourself: only its lens or an owner ruling closes it.
- A point two lenses raised: answer it once, and end the second id's line the same way as the first.
- Answer each `note` in one line: revise, or close it `noted: <reason>`. Notes never hold quorum.
- At a closing sweep, close each note `noted: <reason>`; a revision made then owes another closing sweep.
- Answer each `testNotes` line: add the test to "How we'll know it works", or decline it with a reason.
- A `blocking` `unspecified`: never guess. Make it an owner question with your proposed answer and its reason.
- An `unspecified` `note`: settle it as a **(designer's call)** in "Decisions", or close it `noted: <reason>`.
- `flaw` or `defend`: revise the design, or reply with evidence from the design or the repo, citing file:line.
- A `blocking` challenge its lens keeps open after two answers: make it an owner question.
- Count rounds since the record's last `Quorum:` line, or since the first sweep when there is none; closing sweeps count. From the 12th such round on, before answering each round, put its open `blocking` challenges to the owner in one batch.

## Owner questions
- Ask all owner questions in one message, most important first.
- Each gives the challenge id, its `detail` (the lens's question and options), the specialist, why the design does not settle it, and your proposed answer.
- Two lenses asking the same question, or opposite changes to the same text: one owner question naming both ids.
- Wait for the rulings before the re-check.
- Write each ruling into "Decisions" marked **(owner)**; it closes every id it answers.

## Pre-check
- Dispatch one Agent tool subagent on Sonnet.
- Prompt it: `Pre-check. Checklist: <checklist path>. Template: <template path>. Design: <design path>. Changed: <headings>. Return only the JSON array.`
- `Changed`: the headings your answers, the owner's rulings and earlier fixes touched since the last dispatch; `all` before a first design's first sweep; before a revision's first sweep, the headings the revision changes against the approved design.
- Fix each finding, or leave it when the design already answers it.
- Dispatch it again once when its return is not one JSON array; after a second such return, run the round without it.
- It closes no challenge.

## Re-check
- Before each re-check, in order: write the round into the record, answer it, write the owner's rulings, run the pre-check and fix its findings, apply the revision rule, then dispatch.
- Add 1 to the revision when your answers, the owner's rulings or the pre-check's fixes changed any section but "Design review".
- Dispatch, all in one message, in parallel and on Sweep's models, each panel lens with a `blocking` challenge, still open or answered this round, that no owner ruling closed.
- Prompt each: `Re-check. Revision: <N>. Round: <n>. Lens: <lens path>. Contract: <contract path>. Design: <design path>. Changed: <headings>. Challenges: <JSON>. Next id: <PREFIX>-<n>. Return only the JSON object.`
- `<JSON>`: that lens's own `blocking` challenges from the round, each with an added `"authorReply"`, the author's reply: `revised <heading>`, your reply with its evidence, or `owner: <ruling>`.
- Read each return: a challenge left out by its own lens is closed, one kept open carries the lens's `reply`, and a new id is a new challenge.

## Quorum
- With no `blocking` challenge open, run a closing sweep: re-check every panel lens with `Changed: all` and `Challenges: []`.
- Quorum: every panel lens returns `clear` on the same revision in that closing sweep.
- Short of quorum, answer the round and re-check again.
- Never end the loop on your own; take what you cannot settle to the owner.

## Record
- Write "Design review" in the template's format as the loop goes.
- Before each answer, write the round just returned into the record.
- Each sweep, re-check and closing sweep is the next round.
- Under `Round <n>:`, first write `Pre-check: <found> found, <fixed> fixed`, or `Pre-check: skipped`, for the pre-check that ran before that round.
- Under `Round <n>:`, add `- <id> <title>` for each new challenge the round returned.
- When a challenge closes, end its line with how: `: revised <heading>`, `: defended: <reason>`, `: owner: <ruling>`, `: noted: <reason>`, or `: withdrawn` when its lens dropped it with no revision, reply or ruling aimed at it.
- Under the round, write each answered test note as `Test note: <text>: added <test id>` or `Test note: <text>: declined: <reason>`.
- At quorum, end the record with `Quorum: <prefixes> clear on revision <N>`.
- Name a revised section by its heading; keep `§<n>` for "Delivery" parts.

## Sign-off
- At quorum, hand the owner the design and every **(designer's call)** in "Decisions" to check.
- A change the owner asks for at sign-off: write it into "Decisions" as **(owner)**, revise, and re-check to a new quorum.
- On approval, set Status to `approved YYYY-MM-DD`, commit the design file alone, and open a PR whose only file is the design.
- Start code only after the design PR merges.

## Revisions
- Change an approved design only through this loop, on a branch, starting with a sweep.
- Run the pre-check before the revision's first sweep.
- Set Status to `in review` while the revision is in the loop; on the owner's approval, set it to `approved YYYY-MM-DD` again.
- Number the changed design one more than the revision its last `Quorum:` names, and count up from there.
- Re-derive the panel and update the one `Panel:` line; never add a second.
- Keep the record: add the new rounds after its last `Quorum:`, numbered on from its last round, and end with a new `Quorum:`.
- Land the revision in its own design PR, approved and merged before any code that depends on it.

## After a bypass
- A change the owner bypassed owes a short design of the change as built, through this loop.
- Its design PR's description says `For: #<n>`, the bypassed PR's number.
- Put that line in the description when the PR is opened; a line added later counts only after a push.
