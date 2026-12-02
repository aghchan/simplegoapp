# Feature request form — Design

- Size: short
- Status: approved 2026-11-30
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

A new skill in the standard, `standard:feature-request`, with a one-screen
request form whose every line carries a default taken from the owner's
past rulings. When the owner asks for a change that needs a design,
Claude fills in the
form from the request before brainstorming. It treats a blank line as its
default, and asks only what the request leaves out or contradicts. The
design loop then records the form's lines and closes challenges they
settle. It is for the owner, who files requests, and for Claude, which
designs from them.

## Why

**Problem.** The connector design closed 47 challenges by owner ruling,
36 distinct rulings, over 7 rounds
(docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:1292-1413).
The web sign-in design, in review and not yet in a repo, has 72 owner
closes, 64 distinct, over its first 4 rounds. Of the connector design's
36, 13 were the same few decisions, which the form now answers (see
Success): who may use a feature, load and bursts, money and caps, where
data goes, failure behaviour, compatibility, and live testing (owner).
The rest were specific to each design and stay in review.

**Why now.** thetraveler's design is next. Settling the recurring
decisions once, in its request, avoids asking them again there.

**Success.**
- **The PR** is judged by R1-R3 and both `claude plugin validate --strict`
  runs.
- **After merge, as evidence and not a gate.**
  - A form-settled close is recorded `: owner: form: <label>` (Goal 3).
  - **The count:** distinct owner rulings, by ruling text, whose question
    one of the form's 21 lines answers, leaving out endings with `form:`.
    A design-specific ruling under a form group does not count. The
    count also takes each `owner: form:` close the owner rejects at
    sign-off and each (form default) line the owner changes there, since
    the record keeps neither; the design PR's description lists them with
    the count.
  - **The target:** zero in thetraveler's design, the first to use the
    form. Its design PR's description reports the count.
  - **The baseline**, counted the same way from the connector design's
    record: 13 of its 36 distinct rulings. They are GOAL-1, GOAL-17 and
    QLT-11 (Break existing apps); GOAL-2 with SEC-3, and BLD-10 with FUN-26
    (Anonymous access); GOAL-3 (Live third-party checks); GOAL-4 with
    INF-3 (New paid services); INF-4 (Who can use it, Cap); SEC-1 (Who can
    use it, Shared between users); SEC-6 and SEC-9 (Secrets); QLT-10
    (Where it lives); SEC-13 (Logs). The other 23 are design-specific, as
    BLD-6's fetch spacing, FUN-23's wait and BLD-16's empty password are.
    Neither sign-off case exists without the form, so the baseline stays
    13.

## Goals, non-goals, anti-goals

- Goals:
  1. The form holds the owner-ruled lines as shown, each with a default.
     Done: R1.
  2. The intake and design rules are present and pinned: a blank line
     takes its default with no question. Claude asks, in one message, only
     for missing header lines and conflicts (a default that cannot hold
     beside the owner's words or another line). The
     design records every filled line and each default it relies on.
     Done: R2, R3.
  3. An `unspecified` challenge a request-form line settles closes as an
     owner ruling, recorded `: owner: form: <label>`. Done: R3.
- Non-goals: changing the lenses' criteria; a form per app; rewriting past
  designs; running intake for revisions, bypass designs, chores or
  dependency bumps; delivering the plugin, which is account sync's job
  (plugins/CLAUDE.md:12); a standing check that every plugin PR raises the
  version, which is its own design.
- Anti-goals, each guarded by a pinned rule (R1-R3):
  - a default overriding what the owner wrote
  - asking the owner something the form answers, at intake or in
    brainstorming
  - the form growing into a second design template
  - a secret's value copied into a design

## Fit with existing features

| Thing | Change |
|---|---|
| New `skills/feature-request/SKILL.md` | The intake skill (lines below): Scope and Intake. |
| New `skills/feature-request/request.md` | The form (text below). |
| `rules.md` | One line, before the brainstorming hand-over at rules.md:7: "Before brainstorming a change that needs a design, use `standard:feature-request`." The hook injects rules.md at session start, so the trigger is in context before brainstorming asks anything. |
| `skills/system-design/SKILL.md` | Draft gains the form's rules. Revisions gains one line. Answer's `unspecified` line gains a clause. Owner questions gains one line. Sign-off's hand-over line is replaced (all below). The description is unchanged: the design still starts once the what and why are agreed. |
| `standard_test.go` | `TestRequestForm` (R1). `TestSkillReferences` runs its frontmatter, path and `want` checks over a table of both skills; its prompt and panel checks stay system-design's (R2). `TestRulesStateTheStandard` gains rules.md's line (R3). |
| `.claude-plugin/plugin.json` | 0.1.0 to 0.2.0. |
| `doc.go`, `plugins/CLAUDE.md` | The coverage lines (doc.go:1-2, plugins/CLAUDE.md:13) name the new skill and form. A line makes `request.md` a fill-in document like `template.md`: exempt from the house style of plugins/CLAUDE.md:8, and capped at 50 lines by R1. plugin.json's and marketplace.json's descriptions ("system design before code") stay, since the standard's purpose is unchanged. A line gives the rule for adding a form line (below). plugins/CLAUDE.md:12 (the bump rule) and :17 (job `plugin`) are unchanged, since neither changes. |
| `docs/BEST_PRACTICES.md` §9 | "A change that needs a design starts from `standard:feature-request`'s form, except a chore, a dependency bump, a revision and a bypass design; the design follows." |

`template.md`, the lenses, `_challenge.md` and the Base to Base patrol
files are unchanged:
- **The mark.** A relied-on default is marked `**(owner)** (form default)`.
  It still holds the literal **(owner)**, so builder.md:12 and
  template.md:66 accept it.
- **The ending.** A form-settled close ends `: owner: form: <label>`. That
  is still `: owner: <ruling>` (SKILL.md:51, :64), which the patrol
  accepts (.basetobase/patrol/granite-chief.md:28).

**The form** (`request.md`):

```
# Feature request

What: <one line>
For whom: <who, how many>
Done when: <what you will see or do>

## Decisions (blank = default)

Scope
- Where it lives: [framework if reusable, else the app]
- Out of scope: [none]
- Research newer alternatives first: [yes]

People and access
- Who can use it: [signed-in users; open sign-up]
- Sign-in: [Google through WorkOS]
- Anonymous access: [none]
- Shared between users: [no]

Load
- Users / uses a day / burst: [10 / 20 / 5 a minute for 2 minutes]
- Over the limit: [a clear error; no job queue]

Money
- New paid services: [free tier first; ask first]
- AI: [OpenRouter only; a free model to start, its data settings off]
- Cap: [$0.25 per AI run; the key's credit limit each month]

Data
- To third parties: [AI providers only with no-retention settings, except a free model's start; sign-in at WorkOS, search and keyless APIs under their own terms]
- Logs: [no personal data, no secrets]
- Secrets: [the host's environment; the owner holds them]

Failure
- What the user sees: [a clear message and a retry]
- Repeated requests: [take effect at most once]
- Exposure you accept: [none beyond the stated limits]

Compatibility
- Break existing apps: [no]
- Consumers to bump: [each repo that consumes the framework; none for an app-only feature]

Testing
- Live third-party checks: [by hand before a release; never in CI]
```

**The new skill** (`skills/feature-request/SKILL.md`), in the house style:

```
---
name: feature-request
description: Use when the owner asks for a change that needs a design, before brainstorming, to fill in the request form and ask only what it leaves open.
---

## Files
- Form: `${CLAUDE_PLUGIN_ROOT}/skills/feature-request/request.md`.

## Scope
- Use it for a change's first design only.
- A revision, a bypass design, a chore and a dependency bump skip the form.

## Intake
- If `request.md` cannot be read, tell the owner, fill no line from memory, and go on to brainstorming with no form.
- Fill each line the owner's request answers, in the owner's words.
- The owner's words include the repo's CLAUDE.md: fill a line it answers plainly from it, citing file:line.
- Anything the owner wrote beats a default.
- A default conflicts when it cannot hold beside the owner's words or another line; quote both side by side.
- A blank line with no conflict takes its default, with no question.
- Ask the owner, in one message, only for What, For whom and Done when if the request leaves one out, and for each conflict, each with a proposal.
- Never copy a secret's value; write where it lives.
- Update any line, filled or defaulted, when the owner's later answer changes it; it is then filled from the owner's words.
- Post the filled form, header lines and all of the form's lines with each default marked, in the same message as the questions, or alone when nothing is asked; post it again whole after any update.
- Keep the filled form in the conversation; then use `superpowers:brainstorming`, and do not ask about lines the form settled.
```

**`system-design` SKILL.md changes.**
- **Draft** gains (the marks are what builder.md:12 and template.md:66
  accept):
  - "Write form lines only from a filled form still whole in the
    conversation: the last form Intake posted, verbatim, with its header
    lines, every line and every default mark. With none, write no form
    line."
  - "From a filled request form, write What and For whom into "What we're
    building", and Done when into "Why"."
  - "Write every filled line into "Decisions" as `<label>: <value>`, with
    the label as `request.md` writes it and the owner's words as the
    value, marked **(owner)**."
  - "Write every other line into "Decisions" as `<label>: <default>`,
    marked **(owner)** (form default)."

  So a design that started from a whole form records every form line, and
  nothing is ever missing for Answer to add. A lost or partial form leaves
  Decisions with no form lines: Answer's clause stays closed and the
  form's questions come back in review, the safe side.
- **Revisions** gains: "A revision keeps the form lines its design
  recorded."
- **Answer.** SKILL.md:36's `unspecified` line ends ", unless a
  request-form line settles it in a design whose Decisions hold form
  lines". Directly after it, two lines:
  - "An `unspecified` challenge a form line in Decisions settles: reply
    `owner: form: <label>`, with the label as that line writes it."
  - "An owner ruling on a (form default) line replaces it in place as
    `<label>: <ruling>`, marked **(owner)**."

  Only lines already in Decisions settle a challenge, in a first design
  and a revision alike, so `system-design` never reads `request.md`. A
  bypass design, a chore, or a design written after an unreadable or lost
  form holds no form lines, so the clause never applies to it. A
  `defend` or `flaw` on a defaulted line is answered on its merits, as
  SKILL.md:37 says. An `unspecified` that only a **(designer's call)**
  settles is still an owner question.
- **Owner questions** gains two lines:
  - "An owner question on a (form default) line also asks whether the
    form's default changes, should the answer differ from it." It is part
    of the same one message (SKILL.md:41).
  - "On a yes, in the same session, open a PR to aghchan/simplegoapp
    changing that default, following plugins/CLAUDE.md's "Adding a form
    line"; add the repo to the session if it is absent."

  The file list lives once, in plugins/CLAUDE.md, which the repo makes
  readable once it is added; the shipped skill only points at it.
- **Sign-off.** SKILL.md:69 becomes "At quorum, hand the owner the design,
  every **(designer's call)** and (form default) in "Decisions", and each
  `owner: form:` close with its challenge's question and the quoted line,
  to check." A form close the owner rejects goes through the revise and
  re-check of SKILL.md:70.

**Adding a form line** (plugins/CLAUDE.md, a bold lead-in bullet
`**Adding a form line**` with these sub-bullets; R3 checks the file holds
that exact name, so the skill's pointer cannot dangle):
- A line joins the form only for a decision the owner ruled in two designs
  or stated as a standing rule.
- A changed default is one PR: the line in
  `plugins/standard/skills/feature-request/request.md`, its row in
  `plugins/standard/standard_test.go`, and a raised version in
  `plugins/standard/.claude-plugin/plugin.json`, with
  `Fixes: plugins/CLAUDE.md`.
- The form holds the owner's current defaults: the one source of
  account-wide defaults for new requests. A design's Decisions are that
  design's history.
- A repo's CLAUDE.md beats a form default in that repo (Intake), so no
  repo copies the form.

## API contract

None: the change is to the standard's documents and tests, with no
endpoint.

## Data model and migrations

None: nothing is stored.

## Scaling

None: the form is read once when a feature starts. The hook injects only
rules.md's one new line.

## Infrastructure and dependencies

None: no service, library, config key, secret or CI change. The plugin's
version moves to 0.2.0.

## Security

None: the form holds decisions, not data. The intake rule says a secret's
value is never copied into a design, and R2 pins that rule.

## Failure and rollback

- **A clear or compaction before Draft** can drop the filled form. Draft
  then writes no form lines (R3 pins the rule), so no default stands in
  for a line the owner filled, and the form's questions come back in
  review. A form posted whole (Intake) survives in the transcript.
- **An unreadable form**: Intake says so and fills nothing from memory
  (R2 pins it).
- **A missed version bump** in this release fails R1, which reads
  `plugin.json`. R1 checks only this release: the bump on a later default
  change is a hand step listed in plugins/CLAUDE.md's "Adding a form
  line", and no test checks it.
- **A bad release:**
  1. Revert `skills/feature-request/`, `rules.md`, the system-design lines,
     `standard_test.go`, `doc.go`, `plugins/CLAUDE.md` and BEST_PRACTICES
     §9.
  2. Set `plugin.json` one patch above main's version at the time of the
     revert, since account sync pulls only new versions
     (plugins/CLAUDE.md:12). This is a hand step: the revert removes R1, so
     no test checks it.
  3. Run `go test ./plugins/... -count=1` and both validate commands.

## How we'll know it works

- **R1.** `TestRequestForm` reads `request.md`:
  - exactly one `## ` heading, `## Decisions (blank = default)`
  - none of `template.md`'s headings
  - at most 50 lines
  - the three header lines `What:`, `For whom:` and `Done when:`, in order
  - the eight group labels in order: Scope, People and access, Load, Money,
    Data, Failure, Compatibility, Testing
  - the 21 owner-ruled lines in order, each compared whole, label and
    default, against a table in the test, so a changed default fails
    until its row changes too
  - the 21 labels distinct, since `owner: form: <label>` names a line by
    its label
  - `plugin.json`'s version above 0.1.0, compared part by part as
    numbers: 0.1.0 is the last version without the form, and account sync
    pulls only new versions
- **R2.** `TestSkillReferences` runs over a table of both skills. For
  `feature-request` the table holds:
  - its name, and the description prefix "Use when the owner asks for a
    change that needs a design, before brainstorming"
  - its resolved form path
  - its pinned phrases, one per Intake and Scope line: "fill no line from
    memory", "Post the filled form", "post it again whole after any update",
    "Fill each line the owner's request answers", "Update any line, filled
    or defaulted", "include the repo's CLAUDE.md", "beats a
    default", "cannot hold beside the owner's words or another line",
    "quote both side by side", "with no conflict takes its default, with
    no question", "in one message, only for What, For whom and Done when",
    "for each conflict", "Never copy a secret's value", "Use it for a
    change's first design only", "skip the form" and "do not ask about
    lines the form settled"
- **R3.** The pinned new lines:
  - `TestSkillReferences`'s `system-design` row pins one phrase per new
    line: Draft's "Write form lines only from a filled form still whole
    in the conversation", "the last form Intake posted, verbatim", "With
    none, write no form line", "write What and For whom into", "as
    `<label>: <value>`", "the owner's words as the value, marked
    **(owner)**" and "Write every other line into "Decisions" as
    `<label>: <default>`, marked **(owner)** (form default)"; Revisions'
    "A revision keeps the form lines its design recorded"; Answer's ",
    unless a request-form line settles it in a design whose Decisions hold
    form lines", "An `unspecified` challenge a form line in Decisions
    settles: reply `owner: form: <label>`" and "replaces it in place as
    `<label>: <ruling>`"; Owner questions' "also asks whether the form's
    default changes" and "following plugins/CLAUDE.md's "Adding a form
    line""; Sign-off's "each `owner: form:` close with its challenge's
    question and the quoted line".
  - `TestRulesStateTheStandard` also reads `plugins/CLAUDE.md` and checks it
    holds the exact name `**Adding a form line**`, so the skill's pointer
    cannot dangle.
  - Sign-off's old text is checked to be absent.
  - `TestRulesStateTheStandard` pins rules.md's new line, before the
    brainstorming hand-over line.

**Test notes for the plan** (owner's triage rule, 2026-11-29):
- R3: pin "with none, write no form line" with the rest of Draft's first
  line; R2: pin "with each default marked" in Intake's post line.
- R1: the Failure row is "Repeated requests: [take effect at most once]",
  and no "Repeats:" line remains.
- A check that BEST_PRACTICES §9's new line names a chore, a dependency
  bump, a revision and a bypass design.
- R3 pins, beyond those listed: Sign-off's "and (form default) in
  "Decisions""; Answer's "with the label as that line writes it"; Answer's
  replace-in-place line through "marked **(owner)**". R2 pins Intake's "it
  is then filled from the owner's words", and asserts SKILL.md holds no
  digit count of form lines.
- R3: the `**Adding a form line**` bullet names request.md, standard_test.go,
  plugin.json and `Fixes: plugins/CLAUDE.md`; rules.md's new line comes
  before the brainstorming hand-over line, and rules.md stays at or under
  40 lines.
- R1: headings compare as whole lines; a label is the text before a line's
  first ": "; the form has exactly 21 labelled lines, group labels not
  counted, and a 22nd line or a 51st line fails until its row and cap
  change.
- TestSkillReferences: system-design's Files hold no request.md path, and
  feature-request's path resolves.
- Hand check after merge: a session whose filled form was compacted before
  Draft writes no form lines, and review asks the form's questions again.
- **`claude plugin validate --strict`** on the marketplace and the plugin.
- **Evidence:**
  - the test and CI output
  - after merge, a new session that lists `standard:feature-request` and
    starts with rules.md's new line, quoted before thetraveler's intake
  - thetraveler's count (see "Why")

## Approaches

| Option | Pros | Cons |
|---|---|---|
| **A separate intake skill triggered before brainstorming, with the design rules in `system-design` (picked)** | Intake rules load when the request arrives; each design rule lives in the skill that runs that step. | Two skills to keep in step. |
| All of it in `feature-request` | One place to read. | Its Draft and revision rules would load before brainstorming and be absent when `system-design` runs those steps. |
| Intake inside `system-design` | One skill. | It loads after brainstorming has asked its questions, which is too late. |
| Intake rules in `rules.md` | Always in context. | About ten lines in a capped file, and no plugin-root path reaches the form. |
| A new `(owner default)` mark | Easy to read. | builder.md:12 and template.md:66 know only **(owner)** and **(designer's call)**, so every default would draw a challenge. |
| A checklist without defaults | Nothing is assumed. | The owner answers every line for every request, which is what this removes. |
| Keep raising them in review | No change. | The many rounds and interruptions of designs 1 and 2. |
| Also add a standing CI version check, on every plugin PR and on main (revisions 2-3) | Catches every missed bump, not only this one. | Scope the Why does not name. It needs its own rules for rebase merges, concurrent PRs, Go files and the rollback, which took two rounds and stayed open. It belongs in its own design. |

## Delivery

- §1 One PR:
  - `skills/feature-request/` (SKILL.md and request.md)
  - `rules.md` and the system-design lines
  - `standard_test.go`, `doc.go`, `plugins/CLAUDE.md` and BEST_PRACTICES
    §9
  - `plugin.json` 0.2.0

  After it merges, the builder runs `git fetch --tags`, tags the merge one
  patch above origin's highest `vX.Y.Z` tag, and bumps recruiter to that
  tag, following recruiter's upstream rule, as evidence and not a gate.
  The plugin's 0.2.0 is a separate number.

## Decisions

- The form's lines and defaults, as shown **(owner)**.
- A blank line means its default **(owner)**.
- Only open lines are asked, in one message **(owner)**.
- Intake is its own skill, triggered by a rules.md line before
  brainstorming; Draft, Revisions, Answer, Owner questions and Sign-off
  rules live in `system-design` **(designer's call)**.
- A blank line is never asked; asked are the missing header lines and
  conflicts, a default that cannot hold beside the owner's words or
  another line, quoted side by side **(designer's call)**.
- New features start on a free model with its data settings off, which
  the no-retention default excepts **(owner)**.
- The repo's CLAUDE.md counts as the owner's words, so a line it answers
  plainly beats a default, cited by file:line; no repo copies the form
  **(designer's call)**.
- From a whole form, Draft writes every form line into Decisions: filled
  lines **(owner)**, the rest **(owner)** (form default); sign-off shows
  the defaults and every `owner: form:` close **(designer's call)**.
- An owner ruling on a (form default) line replaces it in place
  **(designer's call)**.
- A form-settled `unspecified` challenge closes `owner: form: <label>`,
  only in a design whose Decisions hold form lines; Answer's clause names
  request-form lines only, so a designer's call never stands in for the
  owner **(designer's call)**.
- Form lines in Decisions are written `<label>: <value>` with request.md's
  label **(designer's call)**.
- Intake posts the filled form whole, in the one message or alone
  **(designer's call)**.
- `request.md` is exempt from plugins/CLAUDE.md:8's house style, like
  `template.md`; plugin.json's and marketplace.json's descriptions stay;
  the version moves 0.1.0 to 0.2.0, a minor bump for a new skill
  **(designer's call)**.
- The default-change steps live once, in plugins/CLAUDE.md; the shipped
  skill points at them **(designer's call)**.
- 'Repeated requests' means a repeat takes effect at most once; retry
  counts stay each design's **(owner)**.
- Only `unspecified` closes by the form; `defend` and `flaw` are answered on
  their merits **(designer's call)**.
- The form runs for every first design except a chore, a dependency bump,
  a revision and a bypass design **(owner)**.
- 'To third parties' states the full rule: AI providers only with
  no-retention settings, except a free model's start; sign-in at WorkOS,
  search and keyless APIs under their own terms **(owner)**.
- 'Consumers to bump' names the rule, not a repo, and 'Over the limit'
  rules out a job queue, not a wait for a place **(owner)**.
- An unreadable form is said to the owner, and no line is filled from
  memory **(designer's call)**.
- A later answer updates any line, filled or defaulted, and the form is
  posted again whole; Draft writes it as last posted **(designer's call)**.
- Only a form line already in Decisions settles an `unspecified`, in a
  first design and a revision alike, so `system-design` never reads
  `request.md` **(designer's call)**.
- From round 3, a missing test case for a stated behaviour goes to the
  plan's test notes **(owner)**.
- A filled form lost before Draft leaves Draft writing no form lines, so
  the form's questions return in review **(designer's call)**.
- The post-merge tag is one patch above origin's highest tag, set by the
  builder **(designer's call)**.
- The filled form lives in the conversation until Draft writes it into
  Decisions **(designer's call)**.
- A line joins the form only after two designs' rulings or a standing rule;
  the form is the one source of defaults **(designer's call)**.
- The form is capped at 50 lines **(designer's call)**.
- No standing version check: R1 checks this release's bump, and a check
  on every plugin PR is its own design **(designer's call)**.
- An owner's yes to a changed default lands in `request.md` in the same
  session, as a simple bug fix of plugins/CLAUDE.md's promise
  **(designer's call)**.
- Success counts only rulings a form line answers, plus the form closes
  and defaults the owner corrects at sign-off; the baseline is 13
  **(designer's call)**.
- R1 compares each form line whole, so a default change edits the form
  and its test row **(designer's call)**.
- After merge, a patch tag and a recruiter bump **(designer's call)**.

## Left to the builder

- Test function names.
- The wording of the new plugins/CLAUDE.md and BEST_PRACTICES lines.

## Design review

Panel: GOAL, BLD, QLT, FUN. Why: short design, a docs change to the standard; Scaling, Infrastructure and Security are None.

Round 1:
- GOAL-1 Goal 3 asks about blank lines, which Goal 2 says the form already answers: revised Goals, non-goals, anti-goals
- GOAL-2 Intake sits in SKILL.md, which loads after brainstorming has asked its questions: revised Fit with existing features
- GOAL-3 Success line cannot be checked against the PR or measure the questions: revised Why
- GOAL-4 Goal 1's measure R1 fails on the form as drawn and passes on a form missing decisions: revised How we'll know it works
- GOAL-5 A default can override the owner's 'For whom', and the (owner) mark hides it at sign-off: revised Fit with existing features
- GOAL-6 'owner (request form)' is no record ending the patrol accepts: revised Fit with existing features
- GOAL-7 Goal 1 has no bound, and rule 4 copies the form into every design: revised Fit with existing features
- BLD-1 R1 says every line under Decisions ends with [default], but group labels do not: revised How we'll know it works
- BLD-2 R2 and R3 must check rule lines whose wording is left to the builder: revised How we'll know it works
- BLD-3 A form-closed challenge has no record ending; 'owner (request form):' is a patrol hazard: revised Fit with existing features
- BLD-4 The skill description says use after the what and why; the new rule says before brainstorming: revised Fit with existing features
- BLD-5 Where the filled form lives, and where What, For whom and Done when go: revised Fit with existing features
- BLD-6 §1 does not say whether simplegoapp is tagged and recruiter bumped: revised Delivery
- QLT-1 Intake is placed in system-design, loaded only after brainstorming: revised Fit with existing features
- QLT-2 The record ending for the new reply is not stated: revised Fit with existing features
- QLT-3 A second owner-ruling reply form beside the existing owner: path: revised Fit with existing features
- QLT-4 Intake's effect on revisions, bypass designs and chores is not stated: revised Fit with existing features
- QLT-5 A new test repeats checks existing tests already make: revised How we'll know it works
- QLT-6 doc.go, plugins/CLAUDE.md and BEST_PRACTICES §9 are missing from Fit: revised Fit with existing features
- QLT-7 The form's defaults copy rulings held elsewhere with no stated source of truth: revised Fit with existing features
- FUN-1 R1 fails on the form's group labels yet passes an empty form: revised How we'll know it works
- FUN-2 Goals 2-3 and the success line rest on a future hand look with no pass criterion: revised Why
- FUN-3 R2 and R3's expected strings are unstated; R3's 40-line clause is already tested: revised How we'll know it works
- FUN-4 The new reply has no record ending the patrol accepts: revised Fit with existing features
- FUN-5 The Answer rule covers only unspecified; defend or flaw on a settled line is open: revised Fit with existing features
- FUN-6 Intake comes before brainstorming in rules.md but after it per the skill description: revised Fit with existing features
- FUN-7 No test catches a missed version bump, and a plain revert restores 0.1.0: revised How we'll know it works
- FUN-8 'A secret never goes in a request' has no rule or test: revised Fit with existing features
- FUN-9 No test guards any of the three anti-goals: revised How we'll know it works
- FUN-10 What, For whom and Done when have no default and no rule for a blank one: revised Fit with existing features
- FUN-11 Intake's scope across revisions, bypass designs, chores and repeat requests is open: revised Fit with existing features

Round 2:
- GOAL-8 Success evidence counts owner rulings on form topics, but form-settled closes are recorded as owner rulings: revised Why
- GOAL-9 An unrecorded form line can be asked of the owner, or a lost filled line can yield to its default: revised Fit with existing features
- BLD-7 (owner default) is a Decisions marker builder.md:12 and template.md:66 do not know: revised Fit with existing features
- BLD-8 Success counts owner rulings on form topics, but a form-closed challenge is recorded as one: revised Why
- BLD-9 New Sign-off and Answer lines sit beside SKILL.md:69 and :36, which they duplicate or contradict: revised Fit with existing features
- BLD-10 R4 cannot read origin/main under the plugin job's checkout, and the job also runs on push: revised How we'll know it works
- BLD-11 Decisions omits the form's 50-line cap and R4's reach over Go-only changes: revised Decisions
- QLT-8 Draft and revision rules are placed in feature-request, but system-design owns Draft and Revisions: revised Fit with existing features
- QLT-9 The new (owner default) mark fails builder.md:12 and template.md:66: revised Fit with existing features
- FUN-12 Goal 4 says the version reaches the owner's sessions; R4 checks only the PR's number: revised Goals, non-goals, anti-goals

Round 3:
- GOAL-10 Answer's clause 'unless a Decisions line settles it' reaches designer's calls; Goal 3 asks only for form lines: revised Fit with existing features
- GOAL-11 Goal 4's standing version check is scope the Why never names, and the rollback reverts it before the revert it guards: revised Goals, non-goals, anti-goals
- GOAL-12 'A form topic' counts design-specific rulings the Why says stay in review, and the baseline is left uncounted: revised Why
- BLD-12 SKILL.md:36's new clause exempts any Decisions line, but the line after it covers form lines Decisions may lack: revised Fit with existing features
- BLD-13 The rollback reverts cmd/versioncheck and the CI steps, then says R4 fails the revert, which no longer runs R4: revised Failure and rollback
- QLT-10 cmd/versioncheck adds a second Go package inside the shipped plugin beside package standard, which could hold it: revised Fit with existing features
- QLT-11 Fit leaves plugins/CLAUDE.md:12 and :17, which state the bump rule and job plugin's checks that R4 changes: revised Fit with existing features
- QLT-12 Owner questions asks whether a form default changes, but nothing carries a yes into request.md: revised Fit with existing features
- FUN-13 The push check's HEAD^1 is the previous main only for one-commit pushes, and rebase merging is enabled: revised How we'll know it works
- FUN-14 The rollback reverts the version check itself, so 'R4 fails a revert that left the version at 0.1.0' cannot happen: revised Failure and rollback
- FUN-15 R3's '(form default)' pin for Draft also matches the Owner questions and Sign-off lines, so Draft's default rule can go: revised How we'll know it works

Round 4:
- GOAL-13 AI and To third parties defaults cannot both hold, and the owner ruled thetraveler's free start without zero retention: owner: new features start on a free model with its data settings off, which the no-retention default excepts
- GOAL-14 Goal 1's 'as shown' defaults go unchecked: R1 pins labels and non-empty brackets, so any default text passes: revised How we'll know it works
- BLD-14 Rollback hard-codes 0.2.1, but the design's own yes-path can already have raised the version past it: revised Failure and rollback
- BLD-15 recruiter pointer: 'three matching rules' and 'lines 17-31' do not match recruiter/CLAUDE.md, and 'these rules' has no referent: revised Fit with existing features
- BLD-16 Intake asks about defaults that 'conflict with the owner's words', and also says the owner's words beat a default; 'conflict' is undefined: revised Fit with existing features
- QLT-13 The new Owner questions line asks a follow-up that SKILL.md:41 and :44 forbid: revised Fit with existing features
- QLT-14 Owner questions' yes-line names bare paths in a skill that ships to other repos: revised Fit with existing features
- QLT-15 recruiter pointer's 'three matching rules' are unnamed, and recruiter/CLAUDE.md:17-31 holds two: revised Fit with existing features
- QLT-16 No rule says whether a consuming repo's CLAUDE.md beats a form default: revised Fit with existing features
- FUN-16 'A missed version bump fails R1' holds only for 0.2.0; the owner-yes path's later bump is checked by nothing: revised Failure and rollback
- FUN-17 R2 and R3 leave rule lines unpinned: deleting them keeps every test green: revised How we'll know it works
- FUN-18 'A default that conflicts with the owner's words' is undefined, beside 'anything the owner wrote beats a default': revised Fit with existing features
- FUN-19 Answer's form clause is not limited to designs that ran intake, though revisions, bypass designs and chores skip the form: revised Fit with existing features
- FUN-20 What `<line>` is in `owner: form: <line>` is not defined, and the success count reads it: revised How we'll know it works

Round 5:
- GOAL-15 'To third parties' default cannot hold beside the Sign-in default, and contradicts design2's owner-ruled data table: owner: the default states the full rule, and 'Over the limit' rules out a job queue
- BLD-17 'Started from the form' is defined only in design prose, and a revision of a form-started design is both in and out: revised Fit with existing features
- BLD-18 Answer's 'add the line if a relied-on default is missing' does not say what is written or how it is marked: revised Fit with existing features
- BLD-19 'Tagged with the next patch version' names no base, and the checkout has no tags: revised Delivery
- QLT-17 The form's trigger 'new feature' is narrower than rules.md's and system-design's 'bigger than a simple bug fix'; enhancements and refactors are unplaced: owner: the form runs for every first design except a chore, a dependency bump, a revision and a bypass design
- QLT-18 The filled form is the source for What, For whom and Done when, beside 'the agreed what and why'; no rule says which wins after brainstorming: revised Fit with existing features
- QLT-19 'Consumers to bump: [recruiter]' hard-codes one repo in an account-wide form and in R1's table: owner: the default names the rule, each repo that consumes the framework
- QLT-20 Fit omits plugin.json's and marketplace.json's descriptions; its plugins/CLAUDE.md:8 row changes nothing, and request.md's standing under house style is unstated: revised Fit with existing features
- FUN-21 The literal (owner) in the relied-on-default mark is pinned by no test, though Fit's acceptance claim rests on it: revised How we'll know it works
- FUN-22 A clear or compaction between intake and Draft loses the filled form, and no failure entry or test covers it: revised Failure and rollback
- FUN-23 'New feature' is undefined, and changes that are neither a new feature nor a listed skip have no rule: owner: the form runs for every first design except a chore, a dependency bump, a revision and a bypass design
- FUN-24 No rule for Intake when request.md cannot be read: revised Failure and rollback
- FUN-25 Whether Answer's form clause applies in a revision of a design that started from the form is open: revised Fit with existing features

Round 6:
- GOAL-16 The design now accepts a path to the anti-goal 'a default overriding what the owner wrote', as a designer's call, while claiming R1-R3 guard it: revised Fit with existing features
- GOAL-17 BEST_PRACTICES §9's quoted line runs intake for revisions, bypass designs, chores and dependency bumps, the non-goal Scope skips: revised Fit with existing features
- BLD-20 Intake never says the filled form is shown to the owner; 'keep it in the conversation' is ambiguous and filled lines are never checked: revised Fit with existing features
- BLD-21 Decisions omits choices Fit makes: request.md's house-style exemption, unchanged descriptions, and the minor bump to 0.2.0: revised Decisions
- QLT-21 The steps for changing a form default are written in the shipped skill and again in plugins/CLAUDE.md: revised Fit with existing features
- FUN-26 Answer's 'In a first design, add a missing relied-on default' is not gated on intake having run, so it reaches bypass designs, chores and an unreadable form: revised Fit with existing features
- FUN-27 The form's 'Repeats: [at most once]' can mean idempotency or a retry count, and design2 retries twice: owner: the line is 'Repeated requests: [take effect at most once]'; retry counts stay each design's

Round 7:
- BLD-22 'Each default the design relies on' is undefined, yet it sets what Draft writes and what Answer may add: revised Fit with existing features
- BLD-23 When the owner rules differently on a recorded (form default) line, the design does not say whether the default line is replaced, kept, or duplicated: revised Fit with existing features
- BLD-24 The 'Adding a form line' target the shipped skill points at has no stated form, and no test checks that it exists: revised Fit with existing features
- QLT-22 system-design's Answer rule reads request.md, but its Files section gains no path to it: revised Fit with existing features
- FUN-28 Intake's update rule covers only owner-answered lines, so a defaulted line the owner later contradicts keeps its default: revised Fit with existing features
- FUN-29 'A filled form still whole in the conversation' has no test Claude can apply, and a partly kept form is possible: revised Fit with existing features
- FUN-30 A form-settled close is the author's judgement that a line answers the question, and neither the lens nor the owner is asked to check it: revised Fit with existing features
- FUN-31 Intake hard-codes 'all 21 lines' and no test ties that number to the form: revised Fit with existing features
- FUN-32 The failure entry says the later version bump is 'a hand step in Owner questions' line', but that line no longer holds it: revised Failure and rollback

Round 8:
- GOAL-18 The success count reads only the record, so a form close or a default the owner rejects at sign-off never counts: revised Why

Round 9:

Quorum: GOAL, BLD, QLT, FUN clear on revision 9
