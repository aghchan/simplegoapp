# Patrol agents wait out a usage limit and resume, and the owner can re-run a patrol

- Size: full
- Status: approved 2026-12-03
- Revision: 12
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm ("let's build a automatic redundancy to retry due to limits be hit", "also allow for rrtrigger so that we don't need to make small push for a no op", and "how can we save the session for the subagent so that it does not waste tokens", 2026-12-03)

## What we're building

When a Base to Base patrol agent's Claude run is refused because the
owner's Claude usage limit is hit, the agent waits, still queued, until
the limit resets. It then runs again in a fresh job with no owner action,
and that job resumes the refused Claude session instead of starting the
review over. The PR's check stays in progress while it waits and never
passes on the agent's silence. It is for the owner, whose PRs today stay
blocked until they notice and retry by hand (§1).

The owner can also start a fresh patrol on a PR's current head from the
dashboard, "Re-run the whole patrol", in place of pushing a commit that
changes nothing. GitHub's own "Re-run" on the Base to Base check does the
same, through the same code, once every patroller has finished, so the
check and the dashboard show the same run whichever is clicked (§2).

## Why

- **Problem.** On 2026-11-30 three patrol jobs on PRs #21 and #22 ended
  `claude exited 1` within two minutes of each other:
  - jobs 142124557151, 142125380905 and 142125397006, at
    https://github.com/aghchan/simplegoapp/actions/runs/46497028470/job/142124557151,
    …/46497261786/job/142125380905 and …/46497266351/job/142125397006
    (read 2026-12-03);
  - two logged `claude: failed · 1 turns · 0s` and one
    `claude: failed · 3 turns · 84s`;
  - each failed agent failed its PR's required check until a retry from
    the dashboard.
- **Cause.** The account behind `CLAUDE_CODE_OAUTH_TOKEN` is the owner's,
  shared with their own Claude sessions, and its five-hour limit ran out.
  Claude Code 2.1.292, the version the workflow pins
  (.github/workflows/basetobase-agent.yml:38), was run against a local fake
  API answering 429 with the usage-limit headers. It sent one request and
  printed four lines (see **Usage-limit signal**, Sources), ending in a
  result with `"is_error": true` and exit 1. That is the logs'
  `failed · 1 turns · 0s`.
- **Why now.** The limit is shared with the owner's own work. Any heavy
  day can hit it again, and each hit blocks every open PR's review until
  the owner notices. The owner chose to keep the patrol on their account
  (2026-12-03).
- **Wasted work.** The third job had run 3 turns for 84 s before its
  refusal. A retry today starts the review over and spends those turns
  again; resuming the session spends them once.
- **No-op pushes (§2).** Two things can only be redone by a push today:
  - A run reads the PR description once, at its start: a `For:` line
    added later needs a push: it "must be in the description when the
    design PR opens, else a push is needed" (CLAUDE.md:32).
  - A verdict cannot be retried (see "Fit with existing features", The
    owner's retry). A Granite Chief `No approved design` hazard therefore
    stands after the design PR merges, until a push starts a new run.
- **Success, checkable from the run log.** At the next limit hit, each
  refused agent's log reads `waiting · usage limit · retrying at <time> ·
  <wait> wait`,
  then `released after the usage limit · with its saved session`, then
  the forwarder's `resuming session <id>`, then the agent's verdict, with
  no `retried` line and no `starting fresh` line between them. Its card
  reads
  `Queued` with `Usage limit hit <time> UTC · retrying at <time> UTC ·
  <wait> wait` while it waits, and the PR's check lists the same. And a `For:` line added to a PR's description after its run
  started is picked up by a re-run, with no push (R1).

## Goals, non-goals, anti-goals

- **Goals:**
  - An agent refused by the usage limit runs again by itself after the
    reset, continuing the session it was refused in.
  - The check says why it is waiting and until when.
  - The owner restarts a PR's patrol in one click, with the PR as GitHub
    has it now.
  - GitHub's "Re-run" on the Base to Base check restarts it the same way
    once every patroller has finished, so GitHub and the dashboard show
    the same run.
- **Non-goals:**
  - Retrying other failures: a crash, a timeout, a GitHub outage, a
    rejected token.
  - A separate Claude account for the patrol (the owner declined it,
    2026-12-03).
  - A "release now" for one held agent. The owner's way to act before the
    reset is a whole re-run from the dashboard (§2), behind a
    confirmation. GitHub's "Re-run" refuses while an agent works or waits
    (**Re-run claim**).
  - Resuming a session after an owner retry or a re-run. Those start
    fresh: the owner asked for a new review, possibly of new code.
  - A countdown on the dashboard. The wait's length is shown, worked out
    once when the agent is held (see **onUsageLimit**, step 5).
  - A way to turn the hold off without a deploy (see Decisions).
  - Custom buttons on the check (GitHub's "requested actions"), and a
    confirmation step on GitHub's side (see Approaches). GitHub's click
    is the owner's consent for finished verdicts only.
  - Re-running one agent's verdict alone.
- **Anti-goals:**
  - A check that passes while a patroller has not reviewed.
  - A retry loop with no end.
  - Automatically throwing away a verdict claude finished, or a review
    still running. (A re-run discards them because the owner asked: on
    the dashboard after a confirmation, or by GitHub's "Re-run" once
    every patroller has finished, so a click there replaces finished
    verdicts only.) A hold that fails at its cap, or whose release is
    lost, drops its saved session by design, since the owner's retry
    then starts fresh (the non-goal on resuming above; **Session drop**).
  - A re-run that leaves two open runs on one head, or an old run's check
    as the newest on the head, past the reconcile that follows it. That
    reconcile runs at once, or at the next cron tick (at most 5 min) when
    it fails, the window a push has today (see **rerunPr**, Fails).

## Fit with existing features

What changes, by unit. File:line citations give the file's name; each
file is at its path in this table, under basetobase/, unless a full path
is given. Also cited by name: labels.ts (shared/src/), cron.ts
(dispatch/src/reconcile/), webhook.ts (dispatch/src/github/), index.ts
(dispatch/src/runs/; never dispatch/src/index.ts), request.ts
(dispatch/src/routes/), prompt.ts and main.ts (forwarder/src/),
fake-claude.mjs (forwarder/test/fixtures/), theme.css (dashboard/src/),
setup-lib.ts (scripts/src/),
wrangler.jsonc (basetobase/), and basetobase-agent.yml
(.github/workflows/, at the repo root). Two names
are used in two places, so they are always written with a prefix:
`routes/api.ts` (dispatch/src/routes/) and `dashboard api.ts`
(dashboard/src/); `forwarder client.ts` (forwarder/src/) and
`github/client.ts` (dispatch/src/github/).

| Unit | Today | Afterwards |
|---|---|---|
| shared/src/stream.ts | `mapStreamLine` parses each line (stream.ts:23-31) and ignores `rate_limit_event` (stream.ts:33-46). | Parses once for every reader (see **One parse per line**), reads the refusal (see **Usage-limit signal**), the session id and the resume signals (see **Session id** and **Resume signal**), holds the session constants (see **Session id**), and logs the refusal (see **Limit log line**). |
| shared/src/format.ts | Has `formatDuration` only (format.ts:1). | Gains **formatUtcMinute**, read by the forwarder, Dispatch and the dashboard's re-run question (§2). |
| shared/src/types.ts | `AgentSnapshot` (types.ts:58-77), `AgentBrief` (types.ts:135-144). | Gains **Hold fields** and **Brief resume**. |
| forwarder/src/run.ts, a new forwarder/src/session.ts | Reports `claude exited 1` (run.ts:218-224); a non-zero exit skips the verdict file (run.ts:397). | See **Forwarder limit report**. session.ts holds **Session save** and **Session restore**, which run.ts calls. run.ts also gains the flags `answered`, `initSeen` and `apiRetried`, `startClaude`'s `resume` argument, the fresh second start after a refused resume, and a deadline armed once per job instead of per `runClaude` (**Session restore**, steps 5, 8 and 9). forwarder/src/batcher.ts's `Batcher` gains `flush()`: it delivers what is queued, as `close()` does (batcher.ts:136-157), but leaves the batcher open, and gives up after the same close timeout without abandoning the queue. |
| forwarder/src/client.ts | `failure(reason)` posts `{reason}` (forwarder client.ts:12, :104); `transcript(path)` (forwarder client.ts:13, :105). | See **DispatchClient changes**. |
| dispatch/src/routes/agent.ts | `/agent/failure` reads `reason` (agent.ts:86-95); `PUT /agent/transcript` (agent.ts:97-110). | Also reads `usageLimit` (see **`/agent/failure` body**); gains **Session routes**. |
| dispatch/src/run/do.ts | `failure()` calls `onFailure` (do.ts:164-169); events log at `seq + retries × RETRY_SEQ_STRIDE` (do.ts:129). | See **RunDO.failure**, **Event stride**, `sessionReadable` (**Session routes**) and the `dropSession` effect (**Session drop**); for §2, `claimRerun` and `noteRerunRefused` (**Re-run claim**). |
| dispatch/src/run/machine.ts | A failure is final until the owner retries (machine.ts:217-233, :304-370). | Gains **onUsageLimit**, the **Hold release**, **Hold constants**, the **Rebuild helper** and, for §2, the **Re-run claim** transitions and its line in `checkSummary`; `briefOf`, `onEvents`, `onVerdict`, `failed()`, `halted()` and `retryAgents` keep the Resume store (**Brief resume**, Applies) and emit **Session drop**. |
| basetobase/CLAUDE.md, forwarder/CLAUDE.md, dashboard/CLAUDE.md | Retry is owner-only (CLAUDE.md:27). | See **Doc bullets**. |
| dispatch/src/routes/api.ts | Retry and bypass routes (routes/api.ts:65-84). | Gains **Re-run route**, the dashboard's door to **rerunPr** (§2). |
| dispatch/src/reconcile/cron.ts | `refOf` and `patrolled` are private (cron.ts:57-83). | `refOf` is exported for `pullRefOf`, and `patrolled`'s author-and-fork half becomes an exported predicate that `patrolled` and **rerunPr** both read. |
| dispatch/src/reconcile/pr.ts, dispatch/src/routes/github.ts | `startPr` and `fromGitHub` (pr.ts:114-160, :213); `githubStatus` is private to the webhook (routes/github.ts:74-77). | pr.ts gains **rerunPr** with `pullRefOf`, `listingOnce` and `rerunSentence`, and `githubStatus`, moved from routes/github.ts and exported for both routes (see **Re-run route**). |
| dashboard/src/pages/RunsList.tsx, shared/src/runs.ts (new) | `speakingRun` and `newestRun` pick the run that speaks for a PR, for the dashboard only (RunsList.tsx:33-50). | Both move to shared/src/runs.ts, so **rerunPr** claims on the run the dashboard shows (rerunPr, step 1). |
| dispatch/src/github/webhook.ts, dispatch/src/routes/github.ts | `toTrigger` acts on `pull_request` alone; every other event answers `{"ignored":"event"}` (webhook.ts:62-63). | Also reads `check_run` and `check_suite` `rerequested` (see **GitHub re-run**, §2). |
| dashboard/src/api.ts | `post()` returns nothing (dashboard api.ts:25-32). | See **post returns the body** (§2). |
| dashboard/src/components/StepDetail.tsx, ActionButton.tsx | Retry and bypass buttons on the sweep step (StepDetail.tsx:155-178). | See **Re-run button** (§2). |
| dashboard/src/theme.css | `.action-refused` puts a refusal on its own line under the buttons (theme.css:1016-1021). | Gains `.action-confirm` beside it (see **Re-run button**, Does 2, §2). |

Existing callers:

- **The owner's retry** (`retryAgents`, machine.ts:304) keeps its
  behaviour. It takes failed agents only, never a verdict
  (machine.ts:294-299), so a waiting agent is not offered. What it does
  to `usageHolds`: see **Hold fields**, Applies.
- **The dashboard** already shows a card's status, `attempt <n>` and
  summary (dashboard/src/components/PatrolCards.tsx:47-51, and "Queued"
  at labels.ts:49). A hold does not change `retries`, so the card's
  attempt number stays; the summary says why it waits. No change.
- **The check** in progress already lists each agent's summary
  (machine.ts:726-747), so it shows the wait with no change to
  `checkRunOf`.
- **Duplication.** The hold resets the agent as an owner retry does
  (machine.ts:316-330), but defers the dispatch, keeps `retries`, and
  does not cancel the job. Both share one helper (see **Rebuild
  helper**).

**One parse per line** (in shared/src/stream.ts)
- Is: `parseLine` (stream.ts:103-109) is exported as
  `parseStreamLine(line): Record<string, unknown> | undefined`, and
  `mapStreamLine`'s body becomes `mapStreamMessage(msg, o)`, which
  `mapStreamLine` calls after parsing.
- Inputs: one stdout line, or a line already parsed.
- Does: the forwarder's stdout handler (run.ts:143-157) parses each line
  once and hands the object to `mapStreamMessage`, **Usage-limit signal**
  and **Session id**. Other callers keep `mapStreamLine`.
- Fails: None, because a bad line is `undefined` and maps to nothing, as
  today (stream.ts:24-25).
- Bounds: one `JSON.parse` per line. Today the handler parses twice:
  `mapStreamLine` and `isResultLine` (run.ts:148, :491-497). The latter
  now takes the parsed object.
- Applies: the forwarder. The dashboard's transcript view keeps
  `mapStreamLine`.
- Tests: S2, and the existing stream tests unchanged.
- Sources: stream.ts:23-31, :103-109; run.ts:143-157, :491-497.

**Usage-limit signal** (in shared/src/stream.ts)
- Is: `usageLimitOf(msg: Record<string, unknown>): { resetsAt: number |
  null } | undefined`. `resetsAt` is in epoch seconds.
- Inputs: one parsed stdout line (see **One parse per line**).
- Does:
  1. A top-level `type: "rate_limit_event"` whose
     `rate_limit_info.status` is `"rejected"` and whose `isUsingOverage`
     is not `true` → `{ resetsAt }`.
  2. `resetsAt` is `rate_limit_info.resetsAt` when it is a finite number
     above 0 and below `MAX_RESETS_AT` (8.64e12, the last second a
     JavaScript `Date` holds: 8.64e15 ms ÷ 1000), else `null`. An
     epoch-milliseconds value sent in error (about 1.8e12) passes this
     bound and is caught by `MAX_HOLD_MS` in **onUsageLimit**.
  3. A top-level `type: "assistant"` whose `error` is `"rate_limit"` →
     `{ resetsAt: null }`.
  4. Anything else → `undefined`. This includes `"allowed"` and
     `"allowed_warning"` events, a refusal served from usage credits
     (`isUsingOverage: true`), and text in message content.
- Fails: None, because every input maps to a value.
- Bounds: no parse of its own.
- Applies: every stdout line. Not stderr, which claude does not use for
  these.
- Tests: S1.
- Sources:
  - Agent SDK TypeScript reference,
    https://code.claude.com/docs/en/agent-sdk/typescript (read
    2026-12-03):
    - `SDKRateLimitEvent` has `status: "allowed" | "allowed_warning" |
      "rejected"` and `resetsAt?: number`;
    - `SDKAssistantMessage.error` takes `'rate_limit'`, "a 429 against
      quota".
  - Unit and shape, observed from
    `@anthropic-ai/claude-code-linux-x64@2.1.292` run against a local
    fake API that answers 429 with
    `anthropic-ratelimit-unified-status: rejected` and
    `anthropic-ratelimit-unified-reset: 1796264309` (2026-12-03). It
    printed:
    ```
    {"type":"system","subtype":"init",…,"session_id":"…",…}
    {"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1796264309,"rateLimitType":"five_hour","isUsingOverage":false,…},…}
    {"type":"assistant","message":{…"text":"You've hit your session limit · resets 2:18am (UTC)"…},"error":"rate_limit",…}
    {"type":"result","subtype":"success","is_error":true,"api_error_status":429,"num_turns":1,…}
    ```
    The exit code was 1.
  - The limit types 2.1.292 names, from a string search of that binary
    (2026-12-03): `five_hour`, `seven_day`, `seven_day_opus`,
    `seven_day_sonnet` and `seven_day_overage_included`. It defaults
    `isUsingOverage` to false when absent.
  - `Date`'s range, ±8.64e15 ms: ECMAScript, "Time Values and Time
    Range", https://tc39.es/ecma262/#sec-time-values-and-time-range
    (read from the spec's text, 2026-12-03).

**Session id** (in shared/src/stream.ts)
- Is: `sessionIdOf(msg): string | undefined`. stream.ts also exports
  the session constants that Dispatch and the forwarder both read, so
  neither keeps a copy: `SESSION_ID`, `SESSION_DIR`
  (`/^[A-Za-z0-9-]{1,200}$/`: letters, digits and `-`, the only
  characters 2.1.292 names the folder with, so `.` and `..` cannot
  match), `SESSION_MAX_BYTES`
  (25 MiB) and `SESSION_UNPACKED_MAX_BYTES`, written as
  `10 * SESSION_MAX_BYTES` so the ratio is code. `SESSION_TTL_SECONDS`
  stays in agent.ts beside `TRANSCRIPT_TTL_SECONDS` (agent.ts:16), since
  only Dispatch reads it.
- Inputs: one parsed stdout line.
- Does: a `type: "system"`, `subtype: "init"` line with a `session_id`
  matching `SESSION_ID`
  (`/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/`,
  so an id never starts with `-` and is never read as a flag after
  `--resume`) → that id. Anything else →
  `undefined`.
- Fails: None, because every input maps to a value.
- Bounds: one regex test.
- Applies: the forwarder's stdout handler; the first id wins.
- Tests: S4.
- Sources: the init line above; observed ids in the 2.1.292 runs
  (2026-12-03) were 36-character UUIDs.

**Resume signal** (in shared/src/stream.ts)
- Is: `resumeSignalOf(msg): "init" | "answer" | "apiError" | "apiRetry"
  | undefined`.
- Inputs: one parsed stdout line (see **One parse per line**).
- Does: `type: "system"` with `subtype: "init"` → `"init"`;
  `type: "system"` with `subtype: "api_retry"` → `"apiRetry"`;
  `type: "assistant"` with an `error` field → `"apiError"`;
  `type: "assistant"` without one → `"answer"`; anything else →
  `undefined`.
- Fails: None, because an unknown line is `undefined`.
- Bounds: a few field reads.
- Applies: the flags of **Session restore**, step 8. The line shapes
  stay in stream.ts beside `usageLimitOf` and `sessionIdOf`, so a change
  in Claude Code's stream is fixed in one module.
- Tests: S5.
- Sources: the 2.1.292 lines in **Session restore**, Sources;
  stream.ts:34-36.

**Limit log line** (in shared/src/stream.ts, `mapStreamMessage`)
- Is: a `rate_limit_event` that **Usage-limit signal** reads as a refusal
  maps to one event `{ kind: "error", text }`. The text is
  `usage limit hit · resets <formatUtcMinute>`, or `usage limit hit` with
  no `resetsAt`.
- Inputs: as **Usage-limit signal**.
- Does: adds a `case "rate_limit_event"` to the message map
  (stream.ts:33-46), calling `usageLimitOf`. Other events still map to
  nothing.
- Fails: None, because `resetsAt` is in `Date`'s range (see
  **Usage-limit signal**, step 2).
- Bounds: one event per refusal, under `EVENT_TEXT_MAX`.
- Applies: the dashboard log and the transcript view. It is the only
  trace of a refusal that claude survives on usage credits. The job log
  prints only the result line (run.ts:155) and the reported reason
  (run.ts:403), which names the limit (see **Forwarder limit report**).
- Tests: S2.
- Sources: stream.ts:33-46.

**formatUtcMinute** (in shared/src/format.ts)
- Is: `formatUtcMinute(ms: number): string` → `2026-12-03 02:20 UTC`.
- Inputs: epoch milliseconds within `Date`'s range.
- Does: `new Date(ms).toISOString()`, keeps `YYYY-MM-DD HH:MM` and adds
  ` UTC`.
- Fails: a RangeError outside `Date`'s range. No caller passes one: the
  forwarder passes `resetsAt × 1000` under `MAX_RESETS_AT`, and Dispatch
  and the dashboard pass a `holdUntil`, at most `now + MAX_HOLD_MS`.
- Bounds: 20 characters.
- Applies: the forwarder's reason, the log line, Dispatch's summary and
  the dashboard's re-run question (§2), so all show the same form. UTC because the check is read on GitHub,
  where the viewer's zone is unknown.
- Tests: S3.
- Sources: format.ts:1.

**Forwarder limit report** (in forwarder/src/run.ts)
- Is: `const USAGE_LIMIT = "Claude usage limit hit"`,
  `let usageLimit: { resetsAt: number | null } | undefined` and
  `let sessionId: string | undefined`.
- Inputs: each parsed stdout line.
- Does:
  1. In `lines.stdout`, the first line that reads as a limit sets
     `usageLimit`. The first non-null `resetsAt` wins: a later line
     fills in a null one, and never replaces or clears a set one. The
     first **Session id** sets `sessionId`.
  2. In `finish()` (run.ts:218-224), after the `pastDeadline` and
     `tokenRejected` checks: `else if (usageLimit &&
     failure?.startsWith("claude exited"))`:
     - **A finished verdict stands.** If `readVerdict(verdictPath)`
       (run.ts:397) gives a valid verdict, `failure` is cleared and the
       verdict is reported as today, with no hold.
     - Otherwise the reason becomes `USAGE_LIMIT`, plus
       ` · resets <formatUtcMinute(resetsAt × 1000)>` when `resetsAt` is
       not null, and **Session save** runs after the events drain
       (run.ts:224), before the transcript upload and the report (see
       **Session save**, step 7).
  3. `report()` (run.ts:391-409) gains a fifth argument, `usageLimit?:
     { resetsAt: number | null; session?: { id; dir } }`, which
     `finish()` fills from `usageLimit` and the `session` that **Session
     save** returned (step 7 there), and passes it on as
     `client.failure(reason, usageLimit)`.
- Fails:
  - The report fails as any failure report does today (run.ts:405-408),
    and the job exits 1.
  - The exit stays 1, since the review did not finish
    (forwarder/CLAUDE.md:9).
- Bounds: one report per job.
- Applies:
  - Only when claude exited non-zero. A refusal that claude survives, for
    example on usage credits, leaves its verdict to stand.
  - The deadline and a rejected token take precedence, in that order:
    neither is cured by waiting.
  - A limit signal followed by a crash for another reason is held as a
    limit. The hold cap bounds that (see **Hold constants**).
- Tests: F1, F2, F3, F4, F5, F6, F7.
- Sources: run.ts:28-33, :143-157, :218-224, :391-409; forwarder
  client.ts:12, :104.

**Session save** (in forwarder/src/session.ts, called from run.ts)
- Is: `saveSession(client, sessionId, workDir, redact): Promise<{ id:
  string; dir: string } | undefined>`. session.ts also holds **Session
  restore** and `RESUME_PROMPT`; the constants both units read are in
  shared/src/stream.ts (see **Session id**). run.ts keeps the job's
  lifecycle and calls in, as it calls prompt.ts for the prompt.
- Inputs: `sessionId` from **Forwarder limit report**.
- Does:
  1. No `sessionId` → `undefined`.
  2. Finds `<id>.jsonl` one level under `<config>/projects/`, where
     `<config>` is `CLAUDE_CONFIG_DIR` when set, else
     `join(homedir(), ".claude")`. Claude Code writes it there, in a
     folder named from claude's working directory, complete when claude
     exits after a refusal (see Sources). The folder's name must match
     `SESSION_DIR`, and the id `SESSION_ID`, the patterns the route
     checks (see **`/agent/failure` body**). Otherwise → a warning and
     `undefined`, before anything is bundled. A name the route would
     refuse would make it answer 400 to the whole report, a permanent
     error for `withRetries` (run.ts:429-444), and lose the hold; without
     the session the hold goes on and starts fresh.
  3. **Bundles** it: writes `session.jsonl.gz` in the work dir through
     `createGzip` (node:zlib). The bundle holds one JSON line per file,
     `{ "path": "<id>.jsonl", "text": "…" }`, then one line for each
     regular file under the `<id>/` folder beside it, when that folder
     exists (`readdir(…, { recursive: true, withFileTypes: true })`).
     Each `path` is relative to the projects subfolder. A link, or any
     other entry that is not a regular file, is left out. Each file is
     decoded with `new TextDecoder("utf-8", { fatal: true })`. claude
     writes JSON and text there (see Sources), and a file that is not
     valid UTF-8 ends the save: a warning, `undefined`, and the hold
     starts fresh, never a bundle with altered bytes.
  4. **Redacts** the owner's token in each file's text before writing
     it, with the `redact` run.ts passes in: the same function its
     transcript lines go through (run.ts:139-141), so the token is
     replaced by one piece of code in both places. claude's tools see that token
     (only `NONCE` and the OIDC pair are withheld, run.ts:19-23,
     :366-370), so a tool result that printed the environment would
     otherwise store it.
  5. A bundle over `SESSION_MAX_BYTES` → a warning, `undefined`.
  6. Uploads it with `client.session(path)` and returns `{ id, dir }`,
     `dir` being the projects subfolder's name.
  7. Runs after the events drain (run.ts:224) and before the failure
     report:
     - after the drain, so the job's first events, which remove the
       previous hold's **Resume store** entry, land first. RunDO runs
       their **Session drop** before it answers them (do.ts:307), so
       that delete reaches KV before this PUT, which uses the same key.
       Saved before the drain, a job refused within the batcher's 2 s
       interval would upload its bundle and then have its own first
       events delete it;
     - before the report, while the job's nonce is still valid: the
       report rotates it (see **onUsageLimit**).
     In `finish()` it runs as `const session = drained && !unwanted ?
     await untilCancelled(saveSession(…)) : undefined`:
     - `drained` false (run.ts:224, the drain gave up after its close
       timeout, batcher.ts:38): a send may still be in flight, and its
       drop could land after the PUT and delete the new bundle. No save;
       the hold starts fresh.
     - `unwanted` (a 410 during the drain, run.ts:111-120): Dispatch no
       longer wants the agent, and no entry would ever name the bundle.
       No save; `finish()` then exits by `exitWhenUnwanted`, as today
       (run.ts:226).
     - A cancel during the save rejects it as it rejects any step of
       `finish()` (run.ts:210-216), and `finishCancelled` reports `job
       cancelled`.
- Fails: a missing file, a read or write error, or an upload error is a
  warning and `undefined`; the hold then starts fresh. It never stops the
  failure report.
- Bounds: one bundle, at most `SESSION_MAX_BYTES` = 25 MiB compressed.
  That is the transcript's cap, which the repo records as "the most a KV
  value may hold" (agent.ts:13-14). Files go through the gzip one at a
  time, so the forwarder holds one file's text at once.
- Applies: a usage-limit failure only.
- Tests: F1, F8, F12, F13, F14.
- Sources: agent.ts:13-14, :97-110; run.ts:19-23, :141, :366-370,
  :383-390 (`uploadTranscript`, the pattern it copies).
  - Observed from 2.1.292 with `HOME` set to an empty folder, against
    the fake API (2026-12-03): after the refusal and exit 1, one file
    existed, `$HOME/.claude/projects/<cwd, each "/", "." or "_" as "-">/<session_id>.jsonl`.
    That run used no tools.
  - Observed from 2.1.292 the same way with `CLAUDE_CONFIG_DIR` set
    (2026-12-03): the file was
    `$CLAUDE_CONFIG_DIR/projects/<cwd, each "/", "." or "_" as "-">/<session_id>.jsonl`,
    and nothing was written under `$HOME/.claude`.
  - Observed from 2.1.292 with a working directory ending `/w_x.y`
    (2026-12-03): the folder name ended `-w-x-y`, so `_` and `.` become
    `-` too. The runner's checkout, `/home/runner/work/<repo>/<repo>`,
    gives a name of letters, digits and `-` only.
  - The `<id>/` folder: a Claude Code 2.1.325 session on this machine
    that ran tools and subagents keeps `<id>/tool-results/` and
    `<id>/subagents/` beside `<id>.jsonl` (`/root/.claude/projects/`,
    read 2026-12-03). The bundle takes every regular file under it, so
    it needs no knowledge of what is inside.
  - All 821 files under `tool-results/` and `subagents/` of the Claude
    Code sessions on this machine decode as UTF-8 (checked 2026-12-03).

**Session restore** (in forwarder/src/session.ts, called from run.ts)
- Is: `restoreSession(client, resume, workDir): Promise<boolean>`. The
  brief may carry `resume: { id, dir }` (see **Brief resume**). When the
  restore succeeds, run.ts starts claude with `--resume <id>` and
  `RESUME_PROMPT` in place of the built prompt.
- Inputs: the brief.
- Does:
  1. Checks `id` against `SESSION_ID` and `dir` against `SESSION_DIR`
     (the patterns the route checks, see **`/agent/failure` body**);
     either failing → a fresh start.
  2. `client.resumeSession(dest)` streams the bundle to a file in the
     job's work dir (see **Session routes**).
  3. **Unbundles it into a new, empty staging folder**, made with
     `mkdtemp(join(<config>, "projects", ".restore-"))` so it shares the
     destination's file system:
     - the file streams through `createGunzip` and a byte count that
       stops past `SESSION_UNPACKED_MAX_BYTES`, then is read line by
       line;
     - each line must be a JSON object whose `text` is a string and
       whose `path` is exactly `<id>.jsonl`, or `<id>/` followed by one
       or more parts, each matching `/^[A-Za-z0-9._-]+$/` and not `.` or
       `..`;
     - each file is written with `writeFile` at that path in the
       staging folder, after creating its parent folders;
     - anything else → a fresh start, and the staging folder is removed.
     The forwarder creates every file and folder itself, so nothing in
     the staging folder can be a link.
  4. Moves `<id>.jsonl` and `<id>/` with `rename` from the staging
     folder into `<config>/projects/<dir>/`, creating that folder, then
     removes the staging folder.
  5. `startClaude` (run.ts:296-320) gains `resume?: string`, which adds
     `--resume <id>` before `-p`. The other arguments stay, so the
     settings and MCP isolation hold for the resumed run.
  6. `RESUME_PROMPT(verdictPath)`: "You were stopped by a usage limit
     partway through this review. Continue it from where you stopped.
     Write the verdict JSON to <verdictPath>, as your instructions say."
     It names this job's path, since the session's own prompt names the
     first job's (prompt.ts:14). `verdictPath` is built per job from
     `RUNNER_TEMP` (run.ts:97; main.ts:18, :36), so naming it again
     makes the two jobs' paths irrelevant.
  7. Logs `resuming session <id>` as a `system` event. A failed restore
     logs `could not restore the session · starting fresh` as a `system`
     event instead, beside its warning in the job log.
  8. **A resume that was refused.** run.ts keeps three flags from the
     resumed claude's stdout, set from **Resume signal**: `answered` by
     the first `"answer"` (an `assistant` line with no `error` field);
     `initSeen` by `"init"`; and `apiRetried` by `"apiRetry"`. The resume was
     refused when claude exits non-zero with `answered` unset, and
     either:
     - it printed a `result` line but no `init` line: claude could not
       load the session (2.1.292's output for a missing or unparseable
       session, see Sources); or
     - it printed an `assistant` line carrying an `error`, with no
       `api_retry` line before it: the API refused the resumed request
       outright, as 2.1.292 shows a 400 (see Sources). A retry of the
       same request cannot cure that, and a fresh start sends a
       different one.
     Then run.ts awaits `batcher.flush()`, so a 410 on the events
     already queued sets `unwanted` first. Unless the job is ending for
     another reason (a usage-limit signal, see **Forwarder limit
     report**; `cancelled`, `unwanted`, `pastDeadline` or
     `tokenRejected`), it logs `resume failed · starting fresh` and
     starts claude once more with the built prompt.
     Every other failure of a resumed run is reported as today, as the
     non-goals say. That covers a crash, and an error claude retried
     first (`api_retry`: a 5xx, an overload, a dropped connection). It
     also covers a run that answered and then failed: it did work, and a
     second start would spend that work again.
  9. **The second run** shares the job's deadline. The 20-min timer is
     armed at the first claude start and not again, so the second run
     gets what remains, and both fit the job's 25-min timeout
     (basetobase-agent.yml:36). `claude` points at the second child, so a
     cancel, a 410 or the deadline stops it. `usageLimit`, `sessionId`,
     `answered`, `initSeen` and `apiRetried` are cleared for it. `tokenRejected` is unset, or
     step 8 would not have started it. `seq` and the transcript run on,
     so the job's log and transcript show both runs in order.
- Fails: a bad `id` or `dir`, a download error, a 404, a bad line or
  path, a bundle past `SESSION_UNPACKED_MAX_BYTES`, a write error, or
  step 8 → a warning and a fresh start with the built prompt, as today.
- Bounds: one download; at most two claude runs per job, inside one
  20-min deadline, the second only after a refused resume; at
  most `SESSION_UNPACKED_MAX_BYTES` = 250 MiB unpacked, ten times the
  compressed cap. Working: eight Claude Code session files on this
  machine, 0.5 MB to 39 MB, gzip at 3.0× to 4.4× (measured 2026-12-03).
  So a bundle at the 25 MiB cap unpacks to about 110 MiB, and 250 MiB
  leaves more than twice that. A gzip of repeated bytes, which expands
  about a thousandfold, stops at the cap.
- Applies: a job whose brief carries `resume`. Owner retries and
  re-runs have none (see **Brief resume**).
- Tests: F9, F10, F11, F13, D2.
- Sources: run.ts:97, :103-108, :180-207, :296-320; prompt.ts:14;
  main.ts:18, :36; basetobase-agent.yml:36.
  - Observed from 2.1.292 against the fake API (2026-12-03): a run with
    `--resume <id>` and a new prompt sent the refused session's first
    prompt, a placeholder assistant turn standing in for the refused one,
    then the new prompt (4 messages, against 2 in the first run). It
    printed the same `session_id` and appended to the same
    `<id>.jsonl` (37 lines, one file), so a resumed job refused again
    saves the whole history under the same id.
  - Observed from 2.1.292 (2026-12-03): `--resume` with an id that has
    no file, and again with a `.jsonl` of lines that do not parse. Each
    printed one `result` line with `"subtype": "error_during_execution"`,
    `"num_turns": 0` and a `usage` of 0 input and 0 output tokens, wrote `No conversation found with session ID:
    <id>` to stderr, and exited 1, with no `init` line.
  - Observed from 2.1.292 against a second fake API (2026-12-03). The
    first run got one streamed text turn and exited 0. Its session was
    then resumed twice:
    - against a 400: stdout held an `init` line, one `assistant` line
      with `"error": "unknown"` and the text `API Error: 400 …`, and a
      `result` line whose `usage` gave 0 input and 0 output tokens, then
      exit 1;
    - against a 500: an `init` line, then lines of the shape
      `{"type": "system", "subtype": "api_retry", "attempt": 1,
      "max_retries": 10, "retry_delay_ms": 580, "error_status": 500,
      "error": "server_error", …}`. Run again without the test's
      timeout, it printed ten of them over about three minutes, the
      wait rising from 0.6 s to about 39 s, then one `assistant` line
      with `"error": "server_error"` and the text `API Error: 500 …`, a
      `result` line with `"is_error": true`, and exit 1.
    Neither printed the saved session's earlier `assistant` turn, so
    `answered` is set only by a turn of the resumed run.
  - The resumed request re-sends the whole history once, uncached, since
    the hold outlasts the prompt cache. It does not redo the turns.

**DispatchClient changes** (in forwarder/src/client.ts)
- Is:
  - `failure(reason: string, usageLimit?: { resetsAt: number | null;
    session?: { id: string; dir: string } }): Promise<void>`.
  - `session(path: string): Promise<void>`, a `PUT /agent/session` whose
    body is `await readFile(path)`, as `transcript`'s is (forwarder
    client.ts:105-110). fetch then sends its `Content-Length`. Content
    type `application/gzip`.
  - `resumeSession(dest: string): Promise<boolean>`, a
    `GET /agent/session` streamed to `dest`; 404 → `false`.
- Inputs: as **Forwarder limit report**, **Session save** and **Session
  restore**.
- Does: as their names. The upload holds the bundle (at most 25 MiB) in
  the runner's memory, as `transcript` holds its file. The download
  streams to `dest`.
- Fails: as today: a `DispatchError` with Dispatch's status
  (forwarder client.ts:81).
- Bounds: one bundle each way. Each call ends within the client's
  `REQUEST_TIMEOUT_MS` (120 s, client.ts:4, :66), or twice that when a
  401 renews the token (client.ts:73-77), as every call does today.
- Applies: the forwarder only.
- Tests: C1; F1, F8 and F9 use a fake client that records the calls.
- Sources: forwarder client.ts:12-13, :81, :104-110.

**Doc bullets** (in basetobase/CLAUDE.md, forwarder/CLAUDE.md and dashboard/CLAUDE.md)
- Is:
  - §1: basetobase/CLAUDE.md gains, after the Retry bullet
    (CLAUDE.md:27): "Usage-limit hold (`onUsageLimit`, machine.ts): a
    failure report carrying `usageLimit` holds the agent `queued` until
    `holdUntil` (the reset plus `HOLD_MARGIN_MS`) with a fresh nonce and
    no cancel; `onTick` dispatches it then, and its brief carries the
    saved session to resume (KV `sessions/{run}/{agent}.jsonl.gz`, 1-day
    TTL). `retries` is unchanged; `usageHolds` counts
    holds for the life of the run, at most `MAX_USAGE_HOLDS`, each at
    most `MAX_HOLD_MS` ahead, else it fails as before. The check stays in
    progress meanwhile. Bumping `CLAUDE_CODE_VERSION`: re-record
    forwarder/test/fixtures/usage-limit.jsonl as its header says."
  - §1: forwarder/CLAUDE.md gains, after its 410 bullets
    (forwarder/CLAUDE.md:7): "Claude usage limit: a `rate_limit_event`
    refusal or an assistant `error: "rate_limit"` (`usageLimitOf`,
    shared/src/stream.ts), with claude exiting non-zero and no valid
    verdict file, uploads the session and reports `Claude usage limit
    hit` with `usageLimit`. The deadline and a rejected token take
    precedence. Exit 1. A brief with `resume` restores that session
    (src/session.ts) and runs `claude --resume`. A resumed claude that
    exits non-zero without answering is started once more fresh, within
    the same 20 min." Its deadline bullet (forwarder/CLAUDE.md:12)
    becomes "20 min after the first spawn, for both runs of a job:
    failure `claude ran past 20 min`, exit 1."
  - §2: basetobase/CLAUDE.md:32's last sentence becomes "`covers` is read
    from the goal, which is frozen at run start: the `For:` line must be
    in the description when the run starts; after an edit, re-run the
    patrol from the dashboard or push."
  - §2: basetobase/CLAUDE.md gains, after the Design bypass bullet:
    "Re-run (`POST /api/runs/:id/rerun`, api.ts): the owner starts a
    fresh run on the PR's current head through `startPr`, reading the PR
    from GitHub; `reconcileAfter` stops the old run and reposts the
    check. 202 `{runId}`; 409 with a sentence within `RERUN_GAP_MS` of
    the PR's newest run or for `startPr`'s ignored reason; 502 when
    GitHub cannot be read; 404 for no such run. GitHub's "Re-run" on the
    check or its suite (`check_run`/`check_suite` `rerequested`, which an
    App that writes checks receives unasked; webhook.ts) goes through the
    same `rerunPr` (pr.ts), for the owner's click only."
  - §2: dashboard/CLAUDE.md's `ActionButton` bullet gains `rerunnable`,
    and the button's `confirm`, `onConfirming`, `onDone` and
    `available`.
- Inputs: None, because they are docs.
- Does: tell the next builder where the hold, the resume and the re-run
  live.
- Fails: None, because docs do not run.
- Bounds: §1: one bullet in each of basetobase/ and forwarder/
  CLAUDE.md, and forwarder/CLAUDE.md's deadline bullet changed. §2: one
  basetobase/CLAUDE.md bullet, one sentence changed there, and one
  dashboard/CLAUDE.md bullet extended.
- Applies: these three files only.
- Tests: None, because no test reads these files.
- Sources: CLAUDE.md:27, :32, forwarder/CLAUDE.md:7, :12,
  dashboard/CLAUDE.md:5.

## API contract

None for `api/v1/openapi.yml`, because Base to Base's routes are not in
it (CLAUDE.md:33, its Hono sub-apps). The internal agent routes change:

**`/agent/failure` body** (in dispatch/src/routes/agent.ts)
- Is: `{ run_id, agent_id, nonce, reason, usageLimit?: { resetsAt:
  number | null, session?: { id, dir } } }`.
- Inputs, checked in the route before `RunDO.failure`, so a malformed
  body is 400 before any 403 or 410:
  - `usageLimit` absent → today's path.
  - `usageLimit` present but not a plain object (`null`, an array, a
    string) → 400 `usageLimit must be an object`.
  - `resetsAt` absent (`{}`), or neither `null` nor a finite number (a
    string, `true`) → 400 `usageLimit.resetsAt must be a number or null`.
    Zero, negative and huge finite numbers pass the route;
    **onUsageLimit** treats them (step 2).
  - `session` present but `id` not matching `SESSION_ID` or `dir` not
    matching `SESSION_DIR` (both in **Session id**)
    → 400
    `usageLimit.session is invalid`.
- Does: passes `usageLimit` to `RunDO.failure`, which calls
  **onUsageLimit** instead of `onFailure`.
- Fails:
  - 403 and 410 as today (do.ts:272-280).
  - A 403 on the forwarder's retry of a report that landed: see
    "Failure and rollback".
- Bounds: the body stays under `JSON_MAX_BYTES`; `reason` is still cut
  to `FAILURE_REASON_MAX` (agent.ts:18, :90).
- Applies: forwarder reports only. The workflow's failure step sends no
  `usageLimit` (basetobase-agent.yml:110).
- Tests: A1.
- Sources: agent.ts:18, :86-95; do.ts:164-169, :272-280.

**Session routes** (in dispatch/src/routes/agent.ts)
- Is: `PUT /agent/session` and `GET /agent/session`, identified by
  query as `PUT /agent/transcript` is (agent.ts:97-110). Stored in the
  `TRANSCRIPTS` Workers KV namespace (wrangler.jsonc:31-35) at
  `sessionKey(runId, agentId)` = `sessions/<runId>/<agentId>.jsonl.gz`,
  with `SESSION_TTL_SECONDS` = 86 400 (1 day). `sessionKey` is exported
  from dispatch/src/runs/index.ts beside `runStub` (runs/index.ts:27).
  The routes already import `runStub` from it (routes/agent.ts:7), and
  RunDO `summaryOf` and `upsertRun` (do.ts:18), so neither gains a new
  module edge, and the PUT, the GET and **Session drop** build one key. It
  stays out of shared/, as `SESSION_TTL_SECONDS` does: only Dispatch
  reads it.
- Inputs: the job's run id, agent id and nonce; the PUT's body and its
  `Content-Length`.
- Does:
  - PUT:
    1. `checkNonce` (do.ts:96-100); a wrong nonce → 403.
    2. `Content-Length` missing, or not a whole number → 411 `length
       required`. Above `SESSION_MAX_BYTES` → 413, as the transcript
       route answers past its cap. Both come before any byte is read.
    3. Stores the body through a fixed-length stream, in a small store
       step that A2 calls directly: `const { readable, writable } = new
       FixedLengthStream(length)`; the request body is piped into
       `writable`; `TRANSCRIPTS.put(key, readable, { expirationTtl })`.
       KV is then given a stream of known length. A body longer or
       shorter than its header errors the stream, so the put rejects and
       nothing is stored. The store step takes `kv` as a parameter and
       awaits the pipe and the put together. A rejected pipe is a body
       that disagreed with its length: it becomes `reject(400, "body
       length does not match Content-Length")` (request.ts:6-8). A put
       that rejects after a whole pipe is KV's own error (a full
       namespace, an outage): it propagates, and Dispatch answers 500,
       as for any unhandled error today (dispatch/src/index.ts sets no
       `onError`).
    4. 204.
  - GET: a new `RunDO.sessionReadable(agentId, nonce): Promise<"ok" |
    "none" | "forbidden" | Gone>`. It is `admit` (do.ts:272-280) plus
    the **Resume store**: `"ok"` only for the live agent's current nonce
    while the store has an entry for it. `"ok"` →
    `TRANSCRIPTS.get(key, "stream")` as 200, or 404 when KV has nothing;
    `"none"` → 404; `"forbidden"` → 403; gone → 410, as `admit` answers
    elsewhere.
- Fails: 403 for a wrong nonce; 411 with no length; 413 past the cap;
  400 for a body that does not match its length; 500 when KV fails. The
  forwarder treats each as a failed save (**Session save**, Fails).
- Bounds: one object per agent, overwritten by the next save, and
  deleted when its **Resume store** entry goes (**Session drop**), or a
  day later. A day covers the longest wait, `MAX_HOLD_MS` (6 h), plus
  `JOB_START_MS` (30 min). The Worker holds no bundle whole: the PUT
  passes it through the fixed-length stream and the GET streams it out
  (see **Scaling**, Session traffic).
- Applies: the forwarder only. The key starts `sessions/`, so the
  owner's transcript route, which reads `runs/<id>/<agentId>.jsonl`
  (routes/api.ts:88-95), cannot reach it.
- Why two routes beside the transcript's, not one: the PUT answers a
  stopped run as the transcript's does, but the GET must not (see
  Decisions).
- Tests: A2.
- Sources: agent.ts:13-16, :97-110; do.ts:96-100, :272-280;
  request.ts:10-34; routes/api.ts:88-95; wrangler.jsonc:31-35;
  worker-configuration.d.ts:1946 (KV `put` takes a `ReadableStream`),
  :2647-2649 (`FixedLengthStream`).
  - Cloudflare documents `FixedLengthStream` as a stream that errors
    when too many or too few bytes are written through it, and whose
    length is used as the body's `Content-Length` in place of chunked
    encoding
    (https://developers.cloudflare.com/workers/runtime-apis/streams/transformstream/).
  - R2 refuses a stream of unknown length with "Provided readable
    stream must have a known length (request/response body or readable
    half of FixedLengthStream)"
    (https://www.answeroverflow.com/m/1338991073011433502 and
    https://workers-sdk-reports.lrapoport-project.workers.dev/issue/4247).
  - No source found says whether KV does, so the length is made known
    either way.
  - All three were read as search result summaries on 2026-12-03; the
    pages themselves could not be fetched from this session.
  - KV is eventually consistent: "a fresh upload can 404 elsewhere for
    ~60 s" (basetobase/CLAUDE.md:13). The release comes at least
    `HOLD_MARGIN_MS` (2 min) after the PUT, so the GET is past that
    window. A miss still only starts the review fresh.

**Brief resume** (in shared/src/types.ts and dispatch/src/run/machine.ts, `briefOf`)
- Is: `AgentBrief` (types.ts:135-144) gains `resume?: { id: string; dir:
  string }`.
- Inputs: the agent's entry in the **Resume store** (see **Hold fields**).
- Does: `briefOf` (machine.ts:577) adds it while the store has the
  agent.
- Fails: None, because absent means a fresh start.
- Bounds: two short strings.
- Applies: the jobs of a released agent until that agent's first events
  report. The entry is:
  - set or replaced by **onUsageLimit** (step 6), and removed there by
    a hold with no session;
  - removed by `onEvents` (machine.ts:162-182) at the agent's first
    report with events, so a brief retried before then (run.ts:75), or
    a GitHub re-run of a job that never started, still resumes;
  - removed wherever the agent becomes terminal: in `failed()`
    (machine.ts:678-683), which every failure goes through, `onFailure`'s
    and `onTick`'s alike (machine.ts:226, :242-264); in `onVerdict`
    (machine.ts:205); and in `halted()` (machine.ts:656-667), which every
    stop goes through;
  - removed by `retryAgents`, so an owner retry after a failed release
    starts fresh.
  Each removal of an entry that existed deletes its bundle (see
  **Session drop**).
- Tests: M5, M6, M11, M12, D2, D4, D5.

**Session drop** (in dispatch/src/run/machine.ts and do.ts)
- Is: a new effect `{ type: "dropSession"; agentId: string }` beside
  `cancel` (machine.ts:55-61).
- Inputs: an agent whose **Resume store** entry a transition removes.
- Does: every transition that removes an entry (see **Brief resume**,
  Applies) emits it once for that agent. A replaced entry emits none,
  since the next PUT overwrote the same key. RunDO's `execute`
  (do.ts:374-402) runs it as it runs `cancel` (do.ts:448-457):
  `this.env.TRANSCRIPTS.delete(sessionKey(runId, agentId))`, best effort
  and never retried, a failure logged with `console.error`.
  RunDO is the first Dispatch code outside the routes to touch KV
  (today: routes/agent.ts:104 and routes/api.ts:90). It
  must be: entries are also removed by the alarm's `onTick` and by
  stops from the reconcile cron (basetobase/CLAUDE.md, the reconcile
  cron bullet), which have no route to hand a key to.
- Fails: a failed delete leaves the object to its `SESSION_TTL_SECONDS`
  expiry.
- Bounds: one KV delete per removed entry, so at most one per hold.
- Applies: every removal: a hold with no session, the released job's
  first events report, a failure, a verdict, a stop or landing, and an
  owner retry.
- Tests: M13, D6, D7.
- Sources: machine.ts:55-61; do.ts:374-402, :448-457; routes/agent.ts:104;
  routes/api.ts:90.
- Sources: types.ts:135-144; machine.ts:162-182, :205, :226, :242-264,
  :577, :656-683; run.ts:75.

## Data model and migrations

None, because the hold and the re-run claim live in the run's Durable
Object state, with no D1 table or column. A run stored by the version
serving before reads the new fields as absent.

**Hold fields** (in shared/src/types.ts and dispatch/src/run/machine.ts)
- Is:
  - On `AgentSnapshot`: `holdUntil?: number` (epoch ms), set while the
    agent waits out a usage limit, and `usageHolds?: number`, the holds
    this agent has had in this run.
  - On `RunState`, beside `nonces`, which no socket sees: the **Resume
    store**, `resumes?: Record<agentId, { id: string; dir: string }>`.
    It stays out of `snapshotOf`, since a session id is a handle to the
    stored session.
  - On `RunState` too, for §2's **Re-run claim**: `rerunClaimedAt?:
    number` (epoch ms), a re-run of this run's PR in flight, or the
    last one that started, and
    `rerunRefusal?: { at: number; sentence: string }`, the last GitHub
    re-run refused, which an in-progress check prints. Neither is on
    the snapshot.
- Inputs: None, because only **onUsageLimit** and the **Hold release**
  write them.
- Does: `snapshotOf` passes agents whole (machine.ts:571), so dashboard
  sockets see `holdUntil` and `usageHolds`. The card reads only status,
  retries and summary (PatrolCards.tsx:32-51). §2's re-run question reads
  `holdUntil` (**Re-run button**, step 2); nothing reads `usageHolds`.
  They sit with the agent's other clocks, `dispatchedAt`, `briefedAt`
  and `retriedAt`, already on the snapshot (types.ts:64-77); see
  Decisions.
- Fails: None, because absent means not held.
- Bounds: two numbers per agent; one small object per held agent.
- Applies: sweep agents of an open run. `usageHolds` lives for the run:
  the owner's retry keeps it (owner ruling 2026-12-03), and a re-run is
  a new run that starts at 0.
- Tests: M1, M5, M7.
- Sources: types.ts:58-77; machine.ts:571.

**RunDO.failure** (in dispatch/src/run/do.ts)
- Is: `failure(agentId, nonce, reason, jobUrl?, usageLimit?)`.
- Inputs: `usageLimit` as the route checked it, or none.
- Does: after `admit` (do.ts:165-166), calls **onUsageLimit** with
  `() => crypto.randomUUID()`, as `retry()` passes a nonce source
  (do.ts:192). With no `usageLimit`, calls `onFailure` as today.
- Fails: 403 and 410 from `admit`, as today (do.ts:272-280).
- Bounds: None, because it adds one branch.
- Applies: `/agent/failure` only.
- Tests: A1, D1.
- Sources: do.ts:164-169, :192, :272-280.

**Event stride** (in dispatch/src/run/do.ts, `events`)
- Is: events log at `seq + (retries + usageHolds) × RETRY_SEQ_STRIDE`
  in place of `seq + retries × RETRY_SEQ_STRIDE` (do.ts:129).
- Inputs: the admitted agent's `retries` and `usageHolds`.
- Does: gives each job of an agent its own seq range. Both counts only
  grow within a run, so their sum is new for every job. Without it, the
  released job's events would collide with the held job's and be dropped
  by `INSERT OR IGNORE`.
- Fails: None, because it is arithmetic.
- Bounds: `MAX_USAGE_HOLDS` more strides per agent.
- Applies: every event report.
- Tests: D2.
- Sources: do.ts:60, :125-135.

## Elements of §2

**Re-run route** (in dispatch/src/routes/api.ts)
- Is: `POST /api/runs/:id/rerun`, the dashboard's door to **rerunPr**.
  202 `{ runId }`; 404 `not found`; 409 with a sentence; 502 when GitHub
  cannot be read.
- Inputs: the run id in the path. The owner's session and the same
  `Origin` as every mutating `/api/*` call (routes/api.ts:30-34). No
  body.
- Does:
  1. `runStub(id).view()`, as `GET /runs/:id` (routes/api.ts:42-46);
     none → 404. Its PR's repo and number. Any run of the PR is
     accepted, open, stopped or landed: the new run is on the PR's head
     either way.
  2. `rerunPr(env, repo, prNumber, "dashboard", client)`, where `client`
     makes the GitHub client as the cron does (cron.ts:22-23):
     `repoInstallationId(githubApp(env), repo)` (github/client.ts:189)
     inside `fromGitHub(READ_FAILED, …)` (pr.ts:213), then
     `githubClient(env, installationId)`.
  3. Answers 202 `{ runId }`, or 409 with `rerunSentence(result)`
     (pr.ts, beside **rerunPr**), the one wording both doors use:
     - `refused: "gap"` → "a run started <n> s ago; re-run after <m> s";
     - `refused: "starting"` → "another re-run of this PR is starting;
       reload in a few seconds";
     - `refused: "unfinished"` (GitHub's door only) → "a patroller is
       still working or waiting; re-run from the dashboard, which asks
       first";
     - `stale` → "the PR is closed or its head moved; reload";
     - `draft` → "the PR is a draft";
     - `base` → "the PR is not into the default branch";
     - `unpatrolled` and `author` → "this PR is not patrolled".
     Dispatch writes the sentences, as it does for retry and bypass,
     whose refusals the button shows as they come.
- Fails:
  - A `GitHubFailure` from **rerunPr** → 502 `{ error: what,
    github_status? }`, the webhook's body (routes/github.ts:58-77).
    `what` is, for example, `could not read the pull request from
    GitHub`. The body carries GitHub's status alone, never the failure's
    message, which can quote more than the client's status-and-path rule
    allows. `githubStatus` moves from routes/github.ts:74-77 to pr.ts
    beside `explain`, exported for both routes. The route logs
    `rerun: <repo>#<n>: <explain(error)>`, as the webhook logs its own.
    Nothing has started. The button reads `Could not re-run: <what>`.
  - A failure after the new run starts still answers 202 `{runId}`
    (**rerunPr**, Fails): the new run exists, and a 502 would invite a
    second re-run.
- Bounds: as **rerunPr**.
- Applies: a PR that is open, ready and into the default branch.
- Tests: R1, R2, R3, R4, R5, R6, R7, R8, R9, W3.
- Sources: routes/api.ts:30-46, :65-84; routes/github.ts:58-77;
  cron.ts:22-23; github/client.ts:189; pr.ts:213.

**rerunPr** (in dispatch/src/reconcile/pr.ts, beside `startPr`)
- Is: `rerunPr(env: Env, repo: string, prNumber: number, door:
  "dashboard" | "github", client: () => Promise<GitHubClient>):
  Promise<Rerun>`, where `Rerun` is `Started` (pr.ts:37-39), `{ refused:
  "gap"; agoS: number; waitS: number }`, `{ refused: "starting" }` or
  `{ refused: "unfinished" }`. `door` names the caller; GitHub's gets
  two rules from it, the claim's finished-only test (step 2) and the
  note on a refusal (step 6). The one re-run both doors call, the
  dashboard's **Re-run route** and **GitHub re-run**, so a re-run from
  either is the same run in both places.
- Inputs: a PR of `env.REPO`. `client` makes the GitHub client, and is
  called only once the gap and the claim have passed, so a refused
  re-run reads nothing from GitHub.
- Does:
  1. **The gap.** `findPrRuns` (index.ts:137), every run of the PR in
     any state, and among them the PR's speaking run, by
     `speakingRun`: the newest open, else the newest landed, else the
     newest (basetobase/CLAUDE.md:39). `prRuns` does not order them
     (index.ts:174-188). `speakingRun` and `newestRun` move from
     dashboard/src/pages/RunsList.tsx:33-50 to shared/src/runs.ts (new),
     typed over `{ status: RunStatus; createdAt: number }`, which both
     `RunSummary` and `IndexedRun` (index.ts:19-25) have, so the
     dashboard and Dispatch pick the same run. `newestRun` keeps its tie
     rule, the one listed first (RunsList.tsx:33-39, and its test), so
     two runs of one PR started in the same millisecond may differ
     between the two lists; nothing else can. One created within
     `RERUN_GAP_MS` (2 min, in machine.ts beside the **Hold constants**,
     which pr.ts already imports from, pr.ts:12) → `{ refused: "gap" }`
     with its age and the seconds left. It reads every state, so a run that
     already stopped or swept inside the gap counts too, and a push's
     run counts as a re-run's does.
  2. **The claim.** The speaking run takes the claim:
     `runStub(id).claimRerun(door === "github")` (**Re-run claim**),
     which answers the time it stored, or a refusal, returned as is. A
     PR with no run (an unpatrolled PR's neutral check), or whose run
     answers `null`, has nothing to claim and goes on: a second start
     there posts a second neutral check, and spends no usage. Two
     requests that both passed step 1, through either door, claim on
     the same run, since neither has started one yet; RunDO takes them
     one at a time, so one wins and the other is refused `starting`.
     When steps 3 to 5 end with no run started, by a refusal or a thrown
     `GitHubFailure`, a `finally` calls `runStub(id).releaseRerun(at)`,
     so the owner can try again at once after fixing the cause (marking
     the PR ready, say). A release that fails is logged, `re-running
     <repo>#<n>: could not release the claim: <explain(error)>`, in the
     form of pr.ts:174, and the claim lapses after `RERUN_GAP_MS`. A claim whose re-run started is kept:
     by then the new run's age holds later requests at step 1.
  3. `pullRefOf(github, repo, prNumber): Promise<{ ref: PullRequestRef;
     pull: OpenPull } | undefined>` (new, pr.ts): `listOpenPulls`
     (github/client.ts:131) inside `fromGitHub(READ_FAILED, …)`, the
     entry with the PR's number, and the now-exported `refOf`
     (cron.ts:68-83).
     - `undefined` means the PR is not among the open PRs →
       `{ ignored: "stale" }`.
     - A GitHub error is thrown as a `GitHubFailure`, never returned as
       `undefined`.
  4. **Whose PR.** `pull` must be one the webhook would start a run for:
     authored by `OWNER_LOGIN` or `REFRESH_AUTHOR`, with its head in this
     repo. That is the author-and-fork half of cron.ts's `patrolled`
     (cron.ts:57-66), exported as one predicate that `patrolled` also
     reads. Else `{ ignored: "author" }`. The dashboard's door reaches
     only PRs that have a run; this guards **GitHub re-run**, whose
     payload names PRs by their head.
  5. `startPr(env, github, ref, true)`, with the same client: the
     existing `retarget` parameter (pr.ts:118), which skips the
     duplicate check (pr.ts:130-133), so it never answers `duplicate`.
     `reconcileAfter` keeps the newest open run on the head, stops the
     rest as `superseded by <sha7>` (pr.ts:242-253), and has the kept
     run repost its check (pr.ts:94-108). Returns what `startPr`
     returns.
  6. **The note**, for GitHub's door only: a `gap` or `unfinished`
     refusal calls `runStub(speaking).noteRerunRefused(rerunSentence(
     result))` (**Re-run claim**, step 5), so the check says why the
     click did nothing (**GitHub re-run**, step 5). `starting` gets no
     note: the re-run in flight posts its own check, and a note could
     land on the run it replaces after the new run's check. A note that
     fails is logged, `re-running <repo>#<n>: could not note the
     refusal: <explain(error)>`, and the refusal is returned all the
     same.
- Fails:
  - A `GitHubFailure` from step 3 or 5, before any run starts, is
    thrown to the door that called, after the `finally` has released
    the claim (step 2), so a second try goes ahead.
  - **A failure after the new run starts** leaves the old run open until
    the next cron tick reconciles the PR, as `reconcileAfter` does for a
    push today (pr.ts:163-178): at most 5 min (basetobase/CLAUDE.md:25).
    - `rerunPr` still returns the `runId`: the new run exists.
    - In that window the old run still shows retry and re-run, and an
      owner retry there reposts the old run's check.
    - The tick then stops the old run, and the kept run reposts its own
      check (`repostCheck`, pr.ts:94-108), so the newest check is the
      open run's again (R4).
  - **Two requests at once**, through either door, start one run: the
    claim (step 2) lets one through, and the other is refused
    `starting`. GitHub may send two deliveries for
    one click (**GitHub re-run**, Inputs), and each extra start would
    spend a review of the owner's usage, so the gap is no longer only a
    check (Decisions).
- Bounds: one start per `RERUN_GAP_MS` per PR. Each start makes four GitHub reads (`listOpenPulls`, then
  `startPr`'s `pullState` and `listPullFiles`, then `reconcileAfter`'s
  `pullState`) plus the installation lookup and the check write.
  `listOpenPulls` reads one page of `PULLS_PER_PAGE` = 100
  (github/client.ts:74); the most PRs open at once has been 7 (see
  Scaling).
- Applies: both doors.
- Tests: R1, R2, R4, R5, R7, R8, R9, P1, W2, W3, W4, W6, S6.
- Sources: cron.ts:57-83; github/client.ts:74, :131; index.ts:19-25,
  :137, :174-188; pr.ts:22, :37-43, :94-178, :205-213, :242-253;
  basetobase/CLAUDE.md:25, :28.

**Re-run claim** (in dispatch/src/run/machine.ts and dispatch/src/run/do.ts)
- Is:
  - `claimRerun(s: RunState, now: number, finishedOnly: boolean):
    Transition`, `rerunRefusalOf(s, now, finishedOnly)`, the reason it
    would refuse, and `releaseRerun(s: RunState, at: number):
    Transition`, in machine.ts beside `bypassDesign`;
  - `noteRerunRefused(s: RunState, sentence: string, now: number):
    Transition`, beside `askCheckRepost` (machine.ts:452-455);
  - `RunDO.claimRerun(finishedOnly)`, `RunDO.releaseRerun(at)` and
    `RunDO.noteRerunRefused(sentence)`, shaped as `RunDO.bypassDesign`
    and `RunDO.repostCheck` (do.ts:196-218).
- Inputs: the run's state; `finishedOnly` is true for GitHub's door.
  `RERUN_GAP_MS` (2 min) is declared here, beside the **Hold
  constants**, and pr.ts reads it from here (pr.ts:12 already imports
  machine.ts).
- Does:
  1. `rerunRefusalOf`: `rerunClaimedAt` within `RERUN_GAP_MS` of `now`
     → `{ refused: "starting" }`; else, with `finishedOnly`, an open run (`on_the_hill` or
     `swept`) with an agent not terminal (not `clear`, `hazards`,
     `error` or `stopped`: so `queued`, held, `dispatched`, `running`
     or `stalled`) → `{ refused: "unfinished" }`; else nothing.
  2. `claimRerun`: unchanged when `rerunRefusalOf` gives a reason; else
     `rerunClaimedAt: now`, with no effect. Any run status may be
     claimed, since the dashboard re-runs a stopped run's PR too.
  3. `RunDO.claimRerun` runs it through `step` (do.ts:284-290), keeping
     `rerunRefusalOf`'s answer from the same state and `now` as
     `bypassDesign` keeps its own (do.ts:198-207), and answers `{
     claimedAt: now }`, the reason, or `null` for a run that never
     started, which **rerunPr** treats as no run.
     - **Why two claims cannot both win.** `step` awaits
       `retryPending` before its `load` (do.ts:285), and that can wait
       on D1, the lobby or GitHub (do.ts:328-365), so a second call can
       enter `step` meanwhile. Each call's own `load`, transition and
       `storage.put` hold no other await: the transition is pure and
       `commit`'s first await is the `put` (do.ts:294-300). A Durable
       Object delivers no other event, a fetch's answer included, while
       its code runs or a storage call is pending, so whichever call
       loads first has stored its claim before the other's `load`. Two
       continuations could share one turn only by awaiting one promise,
       and the one shared wait, the check queue, lets in one caller:
       `retryCheck` returns at once while `checksOwed` is above 0
       (do.ts:355-357).
  4. `releaseRerun`: `rerunClaimedAt` equal to `at` → removed; else
     unchanged, so a release never clears a later claim. No effect.
  5. `noteRerunRefused`, for an open run only (else unchanged, as
     `askCheckRepost`): `rerunRefusal: { at: now, sentence }`, and a
     check repost asked as `askCheckRepost` asks it. `checkRunOf`
     (machine.ts:490ff) puts `Re-run from GitHub refused at
     <formatUtcMinute(at)>: <sentence>` above the summary
     (`checkSummary`, machine.ts:769-780) on an in-progress check only,
     its `pending` case. The check that concludes the sweep, and any
     after it, leaves the line out, so a finished check never carries a
     sentence that is no longer true. A refusal on a swept run still
     reposts its check, which takes the suite out of `queued`, without
     the line. Both refusals nearly always meet an in-progress check:
     `unfinished` needs an agent not done, and `gap` a run under 2 min
     old.
- Fails: None, because all three are pure transitions on stored state;
  a failed RunDO call is **rerunPr**'s (step 2 and step 6).
- Bounds: one stored number and one short note per run.
- Applies: `claimRerun` and `releaseRerun` to every re-run that has a
  run to claim on; `noteRerunRefused` to GitHub's door only
  (**rerunPr**, step 6).
- Tests: M14, M15, M16, D8.
- Sources: machine.ts:30-50, :452-455, :490-530, :769-780;
  do.ts:196-218, :251-253, :284-303, :328-372.

**GitHub re-run** (in dispatch/src/github/webhook.ts and dispatch/src/routes/github.ts)
- Is: a `Trigger` kind `{ kind: "rerun"; repo: string; prNumbers:
  number[]; installationId: number }` (webhook.ts:22-26) and its case in
  the webhook route (routes/github.ts:31-50). `Identity`
  (webhook.ts:28-31) gains `appId` and `checkName`, which the route
  fills from `env.GITHUB_APP_ID` and `CHECK_NAME` (machine.ts:28), so
  webhook.ts imports nothing from run/ (machine.ts already imports
  webhook.ts's `PullRequestRef`, machine.ts:21). `RERUN_PRS_MAX` = 3 is
  declared in webhook.ts beside `Trigger`, and `toTrigger` applies it.
- Inputs: a signed delivery (routes/github.ts:23-26) of:
  - `check_run` with `action` `rerequested`: someone asked to re-run a
    check run;
  - `check_suite` with `action` `rerequested`: someone asked to re-run a
    check suite's runs.
  GitHub sends both, unasked, to an App with write access to checks, and
  only to the App whose check it is (Sources). The App writes the check
  (`createCheckRun`, github/client.ts:161), so these deliveries reach
  Dispatch today, which answers `{"ignored":"event"}` (webhook.ts:62-63).
  No App setting changes. Whether one click sends one of them or both is
  not known here; **rerunPr**'s claim makes either case one run.
- Does:
  1. `toTrigger` reads, for either event, in this order:
     - `action` `rerequested`, else `ignore("action")`;
     - `repository.full_name` equal to `REPO`, else `ignore("repo")`;
     - the check's or the suite's `app.id`, as a string, equal to
       `appId`, else `ignore("app")`;
     - for a `check_run`, its `name` equal to `checkName`, else
       `ignore("check")`;
     - `sender.login` equal to `OWNER_LOGIN`, else `ignore("sender")`,
       so GitHub's door has the dashboard's one caller;
     - `installation.id`.
  2. The PRs: the check's or the suite's `pull_requests`, which GitHub
     fills with the PRs in this repo whose head matches the check's
     (Sources), keeping those whose `base.ref` is
     `repository.default_branch`, the only PRs Base to Base patrols
     (basetobase/CLAUDE.md, the Review gate bullet), and at most
     `RERUN_PRS_MAX` = 3 of them. None → `ignore("no PR")`.
  3. A missing or mistyped field → `ignore("payload")`, as for
     `pull_request` (webhook.ts:64-69).
  4. The route calls `rerunPr(env, repo, n, "github", client)` for each
     PR in turn, and logs `rerun from GitHub: <repo>#<n>: <result>`.
     `client` gives every call one `listingOnce(githubClient(env,
     installationId))`. `listingOnce` (new, pr.ts, beside `pullRefOf`)
     returns a copy of the client, a plain object
     (github/client.ts:104), whose `listOpenPulls` keeps its first
     promise for the copy's life, so a delivery reads the PR list once
     however many PRs it names. A later PR in the delivery takes its
     ref from that list; `startPr`'s own fresh `pullState` (pr.ts:121)
     still reads the PR as it is, and a head that moved meanwhile is
     `stale`, as today. It answers 202
     `{ reruns }` when one started, else 200 `{ reruns }`, each entry
     `{ prNumber, runId }`, `{ prNumber, refused }` or `{ prNumber,
     ignored }`, for the App's delivery log.
  5. **What GitHub then shows.** Re-requesting a check run puts its
     check suite back to `queued` and leaves the check run as it was
     (Sources). The new run posts a new check run on the head, the newest
     of its name, which GitHub reads (basetobase/CLAUDE.md, the Newest
     check wins bullet), and the old run stops, so GitHub and the
     dashboard show the same run. On a refusal:
     - `gap` and `unfinished`: **rerunPr** notes it on the speaking run
       (step 6). When that run is open, its check is posted again as it
       was, opening with `Re-run from GitHub refused at <time>:
       <sentence>` while it is in progress (**Re-run claim**, step 5),
       and the new check run takes the suite out of `queued`. When
       it is not, nothing is posted (Decisions): GitHub lists only open
       PRs in a check's `pull_requests` (Sources), so this is a draft
       PR whose runs the draft stopped. `unfinished` needs an open run,
       so it always posts;
     - `starting`: the re-run in flight posts its own check;
     - `stale`: the check is on a head the PR has left;
     - `draft` and `base`: `startPr`'s `passOver` reconciles the PR
       (pr.ts:123-126);
     - `unpatrolled`: `startPr` posts the neutral check again on the
       head (pr.ts:145-147);
     - `author`: not a PR Base to Base patrols.
     A click `toTrigger` ignores leaves the suite `queued`, as every
     click does today.
- Fails: a `GitHubFailure` → 502 for the delivery, as `withGitHub` does
  (routes/github.ts:58-72); PRs after it in the list are not tried, and
  a run already started stands. GitHub does not redeliver a failed
  delivery (basetobase/CLAUDE.md, the Reconcile cron bullet), so that
  click is lost; the owner clicks again or re-runs from the dashboard.
- Bounds: `RERUN_PRS_MAX` calls of **rerunPr** per delivery, which read
  `listOpenPulls` once between them, then per started PR `startPr`'s
  `pullState` and `listPullFiles`, `reconcileAfter`'s `pullState` and
  the check write; no installation lookup, since the payload carries
  the installation. A refusal costs at most one claim call and, for
  `gap` or `unfinished`, one note and its check write. The gap and the claim hold this door
  to one start per PR per `RERUN_GAP_MS`, shared with the dashboard's.
  A delivery of any other action (`created`, `completed`, `requested`,
  `requested_action`) returns before any read, as it does today.
- Applies: the Base to Base check and its suite in this repo; never
  another App's check, nor an Actions job's.
- Tests: W1, W2, W3, W4, W5.
- Sources: webhook.ts:22-31, :62-69; machine.ts:21, :28;
  routes/github.ts:23-77; github/client.ts:161; setup-lib.ts:32, :37;
  pr.ts:123-126, :145-147. GitHub's webhook and REST descriptions, read 2026-12-03 from the
  npm packages `@octokit/openapi-webhooks-types` 12.2.0 and
  `@octokit/openapi-types` 29.0.1, which carry GitHub's OpenAPI
  descriptions (docs.github.com is not reachable from where this design
  was written):
  - `check_run` `rerequested`: "Someone requested to re-run a check run.
    Only the GitHub App that someone requests to re-run the check will
    receive the `rerequested` payload."
  - `check_run`: "To receive the `rerequested` and `requested_action`
    event types, the app must have at least write-level access for the
    "Checks" permission. GitHub Apps with write-level access for the
    "Checks" permission are automatically subscribed to this webhook
    event." `check_suite` says the same of its `requested` and
    `rerequested`.
  - Rerequest a check run: "When a check run is `rerequested`, the
    `status` of the check suite it belongs to is reset to `queued` and
    the `conclusion` is cleared. The check run itself is not updated."
  - `check_run`'s `pull_requests`: "Pull requests that are open with a
    `head_sha` or `head_branch` that matches the check. The returned
    pull requests do not necessarily indicate pull requests that
    triggered the check."
  - `check_suite`'s `pull_requests`: "A pull request matches a check
    suite if they have the same `head_sha` and `head_branch`. When the
    check suite's `head_branch` is in a forked repository it will be
    `null` and the `pull_requests` array will be empty."
  - That GitHub shows "Re-run" beside every failing App check run, and
    no API hides it: https://github.com/orgs/community/discussions/84929
    (January 2024). Whether it shows one beside an in-progress check is
    not known here, and nothing in this design depends on it.

**post returns the body** (in dashboard/src/api.ts)
- Is: `post(path): Promise<unknown>`: the parsed JSON body of a 2xx, or
  `null` when it has none.
- Inputs: as today.
- Does: as today, then returns the body. Existing callers ignore it.
- Fails: as today: `SignedOutError` on 401, an `Error` with Dispatch's
  reason otherwise (dashboard api.ts:27-31).
- Bounds: None, because it reads a body already sent.
- Applies: every `ActionButton`.
- Tests: U2.
- Sources: dashboard api.ts:25-32.

**Re-run button** (in dashboard/src/components/StepDetail.tsx and ActionButton.tsx)
- Is: an `ActionButton` in the sweep step's actions: label
  `Re-run the whole patrol`, busy `Starting…`, failure `Could not
  re-run:`, path `/api/runs/${run.id}/rerun`. `ActionButton` gains
  `confirm?: { text: string; label: string }`, `onConfirming?: (open:
  boolean) => void`, `onDone?: (body: unknown) => void` and
  `available?: boolean` (default `true`, so retry and bypass are
  unchanged).
- Inputs: the run snapshot.
- Does:
  1. Shown when `rerunnable(run)`: the sweep step of a run that is
     `on_the_hill` or `swept`. A small predicate beside `retryable` and
     `bypassable` (dashboard/CLAUDE.md:5). The actions row renders when
     `failed.length > 0 || canBypass || canRerun || rerunTouched`
     (StepDetail.tsx:155 gains the last two; `rerunTouched`, step 5),
     in the order retry, re-run, bypass: the emergency bypass stays last.
     The run page opens on the step the run is on, else its last done
     step (`defaultStep`, dashboard/src/pages/RunView.tsx:24-28), which
     for an open run with a sweep is the sweep step, so the button is
     where the owner lands.
  2. **Every click asks first**, inline. The click reads `confirm` once
     and keeps it in the row's state, so the text and label stay as the
     owner read them while the row is open. Dispatch acts on the run as
     it finds it, and its refusals say what changed. While asking:
     - the row holds the `confirm.text` as a `<p className="hint
       action-confirm">` across its full width, then a `.btn` with
       `confirm.label`, then a `.btn` `Cancel`. `.action-confirm` is one
       new rule beside `.action-refused` (theme.css:1016-1021):
       `flex-basis: 100%` and `margin: 0`, keeping `.hint`'s muted color
       (theme.css:151-154), since `.action-refused`'s `--bad` color would
       read as an error;
     - retry and bypass are hidden, so the row holds only the question
       and its two answers. StepDetail keeps a `rerunConfirming` flag,
       set through `onConfirming`: true from the click until Cancel,
       Escape or a refusal closes the row;
     - focus moves to the confirming button, whose `aria-describedby`
       names the hint, so a screen reader reads the question with it;
     - Cancel, or Escape with focus in the row, closes it. The original
       button returns, focused.
     The text counts the agents not terminal (not `clear`, `hazards`,
     `error` or `stopped`: so `queued`, held, `dispatched`, `running` or
     `stalled`):
     - one: "Stop the patroller not yet finished and review the PR again
       from its current head?";
     - more: "Stop the <n> patrollers not yet finished and review the PR
       again from its current head?";
     - none: "Replace this run's verdicts with a fresh review of the
       PR's current head?".
     An agent is held when it is `queued` with `holdUntil` set (**Hold
     fields**). When any of them is held, a second sentence follows: "The usage
     limit holds <who> until <time>, so a new run would likely wait
     too." `<who>` is `it` when one agent is unfinished, `all of them`
     when every unfinished agent is held, else `<k> of them`. `<time>` is
     the earliest `holdUntil` among them, through `formatUtcMinute`
     (shared/src/format.ts). The label is `Stop and re-run` while any
     agent is unfinished, else `Replace and re-run`.
  3. On confirm: the confirming button goes busy (`Starting…`) and is
     `disabled`, as every `ActionButton` is while sending
     (ActionButton.tsx:34-36); Cancel is `disabled` too, with the
     `.btn:disabled` look (theme.css:436-440), and Escape is ignored, so
     a request in flight cannot be cancelled into a second one. A browser
     may drop focus from the disabled button for that moment, as it does
     for retry today; the outcome then places it: a page load on success,
     the re-run button on a refusal (step 4). It posts, then `onDone`
     opens `/runs/<runId>` with `navigateTo` (dashboard
     api.ts:34-36), a full page load, so focus starts at the top of the
     new run's page as on any load. A 202 whose body has no string
     `runId` opens `/`, which follows the PR's newest speaking run
     (basetobase/CLAUDE.md, the runs list bullet).
  4. **A refusal** closes the row. On a run still open, the original
     button returns, enabled and focused, since the confirming button
     that held focus has left the page (on a run that stopped
     meanwhile, step 5's last bullet). `Could not re-run: <Dispatch's sentence>` shows under it
     with `role="alert"`, as retry and bypass show theirs
     (ActionButton.tsx:39-42). Retry and bypass show again.
  5. **The row outlives the socket.** While `rerunConfirming` is set,
     StepDetail renders the re-run action whatever `rerunnable(run)`
     says:
     - The re-run's own start stops this run (**rerunPr**, step 5),
       and the socket can say so before the 202 arrives. The busy button
       stays on the page, and `onDone` then opens the new run.
     - A run stopped by anything else while the row is open keeps the
       row too. Confirming posts, and Dispatch answers for the run as it
       is then, since it accepts a stopped run's id (**Re-run route**,
       step 1).
     - **A refusal on a run that stopped meanwhile still shows.**
       StepDetail holds a `rerunTouched` flag, set at the first click.
       StepDetail is keyed by its step (RunView.tsx:105), so the flag
       lasts until the owner picks another step or leaves the page.
       While it is set, the actions row renders (step 1) and keeps the
       re-run `ActionButton` mounted, with `available={rerunnable(run)
       || rerunConfirming}`. With `available` false, `ActionButton`
       renders no button and keeps only its refusal, `Could not re-run:
       <Dispatch's sentence>` with `role="alert"`, in the step head
       beside `Stopped after <time>` (StepDetail.tsx:47-48). The reason
       is in the same step's radio log: `stopRun` logs `stopped ·
       <reason>` for a swept run and a running one alike
       (machine.ts:266-283), and `linesOfStep` files a line with no
       agent under the last step begun (StepDetail.tsx:21-31). For an
       open run that is the sweep, since nothing begins a later step
       before M3 (`sweptState`, machine.ts:694-700). A run stopped
       mid-sweep also shows it on each unfinished patroller's card
       (`halted()`, PatrolCards.tsx:51); a swept run's cards keep their
       verdicts. That paragraph takes `tabIndex={-1}` and focus, since the
       button that held focus is gone. The owner then reads why the click failed
       (a newer run started, or the PR moved) beside the stop that
       explains it.
- Fails: signed out → the sign-in page, as every `ActionButton`
  (ActionButton.tsx:27).
- Bounds: one button per run page.
- Applies: open runs only. A stopped or landed run no longer speaks for
  its PR, and its PR's speaking run has the button. The route still
  accepts a stopped run's id (see **Re-run route**, step 1).
- Look: the existing `.btn` and `.hint` in `.step-actions`, plus the one
  layout rule `.action-confirm`, with no new color, size or component (`.btn`, theme.css:411-445; `.step-actions`,
  theme.css:1008-1014). The buttons are native `<button>`s
  (ActionButton.tsx:36), so they take keyboard focus in order, with the
  shared focus ring (theme.css:58-60), and wrap with the step's actions
  at phone width as they do. Its label names the whole patrol so it does
  not read as a synonym of "Retry the failed patroller".
- Tests: U1, U2, U3, U4, E1.
- Sources: StepDetail.tsx:139-178; ActionButton.tsx:1-45; dashboard
  api.ts:25-36; dashboard/src/pages/RunView.tsx:24-28;
  dashboard/CLAUDE.md:5; theme.css:151-154, :436-440, :1008-1021.

## Scaling

- **§2** is one owner click, on the dashboard or on GitHub: one D1 read
  for the gap, one Durable Object call for the claim (two when no run
  starts, with the release), and the GitHub
  reads in **rerunPr**, Bounds (the dashboard's door also reads the
  run's view). The gap bounds both doors
  together to one start per PR per `RERUN_GAP_MS`. `check_run` and
  `check_suite` deliveries reach Dispatch today and are ignored at once;
  after this, any but the owner's `rerequested` still is, before any
  read (**GitHub re-run**, Bounds).
- **The gap's read** is `findPrRuns`, every run of the PR, by the
  `runs_pr` index on `(repo, pr_number)`
  (dispatch/migrations/0001_runs.sql:5):
  five short columns a row, one row per push, re-run or cron restart of
  the PR. The PR with the most commits in this repo so far has 32 (#9,
  read 2026-12-03), so a few dozen rows. A merge and a title edit
  already make the same read (pr.ts:84, :199). It is not bounded in
  SQL **(designer's call)**, for the reason in Decisions.
- Waiting costs nothing: one Durable Object alarm per run, set to its
  earliest deadline, held agents included (machine.ts:545-549,
  do.ts:318-323).
- At a reset, every held agent dispatches in the same minute. That is
  at most `enabledRoles` (2, CLAUDE.md:17) times the open patrolled PRs.
  - On 2026-11-30 it was the 3 agents of the three jobs in "Why".
  - The most PRs open at once was 7 (#15 and #18 to #23, on 2026-12-02),
    from https://github.com/aghchan/simplegoapp/pulls?q=is%3Apr (read
    2026-12-03). 2 × 7 = 14 jobs at most, the load of a push to every
    open PR at once. Spreading them out is not worth a scheduler (see
    Decisions).
- A job GitHub has yet to start waits in its queue, and that time is not
  the agent's (machine.ts:622-623). `JOB_START_MS` (30 min, machine.ts:26)
  bounds it, as for any dispatch today.
- **Session traffic.** Each hold is one bundle PUT and each release one
  GET, at most 25 MiB, so up to 14 of each arrive together at a limit
  hit and at a reset. Both stream through the Worker (see **Session
  routes**), so memory per request stays at a stream's buffer, not the
  bundle's size. Buffered, 14 bundles could take 350 MiB. Cloudflare
  gives each isolate 128 MB, shared by the requests it serves (search
  result summary of https://developers.cloudflare.com/workers/platform/limits,
  2026-12-03). The transcript route still buffers its body
  (request.ts:11-34), as today.
- The released jobs spend the fresh window's usage. If they hit the limit
  again, each holds again, up to `MAX_USAGE_HOLDS` (see **Hold
  constants**).

## Infrastructure and dependencies

- No new service, library, binding, config key or secret. The session
  bundles go in the existing `TRANSCRIPTS` KV namespace
  (wrangler.jsonc:31-35) under their own prefix.
- The forwarder packs and unpacks sessions with `node:zlib` and
  `node:fs`, built-ins it already may import (forwarder/CLAUDE.md:3), so
  the runner needs no command-line tool for it.
- The session PUT uses `FixedLengthStream`, a class of the Workers
  runtime (worker-configuration.d.ts:2647-2649).
- **The one dependency is Claude Code's stream format and session
  layout** (see **Usage-limit signal**, **Session save** and **Session
  restore**, Sources). Both are observed in the pinned 2.1.292; the
  stream fields are documented in the SDK reference.
  - A later `CLAUDE_CODE_VERSION` that drops the stream fields degrades
    to today's plain failure. One that moves or changes the session
    file degrades to a fresh start (**Session restore**, step 8).
    Neither passes a review.
  - S1 and F1 replay the recorded 2.1.292 lines, so they pin the shape
    they were written against. The fixture's header says how to re-record
    it; the CLAUDE.md bullet asks for that on a version bump.
- **The GitHub App (§2).** Unchanged: no new permission or event. An
  App that writes checks already receives `check_run` and `check_suite`
  deliveries, `rerequested` among them (**GitHub re-run**, Sources), and
  setup-lib.ts's manifest keeps `default_events: ["pull_request"]`
  (setup-lib.ts:37).
- **Cost, counted.**
  - **Actions.** Per limit incident, at most 14 agents × 3 holds = 42
    extra jobs, each under the 25-min job timeout
    (basetobase-agent.yml:36): 1 050 runner-minutes at the very worst.
    The observed incident was 3 jobs. They cost nothing. The repository
    is public (`"private": false` from
    https://api.github.com/repos/aghchan/simplegoapp, read 2026-12-03),
    and GitHub bills no standard hosted runner in a public repository
    (search result summary of
    https://docs.github.com/en/billing/concepts/product-billing/github-actions,
    2026-12-03). Were the repository made private, they would count
    against the plan's included minutes.
  - **Claude.** Each resumed job re-reads its session's history once,
    uncached, on the owner's usage, in place of re-running its turns.
    - A refused resume spends next to nothing. 2.1.292's `result` lines
      gave 0 input and 0 output tokens both for a session it could not
      load (`num_turns` 0) and for the 400 (**Session restore**,
      Sources).
    - The fresh run step 8 then starts is the one review a release
      without a session runs, and today's owner retry runs too. So
      when every resume is refused (a Claude Code version that moves
      the session file), an incident costs what it would with no
      session saved: one fresh review per release, 42 at worst, never
      two.
  - **Cloudflare**, per hold: one alarm, one KV write (the session),
    one KV read (its GET) and one KV delete (**Session drop**), beside
    the one transcript write every job already makes.
    - The worst incident is then 42 session writes, 42 transcript
      writes, 42 reads and 42 deletes. The Free plan allows 1 000
      deletes a day (search result summary of
      https://developers.cloudflare.com/kv/platform/pricing and
      https://developers.cloudflare.com/workers/platform/pricing,
      2026-12-03).
    - KV's Free plan allows 1 000 writes and 100 000 reads a day, and
      one write a second to the same key (search result summaries of
      https://developers.cloudflare.com/kv/platform/limits and
      https://developers.cloudflare.com/kv/platform/pricing, 2026-12-03). A Paid plan allows more.
    - A day with the worst incident stays under the free write
      allowance while the day's other jobs number under about 900. So
      the hold fits either plan, and the plan need not be known. A
      session key is written once per hold, far under the per-key rate.
    - **Storage.** KV's Free plan stores 1 GB per account (same
      sources). A session is deleted when its **Resume store** entry
      goes (**Session drop**), so it lives only while its agent is held
      or its released job has yet to report: one per live agent, 14 at
      the observed peak, at most 14 × 25 MiB = 350 MiB. An object
      outlives that only when its delete fails, or when no entry ever
      named it (a PUT whose hold then got a 410 or never landed);
      `SESSION_TTL_SECONDS` removes those within a day. At the measured
      ratios (**Session restore**, Bounds), the largest session on this
      machine, 39 MB, bundles to 9–13 MB. Transcripts take what they take today. A full
      namespace fails the PUT with a 500 (**Session routes**), so the
      hold goes on without a session and the release starts fresh: the
      hold fails safe.

## Security

- **Callers.** Only a job holding the agent's OIDC token and nonce can
  report a limit or store a session, the gate `/agent/failure` and
  `/agent/transcript` have today (agent.ts:88, do.ts:262-269). Only the
  released agent's current job, while its **Resume store** entry
  stands, can read a session back (**Session routes**, GET).
- **The PR's code can forge a limit.** claude runs with
  `--dangerously-skip-permissions` (run.ts:315) as the runner's user, so
  code the PR adds and claude runs can write to claude's stdout, edit the
  session file, or read the job's nonce and post `/agent/failure` itself.
  Parsing only top-level lines is not a control. What bounds a forged
  limit:
  - **Fail closed.** A held agent is not terminal, so the sweep stays
    open and the check stays pending (machine.ts:529-543, :695-700).
    Nothing merges on a held agent, and a forged hold can only delay its
    own PR.
  - **The cap.** `MAX_USAGE_HOLDS` holds per agent for the run, each at
    most `MAX_HOLD_MS`, counted as **Hold fields**, Applies, says, so the
    delay a PR can cause itself is bounded at 18 h per run.
  - **A forged session** resumes into its own PR's review only. It gives
    the PR's code nothing it lacks: that code can already post this
    agent's verdict with the nonce it can read.
- **The owner's token.** `CLAUDE_CODE_OAUTH_TOKEN` is visible to claude's
  tools (run.ts:19-23), so a session can hold it in a tool result. It is
  replaced with `[redacted]` in every file's text before the file is
  bundled (**Session save**, step 4), as in the transcript (run.ts:141).
- **Where it is kept and who reads it.** KV key `sessionKey` (**Session routes**),
  for one day. The owner's transcript route reads only `runs/…` keys
  (routes/api.ts:88-95), so it cannot serve one. The GET serves only the
  released job (above).
- **Restore paths.** `id` and `dir` are checked against fixed patterns at
  the route and again in the forwarder. The bundle holds only paths and
  text. The forwarder writes each file itself, at a checked path inside
  a new, empty folder. So a stored bundle cannot place a link, a device
  or a file outside its session's folder, and its unpacked size stops at
  `SESSION_UNPACKED_MAX_BYTES` (**Session restore**, step 3). Why not
  `tar`: see Decisions, the bundle.
- **Input validation.** See **`/agent/failure` body**. The hold is then
  clamped (see **onUsageLimit**).
- **Re-run (§2).** Owner session and same `Origin` only, as retry and
  bypass (routes/api.ts:30-34). It starts a run as a push would, so it
  adds no power the owner lacks. The gap bounds its rate. The PR text it
  reads is GitHub's, fenced into the prompt as today
  (forwarder/CLAUDE.md:5). Its `:id` is unchecked, as on every
  `/runs/:id` route: an unknown id is a 404 from `view()`.
- **GitHub re-run (§2).** The delivery's HMAC is checked first
  (routes/github.ts:23-26), so only GitHub can send one. It must name the
  Base to Base check or its suite by this App's id, in this repo, and
  `sender.login` must be `OWNER_LOGIN`, so the door has the dashboard's
  one caller and adds no power the owner lacks. **rerunPr** then reads
  each PR fresh from GitHub and refuses one Base to Base does not
  patrol, so a payload's PR list widens nothing. The gap and the claim
  are shared with the dashboard's door, and GitHub's door replaces a run
  only when every patroller has finished (**Re-run claim**), so a stray
  click there cannot stop work in progress.
- **Data.** The reason and summary carry a time only. The session
  bundle holds the same turns as the transcript, with the same
  redaction, for a day instead of 30. No personal data or secret is
  added to logs, events or the check.

## Failure and rollback

- **Deploy order.** The forwarder runs from the default branch when each
  job starts (basetobase-agent.yml:53-56). The Worker deploys after
  basetobase-ci passes on main (CLAUDE.md:43).
  - New forwarder, old Worker: the route reads `reason` only
    (agent.ts:89-93), so the agent fails as today. The session PUT gets
    404 and is a warning.
  - Old forwarder, new Worker: no `usageLimit`, so it fails as today.
- **Lost response.** If the hold commits but its response is lost, the
  forwarder's retry gets 403 for the rotated nonce. It logs "reporting
  the failure failed" and exits 1 (run.ts:405-408). The hold stands.
- **The job's own failure step** (basetobase-agent.yml:89-118) posts with
  the old nonce and gets 403. It logs that and continues
  (`continue-on-error`, :91), as after an owner retry today.
- **Reset mid-hold.** The state and alarm are durable (do.ts:294-323),
  so the release fires later.
- **A release whose dispatch is lost** is caught by today's
  `never dispatched` deadline, 10 min after the release (machine.ts:620-621).
  The agent's **Resume store** entry goes with its failure, so the
  owner's retry starts fresh (**Brief resume**, Applies).
- **A session that will not restore**, or that claude will not resume,
  starts the review fresh in the same job, within the same deadline
  (**Session restore**, steps 8 and 9, and Fails).
- **A limit while Dispatch hangs.** After claude exits, the forwarder
  drains the events (up to the batcher's 300 s close timeout,
  batcher.ts:38), uploads the session if the drain finished (one call,
  up to 240 s, see
  **DispatchClient changes**, Bounds) and posts the failure. That post
  is retried as every report is today: up to six attempts of up to
  240 s each, with 48 s of waits between them (`withRetries`,
  run.ts:400-402, :429-444; `RETRY_DELAYS_MS`, batcher.ts:13). When
  Dispatch answers in seconds, as it does, all of it takes seconds.
  With Dispatch hanging, the report can run past the job's 25-min
  timeout (basetobase-agent.yml:36), as any failure report can today;
  the session upload adds at most 240 s to that. Actions then ends the
  job, and its failure step posts `job cancelled before the agent
  reported` without `usageLimit`, so the agent fails as today and the
  owner retries it. A second run after a refused resume (step 9) does
  not widen this: it shares the first run's deadline.
- **§2 race.** A push while a re-run starts: the start reads the old head
  and returns `stale` (pr.ts:120-121) or loses to the push's run in
  `reconcilePr`, which keeps the newest run on the PR's head.
- **Rollback.** Revert the PR. A held agent left in storage is queued,
  undispatched, with `retriedAt` at the hold. A deploy does not re-arm a
  run's alarm, which only `commit` sets (do.ts:294-310), so the stored
  alarm still fires at `holdUntil`, up to `MAX_HOLD_MS` later. The old
  `onTick` then fails the agent `never dispatched`, since its deadline,
  `retriedAt + STALL_MS` (machine.ts:620-621), has passed. Any earlier
  commit on that run re-arms the alarm sooner. The check stays in
  progress until then, and the owner retries from the dashboard. Stored
  session bundles expire within a day. No migration to undo. Checked
  once before merge (see RB1). Reverting §2 leaves `rerunClaimedAt` and
  `rerunRefusal` in some runs' state, which the reverted code never
  reads, and a refusal note on a check stays until that run's next
  repost.

**onUsageLimit** (in dispatch/src/run/machine.ts)
- Is: `onUsageLimit(s: RunState, agentId: string, reason: string,
  usageLimit: { resetsAt: number | null; session?: { id; dir } }, now:
  number, nonce: () => string, jobUrl = ""): Transition`. `jobUrl` is
  the reporting job's, as `onFailure` takes it (machine.ts:216-222).
- Inputs: as the route checked them.
- Does:
  1. No live agent (machine.ts:603-608) → unchanged.
  2. A `resetsAt` that is not above 0 or not below `MAX_RESETS_AT` is
     read as null. `holdUntil` is `now + FALLBACK_HOLD_MS` when it is
     null, else `max(resetsAt × 1000, now) + HOLD_MARGIN_MS`.
  3. `usageHolds` already at `MAX_USAGE_HOLDS` → `onFailure` with
     `` `${reason} · ${MAX_USAGE_HOLDS} automatic retries used` `` and
     `jobUrl`.
  4. `holdUntil − now > MAX_HOLD_MS` → `onFailure` with
     `` `${reason} · past the ${MAX_HOLD_MS / 3_600_000} h automatic wait` ``
     and `jobUrl`.
  5. Otherwise the agent is rebuilt by the **Rebuild helper**, keeping
     `retries`, with `retriedAt: now`, `holdUntil`, `usageHolds + 1`
     and the summary
     `` `Usage limit hit ${formatUtcMinute(now)} · retrying at ${formatUtcMinute(holdUntil)} · ${formatDuration(holdUntil - now)} wait` ``,
     for example `Usage limit hit 2026-12-03 00:00 UTC · retrying at
     2026-12-03 02:20 UTC · 2h 20m wait`. `formatDuration` is today's
     (shared/src/format.ts:1). The card and the check show the summary
     as they show any agent's (PatrolCards.tsx:51; the check lists each
     agent's summary), so both say when the agent paused and how long it
     waits, with no new field and nothing that ticks. The text and its
     order are the owner's (Decisions). On the card it is the
     `.patrol-summary` line, 13 px and muted (theme.css:849-856), under
     the `Queued` status. At the narrowest card, 200 px (theme.css:816-820),
     it wraps to about four lines, at the spaces: `overflow-wrap:
     anywhere` breaks inside a word only when that word alone is wider
     than the line, and its longest word, `2026-12-03`, is ten
     characters. The cards in its grid row grow to the same height while
     the hold lasts. At phone width the grid is one column, and the
     line wraps to two or three.
  6. State: a fresh nonce; the agent's `jobRuns` entry dropped, with no
     cancel effect; its id removed from `stalledLogged`; its `session`,
     when given, stored in the **Resume store**, else its entry removed.
     `checkReposts` is unchanged, since the check is still in progress.
  7. Effects, in order: a log line
     `` `${id} waiting · usage limit · retrying at ${formatUtcMinute(holdUntil)} · ${formatDuration(holdUntil - now)} wait · hold ${usageHolds}/${MAX_USAGE_HOLDS}` ``
     (the new `usageHolds`), then `index`, `broadcast` and `check`.
- Fails: None, because steps 3 and 4 delegate to `onFailure`
  (machine.ts:217-233): the agent goes to `error`, its sweep may close
  and fail the check, and nothing retries it but the owner.
- Bounds: `MAX_USAGE_HOLDS` holds per agent per run; each at most
  `MAX_HOLD_MS`.
- Applies:
  - A live agent of an open run.
  - Not a stopped, landed or swept run, nor a terminal agent. These
    answer 410 before this runs (do.ts:272-280).
- Tests: M1, M2, M3, M4, M7, M8, M9, M10, M11, D1, D3.
- Sources: machine.ts:217-233, :304-370, :603-608, :678-690.

**Hold release** (in dispatch/src/run/machine.ts, `deadlinesOf`, `onTick` and `onBriefed`)
- Is: `Deadline` (machine.ts:68-72) gains `release?: true`.
- Inputs: a queued agent with `holdUntil`.
- Does:
  1. `deadlinesOf` returns `[{ at: holdUntil, release: true }]` for it,
     before its other cases (machine.ts:611-625).
  2. `nextAlarm` (machine.ts:545-549) then wakes the run at the earliest
     deadline of all its agents, held or not.
  3. `onTick` (machine.ts:242-264), for each due `release` and only
     those, patches the agent: `holdUntil` and `summary` removed;
     `retriedAt: now`, so the `never dispatched` clock runs from the
     release.
  4. It emits a log
     `` `${id} released after the usage limit · with its saved session` ``
     (or `· no saved session, starting fresh` when the **Resume store**
     has no entry), a `dispatch` effect for the agent, `broadcast` and
     `check`. Whether the session loads is for the job to say: the
     forwarder logs `resuming session <id>`, or a `starting fresh` line
     (see **Session restore**, steps 7 and 8).
  5. The **Resume store** entry stays until the released job's first
     events report or the agent ends (see **Brief resume**, Applies).
- Fails: a lost dispatch is caught by the `never dispatched` deadline
  (machine.ts:620-621).
- Bounds: one release per hold.
- Applies:
  - Runs `on_the_hill`, the only status `onTick` acts on.
  - A held agent keeps its run there (see **Security**, Fail closed).
- Tests: M5, M6, M9, M11, D1, D2.
- Sources: machine.ts:68-72, :242-264, :545-549, :611-625.

**Hold constants** (in dispatch/src/run/machine.ts, beside `STALL_MS`)
- Is:

  | Name | Value | Working |
  |---|---|---|
  | `HOLD_MARGIN_MS` | 120 000 (2 min) | `resetsAt` is rounded to whole seconds, so it is off by at most 0.5 s (**Usage-limit signal**, Sources). No source bounds the clock skew between Anthropic and the Worker, so the rest is a chosen margin: an early release spends a hold, a late one costs only the margin. |
  | `FALLBACK_HOLD_MS` | 1 800 000 (30 min) | A chosen value, with no observed case to fit it to: every 2.1.292 refusal observed carried a `resetsAt`. 30 min keeps the `MAX_USAGE_HOLDS` tries inside 1.5 h, under one five-hour window. |
  | `MAX_HOLD_MS` | 21 600 000 (6 h) | The `five_hour` window (**Usage-limit signal**, Sources) plus 1 h. |
  | `MAX_USAGE_HOLDS` | 3 | A chosen value: one hold per window, so a PR rides out three consecutive five-hour windows, 15 h, about a working day of the owner's own use, before it needs the owner. At most 3 × `MAX_HOLD_MS` = 18 h per run. |
  | `MAX_RESETS_AT` | 8.64e12 s | `Date`'s last second (**Usage-limit signal**, step 2). |
- Inputs: None, because they are constants.
- Does: **onUsageLimit** reads them; `MAX_RESETS_AT` lives in
  shared/src/stream.ts, where both sides read it.
- Fails: None, because they are constants.
- Bounds: as the Working column.
- Applies: **onUsageLimit** and **Usage-limit signal**.
- Tests: M1 to M4 assert each constant's effect by name.
- Sources: machine.ts:23-26, where the run's other clocks live.

**Rebuild helper** (in dispatch/src/run/machine.ts)
- Is: `rebuilt(agent, retries, now)`, returning exactly `id`, `role`,
  `step`, `round` (copied), `status: "queued"`, `hasTranscript: false`,
  `hazards: []`, `retries` (as given), `retriedAt: now`, and
  `usageHolds` (copied, when set). Everything else, `jobUrl`,
  `dispatchedAt` and `briefedAt` included, is dropped, so the next
  job's clocks and link are its own.
- Inputs: the agent, the `retries` to set, and `now`.
- Does: `retryAgents` passes `retries + 1` (today's
  `retriesAfter(agent)`, machine.ts:314, :327). **onUsageLimit** passes
  `retries` unchanged, then adds `holdUntil`, `usageHolds + 1` and
  `summary` (see **onUsageLimit**, step 5). `retryAgents` also drops
  its agents' **Resume store** entries.
- Fails: None, because it is a pure copy.
- Bounds: one change to `retryAgents`' result: it now keeps
  `usageHolds` (see **Hold fields**, Applies). Otherwise it is today's
  object (machine.ts:316-330).
- Applies: those two callers.
- Tests: M1, M7, and retryAgents' existing tests in machine.test.ts.
- Sources: machine.ts:314-330.

## How we'll know it works

Test files: §1 — `shared/test/stream.test.ts`,
`shared/test/format.test.ts`, `forwarder/test/run.test.ts`,
`forwarder/test/client.test.ts`, `forwarder/test/batcher.test.ts`,
`dispatch/test/routes-agent.test.ts`,
`dispatch/test/machine.test.ts`, `dispatch/test/do.test.ts`. §2 —
`dispatch/test/routes-api.test.ts`, `dispatch/test/reconcile.test.ts`,
`dispatch/test/webhook.test.ts`, `dispatch/test/routes-github.test.ts`,
M14, M15 and M16 in `dispatch/test/machine.test.ts`, D8 in
`dispatch/test/do.test.ts`, a new `shared/test/runs.test.ts`,
`dashboard/test/RunView.test.tsx`, a new
`dashboard/test/ActionButton.test.tsx` (ActionButton has no test file
today), and the dashboard e2e suite.

**Usage-limit fixture** (in forwarder/test/fixtures/)
- Is: `usage-limit.jsonl`, the four lines 2.1.292 printed (see
  **Usage-limit signal**, Sources), with a header comment saying how they
  were recorded and how to re-record them. `fake-claude.mjs` gains
  `FAKE_STREAM`, the fixture file to replay in place of `stream.jsonl`,
  and `FAKE_SESSION`, a folder holding a `.jsonl` and an `<id>/` folder,
  which it copies to `$HOME/.claude/projects/<dir>/` before exiting,
  `<dir>` being `FAKE_SESSION_DIR` or, unset, `-fake-work`. It
  records its own argv and stdin with `FAKE_ARGS_FILE` (fake-claude.mjs:4-5)
  so F9 and F11 can read them. `FAKE_RESUME_FAILS` shapes a `--resume`
  run. The first three modes copy a 2.1.292 observation (**Session
  restore**, Sources), which the fixture's header records with its
  date; the last two stand in for failures step 8 must leave alone, with
  no observation behind them:
  - `nosession`: one `result` line with `"subtype":
    "error_during_execution"` and `"num_turns": 0`, exit 1, as for a
    session claude cannot load;
  - `apierror`: an init line, then one `assistant` line with `"error":
    "unknown"` and the text `API Error: 400 …`, a `result` line, exit 1,
    with no `api_retry` line, as for a 400;
  - `servererror`: an init line, two `system` `api_retry` lines with
    `"error": "server_error"` (2.1.292 printed ten), then an
    `assistant` line with `"error": "server_error"`, a `result` line,
    exit 1, as for a 500 claude retried and gave up on;
  - `crash`: no line, exit 1;
  - `afterwork`: an init line and an `assistant` turn, exit 1.
  `FAKE_RESUME_DELAY_MS` waits that long before a `--resume` run prints. `FAKE_HANG`
  (fake-claude.mjs:6) keeps a run going until it is stopped.
- Inputs: `FAKE_STREAM` unset → `stream.jsonl`, as today.
- Does: F1 to F13 replay it, and S1, S2 and S4 read its lines.
- Fails: None, because a missing file fails the test that names it.
- Bounds: four lines.
- Applies: tests only.
- Tests: F1 to F13, S1, S2, S4.
- Sources: fake-claude.mjs:3-7 (the `FAKE_*` knobs), forwarder/CLAUDE.md:16.

- **S1** `usageLimitOf`:
  - the fixture's event line → `{ resetsAt: 1796264309 }`;
  - its assistant line → `{ resetsAt: null }`;
  - `"allowed"` and `"allowed_warning"` events → `undefined`;
  - a string, zero, negative, `1e15` or `Infinity` `resetsAt` → `null`;
    `1796264309000` → `{ resetsAt: 1796264309000 }` (caught later by
    M3);
  - a rejected event with `isUsingOverage: true` → `undefined`;
  - an assistant text or tool result containing `rate_limit_event` →
    `undefined`.
- **S2** `mapStreamMessage`:
  - the fixture's event → one `error` event
    `usage limit hit · resets 2026-12-03 02:18 UTC`;
  - an event with `resetsAt: 1e15` → `usage limit hit`, no throw;
  - an `"allowed"` event → nothing;
  - `mapStreamLine` gives the same as `parseStreamLine` then
    `mapStreamMessage` for every line of `stream.jsonl`.
- **S3** `formatUtcMinute(1796264309000)` → `2026-12-03 02:18 UTC`.
- **S4** `sessionIdOf`, over one table of ids in
  shared/test/stream.test.ts that A1 and F10 reuse: a lowercase UUID →
  accepted; `-0000000-0000-0000-0000-000000000000` (36 characters, a
  leading `-`), a 36-character id with groups of the wrong length, and
  an uppercase UUID → refused. Also: the fixture's init line → its id; an init line
  with `session_id: "../x"` → `undefined`; other lines → `undefined`.
- **S5** `resumeSignalOf` over lines copied from the 2.1.292 runs in
  **Session restore**, Sources, kept in shared/test/stream.test.ts: the
  init line → `"init"`; the `api_retry` line → `"apiRetry"`; the
  `assistant` lines with `"error": "unknown"` and with `"error":
  "server_error"` → `"apiError"`; the first run's text turn →
  `"answer"`; a `result` line, a `rate_limit_event` and a `user` line →
  `undefined`.
- **C1** forwarder client against a fake Dispatch: `session(path)` PUTs
  the file's bytes with the job's query and a `Content-Length` equal to
  the file's size; `resumeSession(dest)` writes
  the GET's bytes to `dest` and returns `true`, returns `false` on 404,
  and throws a `DispatchError` on 403 or 500; `failure(reason,
  usageLimit)` posts both fields.
- **B1** `Batcher.flush()` against a fake sender: events pushed before
  it are sent before it resolves; the batcher stays open, and an event
  pushed after it is sent at the next flush or `close()`; a send already
  in flight when it is called has settled before it resolves, so a 410
  that run.ts's `unlessUnwanted` turns into `unwanted` (run.ts:111-120)
  is seen first; an `abandon()` during it resolves it, as it does a
  pending close (batcher.ts:9-10); a sender that never answers makes the flush give up
  after the close timeout (lowered by an option) with the queue kept,
  so a later `close()` still tries to send it.
- **F1** The fake claude replays the fixture with `FAKE_SESSION` (a
  `.jsonl` and an `<id>/tool-results/` file) and exits 1. The client's
  `session` is called with a bundle whose lines' paths are exactly
  `<id>.jsonl` and `<id>/tool-results/…`, each with its file's text, then `failure` once with
  `Claude usage limit hit · resets 2026-12-03 02:18 UTC` and
  `{ resetsAt: 1796264309, session: { id, dir } }`. Exit 1.
- **F2** The same lines with `FAKE_EXIT=0` and a valid verdict → the
  verdict is reported, no failure, no session upload.
- **F3** The same lines plus a token-rejected stderr line → the
  token-rejected reason, no `usageLimit`.
- **F4** The same lines past the deadline → `claude ran past 20 min`, no
  `usageLimit`.
- **F5** The fixture's assistant line before its event line → the report
  still carries `{ resetsAt: 1796264309 }`. (F1's order, event first,
  checks that the later null line does not clear it.) Two event lines
  with different `resetsAt` → the first's.
- **F6** The fixture replayed with a client whose `failure` rejects →
  "reporting the failure failed" in the log, exit 1.
- **F7** The fixture, exit 1, and a valid verdict file → the verdict is
  reported, no failure, no session upload.
- **F8** The fixture with no `FAKE_SESSION`; with a `FAKE_SESSION` whose
  bundle is over `SESSION_MAX_BYTES` (the cap lowered by an option for
  the test); or with a client whose `session` rejects → a warning, and
  `failure` with no `session`. With `CLAUDE_CONFIG_DIR` set, the session
  is found and uploaded from under it, not `~/.claude`. A symlink under
  `<id>/` is left out of the bundle, and the rest is uploaded. A file
  under `<id>/` holding bytes that are not UTF-8 → a warning, and
  `failure` with no `session`. A `FAKE_SESSION_DIR` of `my project`, and
  one of 201 `a`s → a warning, no `session` call, and `failure` with
  `usageLimit` and no `session`, which the fake client accepts.
- **F9** A brief with `resume: { id, dir }` and a client whose
  `resumeSession` writes a bundle → `<id>.jsonl` and `<id>/` are under
  `<config>/projects/<dir>/` with the bundle's texts, no `.restore-`
  folder is left, the fake claude's argv holds `--resume <id>`, its
  stdin is `RESUME_PROMPT` naming this job's `verdictPath`, and a
  `system` event `resuming session <id>` is sent.
- **F10** A brief with `resume` where `resumeSession` returns `false`,
  where it throws, where `dir` is `"../x"`, `"."` or `".."` or `id` is
  `"x/y"` or a refused id of S4's table, or whose
  bundle:
  - is not gzip, or has a line that is not JSON, or a `text` that is
    not a string;
  - has a `path` of `../evil`, `/tmp/evil`, `<id>/../x`, `<id>/a//b`,
    `<id>.jsonl.bak` (an exact name, not a prefix), or `<id>/x` followed
    by `<id>/x/y`;
  - or unpacks past `SESSION_UNPACKED_MAX_BYTES` (lowered by an option
    for the test)
  → the built prompt, no `--resume`, nothing under
  `<config>/projects/<dir>/`, no `.restore-` folder left, a warning, and
  the `system` event `could not restore the session · starting fresh`.
- **F11** A brief with `resume` and a bundle that restores:
  - `FAKE_RESUME_FAILS=nosession`, and separately `=apierror` →
    `resume failed · starting fresh` in the log, a second claude run
    with the built prompt and no `--resume`, and that run's verdict
    reported;
  - `=servererror`, `=crash` and `=afterwork`, each separately → no
    second run, and `claude exited 1` reported;
  - `=nosession` with a client whose `events` answers 410, once at
    once and once after 300 ms, longer than the fake claude takes to
    exit → no second run in both (step 8's flush waits for the answer),
    and the exit `exitWhenUnwanted` gives;
  - `=nosession` with a token-rejected stderr line → no second run, and
    the token-rejected reason reported;
  - `=nosession`, then a second run that replays the usage-limit fixture
    with `FAKE_SESSION` → the failure carries `usageLimit` and the
    second run's own `{ id, dir }`, so the state was cleared and set
    again;
  - in every case with two runs, the events' `seq` rise without a gap
    from the first run's last to the second run's first, and the
    transcript holds both runs' lines in order;
  - a resumed run with `FAKE_HANG`, then a SIGTERM to the forwarder →
    no second run, and `job cancelled` reported;
  - the deadline option at 2 s, `=nosession` with
    `FAKE_RESUME_DELAY_MS=1500`, and `FAKE_HANG` for the second run →
    the second run is stopped about 2 s after the first start, not 2 s
    after its own, and `claude ran past 20 min` is reported.
- **F12** A `FAKE_SESSION` whose `.jsonl` and a file under `<id>/`
  contain the `CLAUDE_CODE_OAUTH_TOKEN` value → the uploaded bundle
  holds `[redacted]` in both and not the value.
- **F13** Chained: the fixture with `FAKE_SESSION`, then a resumed job
  (as F9) whose fake claude replays the fixture again with the same
  session id → a second `session` upload with the same `{ id, dir }`
  and a second `failure` with `usageLimit`.
- **F14** The fixture with `FAKE_SESSION`, against a client that
  records its calls in order:
  - → the last `events` call, then `session`, then `transcript`, then
    `failure` with `usageLimit` and the `session` (**Session save**,
    step 7);
  - with `events` answering 410 → no `session` call, and the exit
    `exitWhenUnwanted` gives;
  - with `events` never answering and the close timeout lowered → no
    `session` call, and `failure` with `usageLimit` and no `session`;
  - with `session` never answering, then a SIGTERM → `job cancelled`
    reported within the cancel steps.
- **A1** `/agent/failure`:
  - `usageLimit: { resetsAt: <now + 1 h> }` → 204 and the agent queued
    with `holdUntil`;
  - `usageLimit: { resetsAt: <now + 1 h>, session: { id, dir } }` → 204,
    and the next brief after the release carries `resume`;
  - `usageLimit` as `"x"`, `null`, `[]` or `{}`; `resetsAt` as `"x"` or
    `true`; `session.dir` as `"../x"`, `"."`, `".."` or `"a.b"`; `session.id` as
    each refused id of S4's table, `"x"` or
    `"../x"` → 400, each before the nonce is checked (a wrong nonce with
    a bad body is still 400);
  - `resetsAt` as `0`, `-1` or `1e15` → 204, held `FALLBACK_HOLD_MS`;
  - a terminal agent, or a stopped or landed run, with `usageLimit` →
    410;
  - with none → the agent `error`, as today.
- **A2** Session routes:
  - PUT with the job's nonce and its `Content-Length` → 204, stored at
    `sessions/<run>/<agent>.jsonl.gz` with `expirationTtl` 86 400, the
    bytes read back equal;
  - PUT with a wrong nonce → 403; with a stream body and no
    `Content-Length` (chunked) → 411; with a `Content-Length` above the
    cap → 413; nothing stored in each;
  - the store step called directly with a 9-byte stream and a length of
    10, and again of 8 → it throws the 400 `body length does not match
    Content-Length`, and nothing is stored (a test request cannot send a
    body that disagrees with its header);
  - the store step called with a fake `kv` whose `put` rejects, and a
    9-byte stream with a length of 9 → that same error is thrown, not a
    400;
  - after a hold with a session and its release, GET with the new nonce
    → the bytes; with the old nonce → 403; for a stopped run → 410;
  - GET by an agent with no **Resume store** entry (an owner-retried
    job) → 404, though the object exists;
  - GET with the entry standing but nothing in KV (expired, or not yet
    visible) → 404, and the job then starts fresh (F10);
  - `GET /api/runs/<run>/agents/<agent>.session/transcript` → 404.
- **M1** `onUsageLimit`, with `now` 1796256000000 (2026-12-03 00:00
  UTC) and `resetsAt` 1796264309:
  - the agent's summary is `Usage limit hit 2026-12-03 00:00 UTC ·
    retrying at 2026-12-03 02:20 UTC · 2h 20m wait`;
  - the agent is queued with `holdUntil = resetsAt × 1000 +
    HOLD_MARGIN_MS`, a new nonce, `retries` unchanged, `usageHolds: 1`,
    no `jobRuns` entry, no `jobUrl`, not in `stalledLogged`, and its
    session in the **Resume store**;
  - effects are exactly the log
    `sweep-1 waiting · usage limit · retrying at 2026-12-03 02:20 UTC · 2h 20m wait · hold 1/3`,
    `index`, `broadcast` and `check`, with no dispatch or cancel;
  - `reviewOutcome` is pending, and `checkRunOf` is `in_progress` with
    the summary in its text.
- **M2** `resetsAt` null → `now + FALLBACK_HOLD_MS`. `resetsAt` in the
  past → `now + HOLD_MARGIN_MS`. `resetsAt` of 0 or 1e15 →
  `now + FALLBACK_HOLD_MS`.
- **M3** `resetsAt` at `now + MAX_HOLD_MS`, or `1796264309000` → `error`,
  the reason ending `automatic wait`, and the reporting job's `jobUrl`
  on the agent. The sweep closes as for any failure.
- **M4** A limit with `usageHolds` at `MAX_USAGE_HOLDS` → `error`, the
  reason ending `automatic retries used`, with its `jobUrl`.
- **M5** Release:
  - `nextAlarm` = `holdUntil`;
  - `onTick` before it changes nothing;
  - at it: exactly the log
    `sweep-1 released after the usage limit · with its saved session`, a
    dispatch effect, `holdUntil` and `summary` gone, `retriedAt = now`;
  - then `deadlinesOf` gives `never dispatched` at `now + STALL_MS`;
  - `briefOf` carries `resume`, and still does after `onBriefed` (a
    retried brief); after the agent's first `onEvents` with a count of
    1 or more, it has none.
- **M6** `stopRun` on a held agent → `stopped`, with no dispatch and no
  cancel, and no **Resume store** entry. `retryableAgents` leaves it out.
- **M7** An owner retry after M4's failure gives an agent with `retries`
  one higher and `usageHolds` still at `MAX_USAGE_HOLDS`; a limit on it
  then fails at once with `automatic retries used`.
- **M8** `onUsageLimit` on a terminal agent, or on a stopped or landed
  run → unchanged.
- **M9** Two agents held with `holdUntil` 10:00 and 10:30, and a third
  running with a timeout at 10:20: `nextAlarm` is 10:00; `onTick` at
  10:00 releases only the first; `nextAlarm` is then 10:20.
- **M10** One agent held while its sibling reports a `clear` verdict →
  the run stays `on_the_hill`, `reviewOutcome` pending, `checkRunOf`
  `in_progress`; when the held agent's released job reports `clear`,
  the sweep closes and the check concludes `success`.
- **M11** A second hold with no `session`, after a first with one →
  the **Resume store** has no entry for the agent; its release logs
  `sweep-1 released after the usage limit · no saved session, starting fresh`, and
  `briefOf` has no `resume`.
- **M12** A hold with a session, its release, then `never dispatched`
  at `now + STALL_MS` → `error` and no **Resume store** entry; an owner
  retry → `briefOf` has no `resume`. The same after a `dispatch failed`
  failure.
- **M13** `dropSession`: one effect for the agent at each removal of an
  entry that existed: a hold with no session after one with (as M11),
  the released agent's first events, a failure, a verdict, `stopRun`,
  `landRun` (which stops its agents through `halted()`, machine.ts:410),
  and an owner retry. A hold that replaces an entry, and a removal
  where no entry existed, emit none.
- **D1** In RunDO, after a hold:
  - a failure posted with the old nonce → 403, and the agent stays
    queued;
  - the alarm at `holdUntil` calls the fake dispatch client for the
    agent.
- **D2** End to end in RunDO: start a run; brief agent A; post events
  seq 0-4; PUT a session; post a failure with `usageLimit` and the
  session; fire the alarm; brief A with the new nonce twice → `resume`
  in both; GET the session → the bytes; post events seq 0-4 → all
  stored (10 lines for A in the log); brief again → no `resume`; post a
  `clear` verdict → A `clear`, the sweep closes, and the check body
  concludes.
- **D3** Two agents report `usageLimit` in the same tick → both held,
  one alarm at the earlier `holdUntil`; the same agent's report sent
  twice → the second is 403.
- **D4** Two holds of one agent, each with a session: the second
  release's brief carries the second hold's `{ id, dir }`, and its
  events log at a stride of `retries + 2`.
- **D5** A hold with a session, its release and brief, then a `clear`
  verdict before any events → A `clear` and no **Resume store** entry.
- **D6** After a hold with a session, its release and the released
  job's first events → the KV key `sessionKey(run, agent)` is
  gone. With a `TRANSCRIPTS.delete` that rejects, the events still
  commit, and the error is logged.
- **D7** The order FUN-21 traced: a hold with a session, its release
  and brief, the released job's first events, then a session PUT and a
  failure with `usageLimit` and a new `session` → the second release's
  GET returns the second bundle.
- **D8** On one RunDO:
  - two `claimRerun(true)` calls fired together → one `{ claimedAt }`
    and one `starting`, and the stored `rerunClaimedAt` set once;
  - the same with a check write owed (`CHECK_PENDING_KEY` set) and the
    fake GitHub's check write held until both calls have entered `step`
    → one `{ claimedAt }` and one `starting`;
  - a `claimRerun(false)` and a `noteRerunRefused` fired together →
    both fields stored;
  - `releaseRerun` with the winner's time, then a claim → `{ claimedAt
    }`.
- **RB1** Rollback check, run once before merge and recorded in the PR
  description: main's `deadlinesOf` and `onTick`, applied to a held
  state serialized from M1, at `holdUntil` → the agent `error` with
  `never dispatched`; before it → unchanged.

- **R1** `POST /api/runs/:id/rerun` on a swept run of an open PR whose
  fake-GitHub description now has a `For:` line → 202 `{runId}`; the new
  run is open on the same head and its goal carries the new description;
  the old one is `stopped` `superseded by <sha7>`; the new run reposted
  the check.
- **R2** The PR closed or its head moved → 409 "the PR is closed or its
  head moved; reload"; a draft → 409 "the PR is a draft"; into another
  branch → 409 "the PR is not into the default branch"; an unpatrolled
  path, or a refresh-bot PR with other files → 409 "this PR is not
  patrolled"; an unknown run → 404; the installation lookup failing, or
  `listOpenPulls` failing, or `startPr`'s `pullState` or
  `listPullFiles` failing → 502 each, no run started, with the body
  `{ "error": "could not read the pull request from GitHub" }` plus
  `github_status` when GitHub answered with one, and never GitHub's
  message.
- **R3** No session or a wrong `Origin` → refused as the retry route is.
- **R4** The new run starts but the reconcile after it throws → 202
  `{runId}`, both runs open. Then an owner retry of a failed agent on
  the old run reposts its check. Then a cron tick → the old run
  `stopped` `superseded by <sha7>`, and the newest check on the head is
  the new run's.
- **R5** Two POSTs for one PR one after the other → the first 202, the
  second 409 "a run started 0 s ago; re-run after 120 s", and exactly
  one open run on the head; a third with the index row's `createdAt`
  set back past `RERUN_GAP_MS` → 202, the previous re-run's run stopped.
- **R6** The id of a stopped run of the same PR → 202, as R1.
- **R7** Two POSTs fired together, against a fake GitHub whose
  `listOpenPulls` waits until one POST has answered → that POST 409
  "another re-run of this PR is starting; reload in a few seconds", then
  the other 202, exactly one new run, and the newest check on the head
  the new run's.
- **R8** A run of the PR created 30 s ago that is already `stopped` →
  409 "a run started 30 s ago; re-run after 90 s".
- **R9** The claim is released when no run starts:
  - a POST on a draft PR → 409 "the PR is a draft"; the PR marked
    ready, a POST at once → 202 and a new run;
  - a POST with `listOpenPulls` failing → 502; at once, a POST → 202,
    and also a signed `check_run` `rerequested` → 202;
  - with `releaseRerun` rejecting, a POST with `listOpenPulls` failing
    → 502 and the log line `re-running <repo>#<n>: could not release
    the claim: …`; then a POST at once → 409 "another re-run of this PR
    is starting; reload in a few seconds"; with the stored
    `rerunClaimedAt` set back 121 s → 202.
  A RunDO method rejects through `failingRuns(env, method)` (new, in
  dispatch/test/seed.ts beside `addGraniteChief`): an `env` whose `RUNS`
  hands out stubs that pass every call through to the real RunDO but
  reject `method`. **rerunPr** reaches RunDO only through
  `runStub(env, id)` (index.ts:27-29), so the routes and **rerunPr** run
  unchanged against it.
- **P1** `startPr` with `retarget` and an open run on the head → a new
  run; without it → `duplicate`, as today.
- **M14** `claimRerun`: `rerunClaimedAt` 30 s before `now` → unchanged,
  and `rerunRefusalOf` gives `starting`; 121 s before →
  `rerunClaimedAt: now`, no effect; `finishedOnly` on an open
  run with an agent `queued`, held, `dispatched`, `running` or
  `stalled`, each separately → unchanged, `unfinished`; `finishedOnly`
  on a swept run whose agents are all terminal, and on a stopped run →
  claimed; not `finishedOnly` with an agent `running` → claimed.
- **M15** `noteRerunRefused` on an `on_the_hill` run → `rerunRefusal`
  set, `checkReposts` one more, effects exactly `check`, and
  `checkRunOf`'s summary opening `Re-run from GitHub refused at
  2026-12-03 00:00 UTC: <sentence>`; then every agent's verdict, which
  concludes the sweep → `checkRunOf`'s summary without the line; on a
  swept run → reposted, its summary without the line; on a stopped run
  → unchanged.
- **M16** `releaseRerun`: `at` equal to `rerunClaimedAt` → the field
  removed, no effect; `at` older than it (a later claim) → unchanged; no
  claim → unchanged.
- **S6** `speakingRun` (shared/test/runs.test.ts, new): an open run
  older than a stopped one → the open run; a landed run older than a
  stopped one, no open run → the landed run; two stopped → the newer;
  none → `undefined`. RunsList's tests keep passing unchanged.
- **W1** `toTrigger`, over payloads shaped as GitHub's
  `webhook-check-run-rerequested` and `webhook-check-suite-rerequested`
  schemas (**GitHub re-run**, Sources):
  - `check_run` `rerequested` of `Base to Base`, from the App's id as a
    number (`app.id` is a number in GitHub's schema, `appId` a string),
    in the repo, sent by the owner, with one PR into `main` →
    `{ kind: "rerun", repo, prNumbers: [n], installationId }`; the same
    as `check_suite` → the same trigger;
  - `check_run` with `action` `created`, `completed` or
    `requested_action`, and `check_suite` `requested` or `completed` →
    `ignore("action")`;
  - another `app.id` → `ignore("app")`; a `check_run` of another `name`
    → `ignore("check")`; another repo → `ignore("repo")`; a `sender`
    other than the owner → `ignore("sender")`;
  - `pull_requests` empty, or holding only a PR into another base →
    `ignore("no PR")`; four PRs into `main` → the first three numbers;
  - no `check_run`, `pull_requests` not an array, or a PR `number` that
    is not a positive integer → `ignore("payload")`.
- **W2** `POST /github/webhook`, against the fake GitHub, each a signed
  `check_run` `rerequested` from the owner:
  - for a PR with a swept run → 202 `{ reruns: [{ prNumber, runId }] }`,
    a new open run on the head, the old one `stopped` `superseded by
    <sha7>`, and the newest check on the head the new run's, as R1;
  - the same within `RERUN_GAP_MS` of that run, whose speaking run is
    now the new run, `on_the_hill` → 200 `{ reruns: [{ prNumber,
    refused: "gap" }] }`, no run started, and no read from the fake
    GitHub (its one request is the check write below);
  - for a PR whose only run was created 30 s ago and has already swept
    → 200 `refused: "gap"`, and its check posted again, concluded as it
    was, its summary without the `Re-run from GitHub refused` line;
  - for a draft PR whose only run stopped `PR marked draft` 30 s ago →
    200 `{ reruns: [{ prNumber, refused: "gap" }] }` and no request to
    the fake GitHub;
  - with `listOpenPulls` failing → 502 with `github_status`, no run;
  - for an unpatrolled PR's neutral check → 200 `{ reruns: [{ prNumber,
    ignored: "unpatrolled" }] }`, and a new neutral check on the head;
  - for a PR whose author is someone else → `{ prNumber, ignored:
    "author" }`, no run;
  - the same delivery sent by someone else → 200 `{ ignored: "sender" }`
    and no request to the fake GitHub;
  - for a PR whose open run has an agent `running`, and again with one
    held → 200 `{ reruns: [{ prNumber, refused: "unfinished" }] }`, no
    run started, no read of the PR, and that run's check posted again
    with the summary opening `Re-run from GitHub refused at <time>: a
    patroller is still working or waiting; re-run from the dashboard,
    which asks first`;
  - the `on_the_hill` gap case above also posts the speaking run's
    check again, in progress, its summary opening `Re-run from GitHub
    refused at <time>: a run started <n> s ago; re-run after <m> s`;
  - the `unfinished` case, with `noteRerunRefused` rejecting → 200 with
    the same `reruns`, the log line `re-running <repo>#<n>: could not
    note the refusal: …`, and no check write.
- **W4** Two signed deliveries fired together for one PR with a swept
  run, a `check_run` and a `check_suite` `rerequested`, against a fake
  GitHub whose `listOpenPulls` waits until one delivery has answered →
  that one 200 with `refused: "starting"` and no check write, then the
  other 202 with a `runId`, exactly one new run on the head, and the
  newest check on the head the new run's. The same with the held
  `listOpenPulls` then failing → one 200 `starting` and one 502, no
  run, no check write, and the claim released.
- **W6** The speaking run takes the claim: a PR with an open run, a
  newer `stopped` run and an older `landed` run, and a re-run whose
  `listOpenPulls` the fake GitHub holds → the open run's stored
  `rerunClaimedAt` set, the other two unset. A PR with no run, its
  unpatrolled neutral check clicked twice in a row → two neutral checks
  on the head, both `{ ignored: "unpatrolled" }`, and no RunDO call.
- **W5** One delivery naming two PRs into `main`, both owner PRs:
  - the first with a swept run, the second with a run 30 s old → 202,
    `reruns` holding the first's `runId` and the second's `refused:
    "gap"`, and one `listOpenPulls` request to the fake GitHub;
  - both refused → 200 with both entries;
  - the first started and the second's `pullState` failing → 502, the
    first's new run open.
- **W3** The doors are linked: `POST /api/runs/:id/rerun`, then within
  `RERUN_GAP_MS` a signed `check_run` `rerequested` for the same PR →
  the second `refused: "gap"`, and one open run on the head; the other
  way round, the delivery then the POST → 409 "a run started 0 s ago;
  re-run after 120 s".
- **U1** StepDetail: the re-run button shows on an open run's sweep step,
  between retry and bypass, and not on a stopped or landed run; the
  actions row shows with it alone.
- **U2** ActionButton: `onDone` gets the posted body on 202; a 409 shows
  `Could not re-run: ` and Dispatch's sentence as sent.
- **U3** The confirm step:
  - one agent `running` → "Stop the patroller not yet finished…"; two
    agents, for each of `queued`, held, `dispatched`, `running` and
    `stalled` → "Stop the 2 patrollers not yet finished…"; both with
    `Stop and re-run`; every agent terminal → "Replace this run's
    verdicts…" and `Replace and re-run`;
  - one agent held until 2026-12-03 10:20 UTC → the second sentence
    with `it` and `until 2026-12-03 10:20 UTC,` (one `UTC`); two held,
    at 10:20 and 10:50 → `all of them` and the 10:20 time; one held and
    one `running` → `1 of them`; none held → no second sentence;
  - while the row is open, retry and bypass are not rendered, the
    hint's id is the confirming button's `aria-describedby`, and a new
    snapshot in which an agent finishes leaves the text and label as
    they were;
  - nothing is posted before the confirming click; Cancel, and Escape,
    each post nothing and focus the re-run button again;
  - while the post is in flight, both buttons are disabled, and Escape
    leaves the row as it is;
  - a 409 after confirming → the row is gone, the re-run button is
    enabled and focused, the alert holds Dispatch's sentence, and retry
    shows again;
  - a snapshot that stops the run while the post is in flight → the
    busy button stays, and the 202 then calls
    `navigateTo("/runs/<runId>")`;
  - a snapshot that stops the run while the row is open → the row
    stays, and confirming posts; a 409 then closes it, shows no re-run
    button, and shows the alert with Dispatch's sentence in the actions
    row, focused, with no failed agent and no bypass on the step; picking
    another step and coming back shows neither; with a swept run and its
    log line `stopped · superseded by abc1234`, the sweep step's radio
    log shows that line.
- **U4** A 202 whose body has no `runId` → `navigateTo("/")`.
- **E1** e2e: on a swept run, clicking the re-run button and then
  `Replace and re-run` lands on the new run's page against the fake
  GitHub.

**Evidence a reviewer sees:** the tests above, with the fixture's
provenance in its header comment, and RB1's result in the PR. At the next
real limit hit, the run log reads as **Success** in "Why" says.

## Approaches

| Approach | Gains | Costs |
|---|---|---|
| **Hold the agent queued, release it after the reset, resume its session (picked)** | The check stays pending, so nothing reads as broken. It reuses the run's alarm and the owner retry's reset, and spends the turns before the refusal once. | A new transition, a deadline kind, two agent fields, a session store and two small routes. |
| The same, starting fresh at release | No session routes. | Every turn before the refusal is spent again; the owner asked to avoid that. |
| Fail, then retry automatically at the reset | Reuses `retryAgents` as is. | The check turns red for up to 5 h, then back to in progress. `onTick` and `nextAlarm` act only on open runs `on_the_hill` (machine.ts:243, :546), so a swept run needs a new alarm path. |
| Wait inside the job | Dispatch is untouched, and the session is still on the runner. | The job's 25-min timeout (basetobase-agent.yml:36) cannot cover a five-hour window, and a runner would be held for the whole wait. |
| Usage credits or a separate account | No code. | Credits cost money on every overage; the owner chose to keep the patrol on their account (2026-12-03). |

For §2:

| Approach | Gains | Costs |
|---|---|---|
| **A dashboard button and GitHub's own "Re-run", both through one `rerunPr` (picked)** | Owner-only like retry and bypass; reuses the start path's stop-and-repost; a re-run from either place is the same run in both, and GitHub's "Re-run" stops being a dead end. | One route, one button, `post` returning its body, one webhook trigger kind. GitHub's click has no confirmation. |
| The dashboard button alone | No webhook change. | GitHub keeps showing "Re-run" beside a failed check (Sources of **GitHub re-run**), and a click there resets the check suite to `queued` with nothing behind it, so the two places disagree. |
| Custom buttons on the check (GitHub's "requested actions") | A button of our own on GitHub, with our label. | A second button beside GitHub's own "Re-run", which still needs handling; neither can ask first. |
| Let retry take verdicts too | No new route. | A re-reviewed agent keeps the run's frozen description, so a new `For:` line still needs a push. |

## Delivery

- **§1** The usage-limit hold and resume, in one PR:
  - the shared stream reader, session id and formatter;
  - the forwarder report, session save and restore;
  - the routes, RunDO, machine and type changes;
  - the tests, the fixture and RB1;
  - the basetobase/ and forwarder/ CLAUDE.md bullets.
- **§2** The re-run, in its own PR: **rerunPr**, the route, the
  webhook trigger, the **Re-run claim** in machine.ts and RunDO,
  `speakingRun`'s move to shared/,
  `refOf`'s and the predicate's exports, `post`'s body,
  the button, their tests, and the CLAUDE.md lines. It
  lands after §1 **(designer's call)**, since its question reads §1's
  `holdUntil` (**Hold fields**) and `formatUtcMinute` (see Decisions).

## Decisions

- Build the hold, on the owner's own account **(owner)**, 2026-12-03.
  Why: a limit lifts by itself and blocks every open PR
  until noticed. Over: buying usage credits, which costs money on every
  overage, or a separate patrol account. Accepts: the patrol competes
  with the owner's own use.
- Resume the refused session at release **(owner)**, 2026-12-03: "how
  can we save the session for the subagent so that it does not waste
  tokens". Why: the turns before the refusal are spent once. Over:
  starting fresh. Accepts: a session upload and download per hold, and
  one uncached re-read of the history.
- A finished verdict stands when claude then exits non-zero on a limit
  **(owner)**, 2026-12-03. Why: the review is done. Over: holding
  regardless, which re-runs finished work. Accepts: a verdict written
  just before a refusal is taken as final.
- Count holds per agent for the whole run, outside `retries`
  **(owner)**, 2026-12-03. Why: a hold is not an attempt the owner made,
  and the owner's retry must not reset the cap the PR's code could
  otherwise renew (see **Hold fields**, Applies). Over: counting holds as retries, or resetting the cap
  on a retry. Accepts: a second counter, joined to `retries` for the
  event stride.
- The held agent's summary says when it paused and how long it waits
  **(owner)**, 2026-12-03: "also show the wait time and when it was
  paused due to out of limit". Why: the owner sees at a glance how long
  the PR is parked. The wait is the planned length, worked out once at
  the hold, so nothing ticks. Over: a live count of time waited, which
  would need the card to re-render each minute. Accepts: a longer
  summary line, with two full UTC times.
- No switch to turn the hold off without a deploy **(owner)**,
  2026-12-03. Why: a hold ends by itself within `MAX_HOLD_MS`, and a
  revert turns it off. Over: a config flag and its code path. Accepts:
  turning it off takes a deploy.
- Every dashboard re-run asks first, inline, and says what it discards
  **(designer's call; the owner said "go")**. Why: a re-run throws away
  work in progress or finished verdicts, and spends usage either way.
  Over: the browser's `window.confirm`, which no other dashboard action
  uses, ignores the theme and cannot be reached by the DOM tests; or
  asking only while agents work, which leaves the click that replaces
  every verdict unasked. Accepts: two clicks per re-run.
- Dispatch refuses a re-run of a PR within `RERUN_GAP_MS` of a run's
  start, by the newest run's age, and while another re-run of it is in
  flight, by an atomic claim on the speaking run's RunDO that is
  released when no run started **(designer's call)**. Why: GitHub may
  send a `check_run` and a `check_suite` delivery for one click, and
  each extra start spends a review of the owner's usage, the resource
  this design protects; RunDO already serializes its state, so the
  claim needs no new store. Over: a check alone, which lets two
  overlapping requests both start; a claim table in D1, which needs a
  migration; or a claim kept for the whole gap, which made the owner
  wait 2 min after a refused or failed try (UX-22). Accepts: a release
  that fails leaves the claim for up to `RERUN_GAP_MS`, and the refusal
  then says a re-run is starting when none is.
- `rerunPr` takes the door's name, derives GitHub's two rules from it,
  and posts the note itself **(designer's call)**. Why: the two rules
  always go together, so a name cannot be passed as a mismatched pair,
  and the note stays in pr.ts beside the refusal it explains and the
  sentence it quotes. Over: two booleans or a policy object, which can
  be passed as a mismatched pair; or the route posting the note from a
  run id `rerunPr` returns, which puts run-state work in a route that
  does none today (routes/github.ts:31-50), repeated by any later
  caller (QLT-22).
  Accepts: `rerunPr` knows its two callers by name.
- The gap's read takes every run of the PR, unbounded **(designer's
  call)**. Why: a PR's runs are a few dozen rows at most here (Scaling),
  read by an index, and only the owner's clicks make the read; the
  speaking run is then picked by the shared `speakingRun`. Over: one
  statement returning the newest open, else the newest landed, and the
  newest `created_at`, ordered and limited (SCL-10), which would write
  the speaking rule a third time, in SQL, the drift the move to shared/
  removes. Accepts: the rows grow by one per push, re-run or restart of
  the PR, with no retention rule for `runs` today (no `DELETE FROM
  runs` in dispatch/src or dispatch/migrations, searched 2026-12-03).
- The dashboard's `speakingRun` and `newestRun` move to shared/
  **(designer's call)**. Why: **rerunPr** must claim on the run the
  dashboard shows for the PR, and one function cannot drift from
  itself. Over: a third copy of the rule in pr.ts, beside the
  dashboard's and `listOwedDesigns`'s SQL (index.ts:100-103), which can
  drift from the dashboard's and claim on a run the owner is not looking
  at. Accepts:
  a new shared/ module the dashboard imports.
- Dispatch writes the re-run's refusals as sentences **(designer's
  call)**. Why: retry and bypass already show Dispatch's own text
  (ActionButton.tsx:39-42). Over: a map of codes in the button, which
  splits one message across two units. Accepts: the sentences live in
  pr.ts (`rerunSentence`), beside **rerunPr**, for both doors.
- Hold the agent queued with the check in progress **(designer's call)**.
  Why: the limit lifts by itself, and "Queued" is what the card already
  shows for an agent waiting to start (labels.ts:49). Over: fail and
  retry automatically, which turns the check red for up to 5 h and needs a
  new alarm path for swept runs. Accepts: a check that reads in progress
  for up to `MAX_HOLD_MS` with nothing running, its summary saying why.
- Detect the limit from claude's stream lines **(designer's call)**.
  Why: the event and the assistant `error` are documented SDK fields, and
  the event carries the reset time. Over: a regex on the message text, as
  `TOKEN_REJECTED_TEXT` does (run.ts:33), which breaks on rewording and
  gets "2:18am" with no date. Accepts: a Claude Code version that drops
  the fields degrades to today's plain failure.
- Hold only when claude exited non-zero **(designer's call)**. Why: the
  event alone does not say the run stopped. It carries `isUsingOverage`
  (see **Usage-limit signal**, Sources), so a refused plan limit can be
  served from usage credits while claude goes on. Over: holding on any
  refusal, which would throw away a review still running. Accepts: a
  refusal claude survives leaves only its log line.
- Release `HOLD_MARGIN_MS` after the reset **(designer's call)**. Why:
  see **Hold constants**, its Working. Over: releasing at the reset, which
  risks a second refusal that spends a hold. Accepts: that much more
  wait.
- Hold `FALLBACK_HOLD_MS` when no reset time is known
  **(designer's call)**. Why: the assistant `error` alone carries no
  time, and the limit may lift within it. Over: failing at once, today's
  behaviour, which blocks the PR until the owner notices, for a limit
  that may lift in minutes. Accepts: up to `MAX_USAGE_HOLDS` jobs spent on
  a limit that outlasts them.
- Wait at most `MAX_HOLD_MS` **(designer's call)**. Why: that covers the
  `five_hour` window, and the other limit types 2.1.292 names are
  `seven_day` ones (**Usage-limit signal**, Sources), which need the
  owner to change the token or plan. Over: waiting until any reset, which
  leaves a PR pending for days with no signal to the owner. Accepts: a
  weekly limit fails at once, as today, with its reset time in the
  reason.
- At most `MAX_USAGE_HOLDS` holds per agent per run **(designer's
  call)**. Why: it bounds a misread or forged signal; see **Security**.
  Over: no cap, which lets the PR's own code hold its review forever.
  Accepts: a fourth limit in a row fails and needs the owner.
- Release every held agent at its own time, with no stagger
  **(designer's call)**. Why: at most 14 jobs, the load of pushing every
  open PR at once. Over: a scheduler that spreads releases, which adds a
  queue to the run's alarm for a burst GitHub already queues. Accepts: a
  burst of jobs at a reset.
- Rotate the nonce at the hold and leave the job alone
  **(designer's call)**. Why: the old job's failure step
  (basetobase-agent.yml:89-118) must not fail the held agent, and the job
  is already ending after its report. Over: cancelling it as
  `retryAgents` does (machine.ts:364), which marks the job cancelled
  instead of failed. Accepts: that step logs a 403, as after an owner
  retry today.
- Keep the session id out of the socket snapshot **(designer's call)**.
  Why: it names a stored object; `nonces` is kept out the same way. Over:
  a field on `AgentSnapshot`, which sends it to every dashboard socket.
  Accepts: one more map on `RunState`.
- Constants in machine.ts beside `STALL_MS` **(designer's call)**. Why:
  the run's other clocks live there (machine.ts:23-26). Over: keys in
  config/basetobase.json, which need config validation for values only
  tests change. Accepts: changing one needs a deploy.
- Log the refusal as an event **(designer's call)**. Why: it is the only
  trace of a refusal claude survives on usage credits, and it puts the
  reset time in the dashboard log. Over: logging nothing, which leaves
  the transcript as the only trace. Accepts: one more event per refusal.
- Times in UTC **(designer's call)**. Why: the same text goes to the
  GitHub check, where the viewer's zone is unknown. Over: the viewer's
  zone on the dashboard only, which shows two forms of one time. Accepts:
  the owner converts.
- §1 in one PR **(designer's call)**. Why: either half deployed first
  behaves as today (see "Failure and rollback"), and Base to Base's files
  are unpatrolled until milestone M5 (CLAUDE.md:16). Over: a Dispatch PR
  then a forwarder PR, which doubles review and release. Accepts: a
  larger diff.
- Re-run from the dashboard and from GitHub's own "Re-run", linked
  through one **rerunPr** **(owner)**, 2026-12-03: "wouldn't it be better
  to have the functionality linked so they are showing the same state",
  then "yes". Why: GitHub already shows "Re-run" beside a failed Base to
  Base check, and a click there today resets its check suite to `queued`
  with nothing behind it; one function behind both doors makes either
  click the same run in both places, and the gap counts both. Over: the
  dashboard alone. Accepts: GitHub's click has no confirmation, so it
  replaces finished verdicts at once.
- GitHub's "Re-run" replaces a run only when every patroller has
  finished **(owner)**, 2026-12-03: "Finished only". Why: GitHub cannot
  ask first, so a click there must not throw away work in progress or a
  waiting agent's saved session. Over: re-running any patrol on a
  GitHub click. Accepts: re-running a working or waiting patrol is a
  dashboard action.
- A refused GitHub re-run is noted on the check **(owner)**, 2026-12-03:
  "Note on the check". Why: the click otherwise leaves the suite
  `queued` with no word of why. Over: silence, with the reason only in
  the App's delivery log. Accepts: one check write per refused click.
- The note is posted for `gap` and `unfinished` only, only on an open
  run, and shown only while the check is in progress **(designer's
  call)**. Why: those refusals leave a run standing whose check GitHub
  shows; `starting` has a re-run in flight that posts its own check;
  a concluded check would carry a sentence no longer true (UX-21); the
  others change the check themselves or have none (`draft` and `base` stop the runs,
  `unpatrolled` posts its check again, `stale` is a head the PR left,
  `author` is no run of ours). A stopped or landed run never writes its
  check again (`askCheckRepost`, machine.ts:452-455), so it cannot cover
  a newer check on the head. Over: a note on every refusal, which needs
  a check write for runs that have none, or on a stopped run. Accepts: a
  click on a draft PR's check leaves the suite `queued`, as every click
  does today, and the App's delivery log says why (**GitHub re-run**,
  step 5). So does a GitHub click refused `starting` when the re-run
  it gave way to then starts nothing, a refusal or a GitHub failure
  within the same few seconds (UX-23): a repost for it could land the
  replaced run's check after the new run's, which is why `starting`
  gets no note.
- GitHub's door acts on the owner's click only **(designer's call)**.
  Why: the dashboard's door is owner-only, so both doors then have one
  caller, and no claim about who else GitHub lets re-run a check is
  needed. Over: whoever GitHub lets click it, which rests on who GitHub
  lets re-run a check, unconfirmed here (docs.github.com is not
  reachable), and gives GitHub's door callers the dashboard's lacks.
  Accepts: anyone else's click
  is ignored and leaves the suite `queued`, as every click does today.
- Both `check_run` and `check_suite` `rerequested` start a re-run
  **(designer's call)**. Why: which of GitHub's buttons sends which was
  not observed here, and both ask to run this check again. Over: one of
  them, which could leave a button a dead end. Accepts: a second payload
  shape to read.
- The PRs come from the payload's `pull_requests`, into the default
  branch, at most `RERUN_PRS_MAX` **(designer's call)**. Why: both
  events carry them; a suite has no `details_url` to name a run; and
  **rerunPr** reads each PR fresh. 3 is a chosen bound on one delivery's
  reads, and the door reads the PR list once for all of them. Over: the
  run id in a check run's `details_url`, which a suite and the
  unpatrolled neutral check lack. Accepts: a fork's head lists no PR
  (Sources), and Base to Base patrols none.
- `toTrigger` takes the check's name and the App id through `Identity`,
  and `RERUN_PRS_MAX` lives in webhook.ts **(designer's call)**. Why:
  webhook.ts imports nothing today, a parser its tests load alone, while
  machine.ts imports shared/ and github/ modules (machine.ts:1-21);
  taking `CHECK_NAME` from machine.ts would load all of them into the
  parser. machine.ts's import of webhook.ts (machine.ts:21) is type-only
  and erased at build, so this is no run-time cycle, only a pair of files
  that would name each other. The route already imports from run/
  through pr.ts (pr.ts:12). Over: moving `CHECK_NAME` to shared/, which
  every other reader would then follow. Accepts: one more field the
  route fills.
- A re-run reads the PR fresh, through the cron's read, and starts a
  whole new run with the existing `retarget` flag **(designer's call)**.
  Why: the no-op pushes exist because the run's description is frozen at
  its start (CLAUDE.md:32), and `listOpenPulls` plus `refOf` already
  build a full `PullRequestRef`; `pullState` lacks the body
  (github/client.ts:18-26). Over: a new single-PR GitHub read, and a second
  flag that does what `retarget` does. Accepts: one list call per
  re-run, and a parameter whose name says less than it does.
- The old run stops `superseded by <sha7>`, as today **(designer's
  call)**. Why: `stopReason` cannot tell a re-run from a racing start,
  so a re-run-specific reason would mislabel those. Over: a
  `re-run on <sha7>` reason, which also shows on runs no re-run stopped.
  Accepts: the old run's reason names its own head.
- A re-run whose reconcile fails answers 202 and leaves the old run to
  the next cron tick **(designer's call)**. Why: the new run exists, and
  the cron already closes this window for a push (pr.ts:163-178). Over:
  answering 502, which invites a second re-run that the gap then
  refuses; or retrying the reconcile inside the request. Accepts: up to
  5 min with two open runs on the head. An owner retry on the old run in
  that window reposts its check until the tick, after which the open
  run's check is the newest again.
- The re-run's question is fixed when it opens **(designer's call)**.
  Why: the owner confirms what they read, and a count changing under
  the pointer, or a label flipping under a focused button, would not be
  that. Over: live text, which can change the count or flip the label
  while the owner reads or is about to click. Accepts: the text can be a
  little stale. The row likewise stays open whatever the socket says,
  so the re-run's own stop cannot take the busy button away before its
  answer.
  Dispatch acts on the run as it is, and its refusals say what changed.
- The button opens the new run **(designer's call)**. Why: a pinned
  `/runs/:id` page would otherwise sit on the stopped run. Over: staying
  on the old page, which shows only "stopped". Accepts: `ActionButton`
  gains an optional callback and `post` returns its body.
- A held card keeps the queued tone **(designer's call)**. Why: a hold is
  waiting, not failing, and its summary says until when. Over: the warn
  tone, which reads as something for the owner to fix. Accepts: a held
  card and a card waiting for its job look alike apart from the summary.

- Keep the session bundle in the `TRANSCRIPTS` KV namespace, under
  `sessions/`, for a day **(designer's call)**. Why: it is the store the
  Worker already has, and the prefix keeps it from the transcript route.
  Over: a new R2 bucket, which adds a binding and a setup step for one
  object per hold. Accepts: KV's 25 MiB value cap and its eventual
  consistency, both covered (**Session routes**).
- Bundle the session folder whole, as gzipped JSON lines of path and
  text that the forwarder writes and reads itself **(designer's
  call)**. Why: a session that ran tools keeps files beside its
  `.jsonl`; the save already reads each file to redact the token; and a
  restore that writes each file itself, at a checked path, can hold no
  link and stops at a size. Over: uploading the `.jsonl` alone, which
  loses saved tool results; or `tar`, which needs its verbose listing
  parsed to refuse links, and a bound added outside it. In GNU tar 1.35
  (this machine, 2026-12-03), `tar -tzf` listed a symlink and a hard
  link by name alone. `tar -tvzf` showed their types, but as `name ->
  target` and `name link to other`, text that can also occur inside a
  name. `tar -x` writes what the archive holds, so an unpacked-size cap
  would need a separate pass. Extracting first and walking the result
  with `lstat` checks only after the bytes are written. Accepts: a
  format of our own in session.ts, and files read as UTF-8 text, which
  is what claude writes there.
- The session PUT requires a `Content-Length` and stores through a
  `FixedLengthStream` **(designer's call)**. Why: R2 refuses a stream of
  unknown length, no source found says whether KV does, and a known
  length suits both. The Worker then holds no bundle, where 14 buffered
  at a reset could pass an isolate's 128 MB. Over: `readBody`, as the
  transcript route does, which buffers each bundle; or a byte-counting
  stream, whose length KV is not told. Accepts: the forwarder reads the
  bundle into memory to send it, as it reads the transcript, and a
  chunked upload is refused with 411.
- Session code in its own module, forwarder/src/session.ts
  **(designer's call)**. Why: run.ts holds the job's lifecycle, and
  bundling, unbundling and the resume prompt are a separate concern, as
  the prompt is in prompt.ts. Over: adding them to run.ts, which already
  runs the whole job (brief, stdout, deadline, cancel, report) and would
  mix that with file formats and path checks. Accepts: one more file,
  named in forwarder/CLAUDE.md.
- A refused resume falls back to a fresh run in the same job, within
  the same deadline **(designer's call)**. Refused means claude exited
  non-zero before any answer, having printed no `init` line (it could
  not load the session) or an API error it did not retry (the API
  refused the resumed request). Why: the PR must not be blocked by a
  session that will not load, and 2.1.292 shows both refusals in exactly
  these shapes (**Session restore**, Sources). The batcher is flushed
  first, so a 410 already on its way stops the fallback. Over: a plain
  failure, which brings back the owner's retry this design removes; a
  fresh run after any failure before the first answer, which would also
  retry crashes and outages the non-goals leave to the owner; or a
  fresh run after any failed resume, which spends a resumed run's work
  again. Accepts: a resumed run that did work and then failed needs the
  owner's retry, and the second run has only what remains of the
  deadline.
- §2 lands after §1 **(designer's call)**. Why: §2's re-run question
  names the hold, which reads §1's `holdUntil` and `formatUtcMinute`,
  and U3's held cases need both. Over: §2 first with the held sentence
  left for a follow-up PR, which ships a question that says nothing of
  a hold and adds a third PR; or the held sentence in §1's PR, which
  makes §1 edit §2's button. Accepts: §2 waits for §1 to merge.
- Delete a session when its **Resume store** entry goes **(designer's
  call)**. Why: storage then counts live agents, not a day of holds.
  Over: the TTL alone, under which several incidents and re-runs in a
  day add up with no bound but the TTL; or a shorter TTL, which still
  counts a window of holds. Accepts: one KV delete per hold, best
  effort, with the TTL behind it.
- Two session routes beside the transcript's **(designer's call)**.
  Why: the transcript PUT answers a stopped run (do.ts:96-100), but the
  session GET must answer only the released job, so they share no gate.
  Over: one route with a `kind` parameter, which carries both gates.
  Accepts: one more route pair; the session PUT records nothing in the
  run, since the failure body's `session` is the record.
- `holdUntil` and `usageHolds` stay on `AgentSnapshot` **(designer's
  call)**. Why: the agent's clocks, `dispatchedAt`, `briefedAt` and
  `retriedAt`, live there (types.ts:64-77), and `deadlinesOf` reads the
  agent alone (machine.ts:611). Over: a private map, which gives
  `deadlinesOf` a second input. Accepts: two numbers on every snapshot,
  of which the dashboard reads only `holdUntil` (§2's re-run question).
- The Resume store entry lasts until the released job's first events
  **(designer's call)**. Why: a retried brief (run.ts:75) must still
  resume, and an owner retry must not. Over: clearing it at the brief,
  which loses the resume to one lost response. Accepts: a GitHub re-run
  of a job that has not yet sent events resumes too.

## Left to the builder

- The name of the helper that **onUsageLimit** and `retryAgents` share.
- Trimming the fixture's `init` line to the fields the tests read.
- The name of the session PUT's store step, which A2 calls directly.
- The staging folder's exact prefix under `<config>/projects/`.

## Design review

Panel: GOAL, BLD, QLT, SCL, INF, SEC, FUN, UX, DSN. Why: a full design whose §2 adds a button to the run page, so every lens.

Round 1:
Pre-check: 25 found, 25 fixed (13 on §1, then 12 once §2 was added)
- GOAL-1 §2's Re-run releases a held agent early, which a non-goal and a Decision rule out: revised Goals, non-goals, anti-goals
- GOAL-2 Anti-goal 'Throwing away a verdict claude finished' contradicts goal 3 and the re-run Decision: revised Goals, non-goals, anti-goals
- GOAL-3 Goal 3's 'with the PR as GitHub has it now' has no test that the fresh description is used: revised How we'll know it works
- GOAL-4 Success line 'no commit on the PR exists only to restart its patrol' cannot be checked against the PR: revised Why
- GOAL-5 The cheapest alternative, letting the account serve refusals from usage credits, is not weighed: owner: build the hold on the same account, not served from usage credits
- GOAL-6 The Limit log line event serves no goal, and its Decision's job-log claim is already met elsewhere: defended: the log event is the only trace of a refusal claude survives on credits; its purpose is in Decisions
- GOAL-7 Re-run stop reason is a new string no goal asks for and the design does not justify: revised Fit with existing features
- BLD-1 Re-run route cannot build a PullRequestRef from what the repo's single-PR read returns: revised API contract
- BLD-2 U2 relies on ActionButton tests that do not exist: revised API contract
- BLD-3 No test file is named for R1-R4, P1, U1, U2, E1: revised How we'll know it works
- BLD-4 onUsageLimit leaves run-level state and effects that retryAgents handles open: revised Fit with existing features
- BLD-5 `usageLimit` validation edge cases and check order are open: revised API contract
- BLD-6 Forwarder's merge of a second, different resetsAt is unstated: revised Fit with existing features
- QLT-1 Re-run route has no single-PR read and no stated place to build the PullRequestRef: revised Re-run route
- QLT-2 `re-run on <sha7>` claim is false: retarget and racing starts also leave two open runs on one head: revised Re-run button
- QLT-3 mapMessage cannot call `usageLimitOf(line: string)`, and the "one parse per line" bound is false: revised Limit log line
- QLT-4 The step-actions wrapper that must hold the new button renders only for failed agents or a bypass: revised Re-run button
- QLT-5 Helper scope omits the rest of what retryAgents resets, and the attempt number is ambiguous: revised Rebuild helper
- QLT-6 New `fresh` option beside `retarget`, which already skips the duplicate check: revised Session restore
- QLT-7 Widening `retries` leaves StepDetail's retries-keyed buttons unstated: revised Fit with existing features
- QLT-8 Hold state placed on the socket-visible AgentSnapshot, which no dashboard code reads: defended: `holdUntil` and `usageHolds` stay on `AgentSnapshot` beside the agent's other clocks (Decisions)
- SCL-1 10x and the synchronized release are not worked; herd cost has no numbers: defended: every held agent is released at its own time with no stagger; at most 14 jobs, the load of pushing every open PR at once (Decisions)
- SCL-2 usageLimitOf adds a second full JSON.parse of every stdout line; Bounds claims one: revised Usage-limit signal
- SCL-3 Re-run cost per click is understated and concurrent starts are guarded only per page: revised Scaling
- INF-1 No unit price or monthly total for the extra Actions jobs: revised Infrastructure and dependencies
- INF-2 Cloudflare Workers/Durable Object limits and prices unstated: revised Infrastructure and dependencies
- INF-3 Re-run route is a pay-per-use start with no volume cap: revised API contract
- INF-4 No way to switch the automatic retry off without a deploy: owner: no switch to turn the hold off; it ends by itself within `MAX_HOLD_MS`
- INF-5 Dependency on Claude Code's undocumented-in-pin stream shape, with free-text-free fallback unpriced: revised Infrastructure and dependencies
- SEC-1 Forging rests on a false boundary: PR code shares the runner with claude and the forwarder, so it can forge a limit: owner: holds are counted per run, outside the retry count
- SEC-2 POST /api/runs/:id/rerun is a costly route with no server-side rate limit: revised API contract
- SEC-3 Re-run route's :id path input has no stated format or size bound: defended: `:id` is unchecked, as on every `/runs/:id` route (Security)
- FUN-1 formatUtcMinute 'Fails: None' is false: a finite resetsAt can make it throw and crash the forwarder: revised Fit with existing features
- FUN-2 Rollback claim contradicts deadlinesOf and the stored alarm; no test runs the rollback: revised Failure and rollback
- FUN-3 The Success criterion (released agent's verdict sets the check) has no end-to-end test: revised How we'll know it works
- FUN-4 No test of multiple agents with a hold: alarm minimum, partial release, sibling verdict, concurrent or repeated reports: revised How we'll know it works
- FUN-5 A verdict claude already wrote is discarded when claude exits non-zero on a limit; anti-goal says 'throwing away a verdict': owner: a verdict claude already wrote stands
- FUN-6 Re-run route tests miss most 409 reasons, a run with no PR, a stopped run id, and concurrent or repeated calls: revised How we'll know it works
- FUN-7 `/agent/failure` validation edges unspecified: `{}`, null, arrays, negative, zero, huge; no test of 410: revised API contract
- FUN-8 'attempt <retries + 1>' in the hold's log lines is ambiguous, and no test asserts the text: revised Failure and rollback
- UX-1 onDone(body) cannot work: post() returns void and the design does not change it: revised Re-run button
- UX-2 Re-run stops a live run and discards held or running work with no confirmation or undo: revised Re-run button
- UX-3 409 errors reach the person as bare internal tokens with no next action: revised Re-run route
- UX-4 Decision 'owner cannot release early... waits out the hold or pushes' contradicts section 2's Re-run: revised Decisions
- UX-5 Focus after click, refusal and navigation is not stated: revised Re-run button
- UX-6 Where the button is reachable and the in-between states are not stated: revised Re-run button
- UX-7 Re-run patrol sits beside 'Retry the failed patroller': two buttons for 'run again': revised Re-run button
- UX-8 Wait time shown only as 'UTC' with no reason given: defended: times stay in UTC, since the same text goes to the GitHub check, where the viewer's zone is unknown (Decisions)
- DSN-1 Re-run's place in the actions row and the row's render condition are not settled: revised Re-run button
- DSN-2 'Re-run patrol' sits beside 'Retry the failed patroller' with nothing telling them apart: revised Re-run button
- DSN-3 The held agent's card is unspecified: identical to an ordinary queued card, cause only in 13px muted text: defended: a held card keeps the queued tone, since a hold is waiting, not failing, and its summary says until when (Decisions)
- DSN-4 One-click Re-run is offered on a running or held run with no confirmation: revised Re-run button
Owner rulings in round 1 also added a new ask: resume the refused session.
Pre-check r2: 10 found, 10 fixed

Round 2:
- GOAL-8 Anti-goal says a re-run discards verdicts 'after a confirmation', but a run whose verdicts are all in gets none: revised Goals, non-goals, anti-goals
- GOAL-9 Goal 1's resume is unproven for a session that ran tools, the case 'Wasted work' cites, and is left to the builder: revised Left to the builder
- GOAL-10 A Resume store entry outlives a lost release, so an owner retry resumes the session, which a non-goal forbids: revised Goals, non-goals, anti-goals
- BLD-7 A resumed claude that fails for another reason has no defined outcome: revised Fit with existing features
- BLD-8 GET /agent/session needs a RunDO method that the design does not name: revised API contract
- BLD-9 onUsageLimit drops jobUrl, so the cap-exceeded failure loses its job link: revised Fit with existing features
- QLT-9 The Resume store entry outlives a failed release, so an owner retry can resume, contradicting 'owner retries have no resume': revised Brief resume
- QLT-10 Two new session routes and two client methods beside the transcript route and `transcript()`: defended: two session routes beside the transcript's, since the session GET answers only the released job and the transcript PUT a stopped run (Decisions)
- QLT-11 The resumed session's own prompt names the old job's verdict path; the design does not show the new job's path is the same: revised Session restore
- QLT-12 The route's own GitHub reads are outside `fromGitHub`; the design does not say what maps their failures to 502: revised Re-run route
- SCL-4 Session store is costed as R2 / a bucket; TRANSCRIPTS is a KV namespace: revised Infrastructure and dependencies
- SCL-5 25 MiB session bodies are buffered whole in the Worker; typical size and concurrency not stated: revised Session routes
- INF-6 Session objects go in a KV namespace, not an R2 bucket: revised Infrastructure and dependencies
- INF-7 RERUN_GAP_MS has no stated place or default, and the gap sees open runs only: revised Re-run route
- SEC-4 Session file is uploaded without the OAuth-token redaction the transcript gets, so the token can land in storage: revised Security
- SEC-5 Session store misnamed (KV, not R2), readable through the owner's transcript route, and kept 30 days after its one restore: revised Security
- FUN-9 A retried brief request loses the resume, so the job silently starts fresh and re-spends the turns: revised API contract
- FUN-10 A Resume store entry survives a failed release and resumes the owner's retry, against the non-goal: revised API contract
- FUN-11 A claude that refuses `--resume` turns the hold into a plain failure; the fallback covers only download and path errors: revised API contract
- FUN-12 No test that a resumed job refused again saves its session and resumes a second time; the resumed run's session id is unobserved: revised How we'll know it works
- FUN-13 R5 is sequential; the gap is check-then-act and two overlapping re-runs have no stated or tested outcome: revised How we'll know it works
- FUN-14 Re-run confirmation rule omits `dispatched` and `stalled` agents; U3 tests only a queued one: revised Elements of §2
- UX-9 Where the 409 reason-to-sentence mapping lives is not stated: revised Re-run button
- UX-10 Confirm trigger omits in-flight statuses and contradicts the anti-goal: revised Re-run button
- UX-11 A fixed 2-minute 'busy' refusal lands the person on a page whose button is guaranteed to refuse: revised Re-run route
- UX-12 A native window.confirm, with no precedent in the dashboard: revised Re-run button
- DSN-5 Native window.confirm is a new pattern; nothing in the dashboard uses a confirmation: revised Re-run button
- DSN-6 Confirmation set 'queued, running or held' omits dispatched and stalled agents: revised Re-run button
- DSN-7 Anti-goal promises a confirmation before verdicts are discarded; the button asks only while agents work: revised Goals, non-goals, anti-goals
- DSN-8 The `duplicate` refusal shows a bare word where every other refusal reads as a sentence: revised Re-run button
Pre-check r3: 9 found, 9 fixed

Round 3:
- GOAL-11 Success line is met by a release whose resume failed and started fresh, so it does not check goal 1: revised Why
- GOAL-12 Re-run route accepts two open runs on one head (R4, R7), which an anti-goal forbids: revised Goals, non-goals, anti-goals
- BLD-10 Session PUT streams a length-unknown transform into KV with no stated way to give KV a length: revised API contract
- BLD-11 pullRefOf's return value and error signal are unnamed, though the route also needs its GitHub client: revised API contract
- QLT-13 New `capped` stream beside `readBody`, and its fit with KV's put is not checked: revised Session routes
- QLT-14 Session save, restore and archive checks are added to run.ts with no stated home: revised Session save
- SCL-6 KV put of a byte-counted stream: length source not stated: revised Session routes
- INF-8 KV put is given a stream of unknown length: revised Session routes
- SEC-6 Restore's `tar -tzf` listing cannot detect symlinks or hardlinks, so 'cannot write outside its session's folder' is unmet: revised Security
- FUN-15 Resume-refused fallback keys on 'no assistant line', which API errors defeat; cancel, stop and the deadline are unguarded; the clock is unbounded: revised Elements of §2
- FUN-16 PUT /agent/session streams a counting transform into KV; the design does not say how KV gets a length: revised API contract
- FUN-17 M12 asserts the Resume store entry is gone after `never dispatched`, but the stated removal points do not include onTick's failure path: revised API contract
- UX-13 What the inline confirm shows and focuses after a refusal is not stated: revised Re-run button
- UX-14 Confirm text: frozen at the click or live, and not tied to its button for assistive tech: revised Re-run button
- DSN-9 Inline confirm layout in the flex actions row is not drawn: hint squeezed beside buttons, retry and bypass still shown: revised Re-run button
- DSN-10 Focus goes to the confirming button; nothing ties the hint text to it for assistive technology: revised Re-run button
- DSN-11 Confirm text 'the <n> patrollers' reads '1 patrollers' for one agent: revised Re-run button
Pre-check r4: 8 found, 8 fixed

Round 4:
- GOAL-13 Step 8 retries a crash or API error that comes before a resumed run's first answer, which a non-goal rules out: revised Session restore
- BLD-12 Step 8's `answered` flag rests on an unobserved claim about what a resumed claude prints: revised Session restore
- QLT-15 Token redaction is a private closure in run.ts; `saveSession` has no stated access to it, implying a duplicate: revised Session save
- QLT-16 SESSION_DIR and SESSION_MAX_BYTES are read by Dispatch and the forwarder; no shared home is named: revised Session routes
- INF-9 KV storage not counted: 14 x 25 MiB of sessions beside 30-day transcripts: revised Infrastructure and dependencies
- FUN-18 Bundle reads every file under `<id>/` as UTF-8 text; behaviour for a non-UTF-8 file is open and untested: revised Session restore
- FUN-19 The store step maps every KV rejection to 400 and no test injects a KV failure; save and restore have no time bound: revised Session routes
- FUN-20 Step 8's 'unwanted' guard races the events flush, so F11's 410 case is not deterministic as specified: revised Session restore
- UX-15 The re-run stops its own run, so the busy button can vanish before the 202 and focus is lost: revised Re-run button
- UX-16 The confirm text calls held agents 'still working'; a re-run during a hold is refused by the same limit: revised Re-run button
- DSN-12 Cancel and Escape while the confirming button is busy are not specified: revised Re-run button
- DSN-13 The full-width hint needs a rule the design does not name; `.hint` has no flex-basis: revised Re-run button
Pre-check r5: 6 found, 6 fixed

Round 5:
- GOAL-14 Delivery says §2 does not depend on §1, but §2's re-run question reads §1's holdUntil and formatUtcMinute: revised Delivery
- BLD-13 SESSION_DIR is exported as a regex 'with no `..`' that a regex constant cannot express: revised Session id
- QLT-17 `initSeen`, `answered` and `apiRetried` are detected inline in run.ts, beside stream.ts readers that already classify the same lines: revised Resume signal
- SCL-7 Storage bound of 14 x 25 MiB counts open agents, but session keys outlive them for a day: revised Session drop
- INF-10 Claude cost omits the refused-resume fallback's full fresh review: revised Infrastructure and dependencies
- UX-17 A refusal on a run that stopped meanwhile is never shown, so the person's click ends with no answer: revised Re-run button
- DSN-14 Hold sentence prints 'UTC UTC': `<time>` already ends in UTC and the template adds it again: revised Re-run button
Pre-check r6: 4 found, 4 fixed

Round 6:
- BLD-14 saveSession returns a dir the route may reject, and a 400 would drop the whole failure report: revised Session save
- BLD-15 Hold fields and a Decision still say the dashboard does not read holdUntil, which §2's question now reads: revised Hold fields
- QLT-18 `saveSession` sends `dir` unchecked; a name outside the narrowed SESSION_DIR turns the whole hold report into a 400: revised Session save
- QLT-19 RunDO gains its first KV use and a third hand-written session key: revised Session id
- FUN-21 Session drop at the first events report can delete the bundle the same job just saved, after a fast second refusal: revised Session save
- FUN-22 A `dir` that fails SESSION_DIR 400s the whole usage-limit report; the forwarder does not check it before sending: revised Session save
- DSN-15 Alert on a stopped run has no row to live in: step 1's row condition ignores rerunTouched: revised Re-run button
Pre-check r7: 3 found, 3 fixed

Round 7:
- BLD-16 Session save's place in finish() does not say whether it is cancellable or skipped when the agent is unwanted: revised Session save
- QLT-20 `sessionKey` is placed in shared/src/stream.ts, but only Dispatch reads it; the design keeps its own TTL out of shared for exactly that reason: revised Session routes
- FUN-23 SESSION_ID was tightened to a strict UUID so an id cannot act as a flag, but no test fails if it is not: revised How we'll know it works
- FUN-24 Session save after the drain has no stated guard for a 410 or a drain that times out, and the timeout outcome is untested: revised Session save
- UX-18 On a swept run's stop, the cards carry no stop reason; the claimed place for it is wrong: revised Re-run button
Pre-check r8: 1 found, 1 fixed

Round 8:
Quorum: GOAL, BLD, QLT, SCL, INF, SEC, FUN, UX, DSN clear on revision 8.

Sign-off, 2026-12-03: the owner asked for two changes, written into
Decisions as **(owner)**, so revision 9 goes back to the panel: the
held agent's summary says when it paused and how long it waits
(onUsageLimit, step 5); GitHub's own "Re-run" on the check goes
through the dashboard's re-run, one **rerunPr** behind both (rerunPr;
GitHub re-run).

Round 9:
- GOAL-15 Anti-goal, non-goal and Decision say a re-run comes after a confirmation, but GitHub's door has none: owner: "Finished only": GitHub's "Re-run" acts only when every patroller has finished
- QLT-21 toTrigger needs CHECK_NAME from run/machine.ts, which imports from webhook.ts; and RERUN_PRS_MAX has no home: revised GitHub re-run
- SCL-8 One owner action may send a check_run and a check_suite delivery; the gap is not atomic: revised Re-run claim
- SCL-9 rerunPr calls listOpenPulls once per PR inside the delivery's loop: revised GitHub re-run
- INF-11 RERUN_PRS_MAX has no stated place it is set: revised GitHub re-run
- FUN-25 W2 and W3 never send a delivery with two PRs or two overlapping deliveries; the design states outcomes for both: revised Re-run claim
- UX-19 GitHub's Re-run stops live runs and discards verdicts with no confirmation or undo, unlike the dashboard's: owner: "Finished only": GitHub's "Re-run" acts only when every patroller has finished
- UX-20 Refusals and ignored clicks on GitHub show the person nothing and give no next action: owner: "Note on the check": a refused GitHub click is noted on the check
- DSN-16 Held summary is a 3-part, ~85-character string in a 200px card, with the pause time first and the retry time second: defended: the owner chose the text and its order; how the card reads is stated in onUsageLimit, step 5
Owner, 2026-12-03: GOAL-15 and UX-19, "Finished only"; UX-20, "Note on the check".
Pre-check r10: 4 found, 4 fixed

Round 10:
- GOAL-16 Anti-goal now forbids automatically throwing away work in progress, but §1 deletes a held agent's saved session on its own: revised Goals, non-goals, anti-goals
- BLD-17 RERUN_GAP_MS lives in pr.ts, but machine.ts's rerunRefusalOf now reads it and pr.ts imports machine.ts: revised Re-run claim
- BLD-18 R7's expected wording depends on an interleaving the rewritten test no longer controls: revised How we'll know it works
- QLT-22 The refusal note is posted by the route from a `runId` that `rerunPr` returns for that use, and the door policy is passed as a name: defended: the door's name stays, since its two rules always go together; rerunPr now posts the note (Decisions)
- QLT-23 How one `listOpenPulls` answer is kept for a delivery's `rerunPr` calls is not stated: revised GitHub re-run
- FUN-26 Claim after a GitHub failure, speaking-run choice and no-run claim have no test: revised How we'll know it works
- FUN-27 Atomicity argument ignores the awaits before step's load, and D8 does not exercise them: defended: each call's `load` to `put` holds no other await and the input gate defers the other call's events, so one caller is admitted (Re-run claim, step 3)
- UX-21 The refusal note stays in the check's text after the check concludes, where its sentence is no longer true: revised Re-run claim
- UX-22 The claim is kept when the re-run then fails or is refused, so fixing the cause still meets 'a re-run was asked': revised rerunPr
Pre-check r11: 5 found, 5 fixed

Round 11:
- SCL-10 The gap read returns every run of the PR, with no bound, no ordering and no stated row count: defended: a few dozen indexed rows at most, the read merges and title edits already make (Scaling; Decisions)
- FUN-28 W2's refusal-note bullets do not say which check state they hit; M15's swept case is untested end to end: revised How we'll know it works
- FUN-29 A failing release and a failing note are specified but nothing says how a test makes them fail: revised rerunPr
- UX-23 A GitHub click refused `starting` shows nothing, and stays that way if the re-run it deferred to fails: defended: an accepted residual beside the draft case, since a repost for `starting` could land the replaced run's check last (Decisions)
Pre-check r12: 2 found, 2 fixed

Round 12:

Quorum: GOAL, BLD, QLT, SCL, INF, SEC, FUN, UX, DSN clear on revision 12.
