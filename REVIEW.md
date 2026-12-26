# Review instructions

<!-- standard:review-block v1. The standard plugin's plugins/standard/review/block.md on aghchan/simplegoapp main is the source; edit it there. -->
## What Important means here
- A bug this change adds or makes worse that breaks stated behaviour, loses or corrupts data, or blocks a rollback.
- A caller reaching a record that is not theirs, or a route, job or handler that skips the repository's sign-in or ownership check.
- A secret, token or personal data in source, a committed file, a log line or an error message.
- Input a caller controls that reaches SQL, HTML, a header, a log line, a file path or an outbound URL unescaped or unchecked, or a request body read with no size bound.
- A change that breaks a rule under an "Architecture rules" heading in a CLAUDE.md the review read.
- Everything else is Nit at most.

## Cap the nits
- Report at most three Nits per review.

## Do not report
- What the repository's CI already checks: build, vet, formatting, lint, codegen drift, the test suite, plugin validation.
- Whether the PR has an approved design, a `Design:` or `Fixes:` line, or a plan file in the right form: the Base to Base patrol judges those.
- Files under `docs/superpowers/specs/` and `docs/superpowers/plans/`.
- Files whose header says `Code generated` and `DO NOT EDIT`.

## Always check
- Each behaviour claim cites the file:line it rests on, not an inference from a name.
- New behaviour has a committed test that fails without it.
- A diff that changes an "Architecture rules" section of any CLAUDE.md is Important.
<!-- /standard:review-block -->

## This repository
- A public API route registered outside `api/v1/openapi.yml` and `app.Spec` is Important; pages use `app.Page` and connector tools `app.MCP`, and the framework's own routes under `/auth/` and the web app (`app.WebApp`) are exceptions (CLAUDE.md, "The three golden flows").
