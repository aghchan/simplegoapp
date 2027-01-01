# plugins/ — Claude Code plugins published from this repo

- Marketplace: `.claude-plugin/marketplace.json` at the repo root lists each plugin. Source `./plugins/<name>`.
- `standard/` (`standard@simplegoapp`): the development standard. Delivered as a claude.ai account plugin; projects declare nothing.
- Plugin layout: `.claude-plugin/plugin.json`, `hooks/hooks.json` and `hooks/session-start`, `rules.md`, `review/block.md`, `skills/<name>/SKILL.md`.
- `rules.md` is the single source of the session rules. The hook injects it at session start; skills refer to it and never copy it.
- The hook reads `rules.md` and escapes it with bash builtins only, no external command. It finds its plugin root from `$0`.
- House style binds every agent-read file (`rules.md`, `SKILL.md`, `precheck.md`, the lenses, `_challenge.md`): one imperative rule per line, with its reason in a short clause where the rule would look arbitrary without it. No preamble, hedging or politeness.
- The ≤40-line cap binds `rules.md`, `precheck.md`, the lenses and `_challenge.md`.
- `skills/system-design/template.md` is a fill-in document, exempt from the 40-line cap.
- No CLAUDE.md inside a plugin: the plugin ships to other repos. Context for editing it lives here.
- Bump `plugin.json` `version` on each release. Account sync pulls only new versions.
- `plugins/standard` is also a Go package (`doc.go`, `standard_test.go`) so `go test ./plugins/...` covers the hook, `rules.md`, `review/block.md` and its byte-for-byte copy in the root `REVIEW.md` (change them together), the template's headings, shapes, rules, record endings and `Panel:` line, the lens heads, `Owns:` lines and line caps, the design lens's UI standard block, the challenge contract, `skills/system-design/precheck.md` and its fixtures (`testdata/precheck/` at the repo root, outside the plugin so they do not ship), the panel eval's cases and result (`testdata/panel-eval/`, there for the same reason), and the skill's paths, panel lines and pinned lines.
- Lenses: one per roster role (basetobase/config/basetobase.json) except `groomer`, plus `builder.md`, beside `_challenge.md`. Nothing else goes in `lenses/`.
- A lens's first line is `Lens: <name> — <role>`, the roster's name and role (`Lens: Builder — Plannability` for the builder). Its second is `Role id: <id>. Challenge ids: <PREFIX>-<n>.`, the roster's id and prefix. Its third starts `Owns:` and quotes the template headings it owns; each heading but "Design review" has exactly one owner, and `magic-carpet` and `bluebird` own none.
- The template's `## ` headings and its `Panel: <prefixes>. Why: <reason>` line are an interface shared with `.basetobase/patrol/granite-chief.md`, and the lenses cite the headings by exact text. Change them together.
- rules.md's plan-file lines (the header and the `**Spec:**` forms) are an interface with basetobase/forwarder/src/plan-rules.ts, held by basetobase/forwarder/test/plan-rules.test.ts. Change them together.
- CI job `plugin` runs `claude plugin validate --strict` on the marketplace and on each plugin. Run both before committing.
- A PR that changes `_challenge.md` or the system-design skill's Sweep section commits a new `testdata/panel-eval/result.json` from the project skill `panel-eval`; a change to one lens may.
