# simplegoapp

Go DI framework and template for spec-first JSON APIs. Conventions: [docs/BEST_PRACTICES.md](docs/BEST_PRACTICES.md).

Run locally:

1. Start Postgres on localhost:5432.
2. Copy [.basetobase/ci/local.yml](.basetobase/ci/local.yml) to `local.yml`.
3. Start the fake WorkOS, which stands in for sign-in: `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`
4. Start the server: `AUTH_WEB_SECRET=$(openssl rand -base64 48) go run .`

It serves on localhost:8080; `GET /health` answers once it is up. `/hello`, `/v1/socket` and the sample orders need a signed-in caller: [.basetobase/ci/sign-in.sh](.basetobase/ci/sign-in.sh) prints the two headers a signed-in call needs, and a call without them gets `401`.

Until `pnpm --dir kit/fixture run export:web` has run, the server's web app paths answer `503` `web app not built`, and the API serves.

A `local.yml` copied before sign-in was added has no `auth` section, so the server stops at start naming an `auth` key: copy the file again.

## Reviews

Every PR is reviewed by [Base to Base](basetobase/): adversarial patrollers, one specialty each, that try to break the change and challenge its design. An unjustified choice comes back as a `Defend:` hazard; answer it with evidence or fix it. Live runs: https://basetobase.soulygrail.workers.dev
