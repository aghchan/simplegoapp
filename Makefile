.PHONY: api check-api check-kit test

api:
	cd api/v1 && go tool oapi-codegen -config cfg.yml openapi.yml

check-api: api
	git diff --exit-code api/

test:
	go test ./... -count=1

check-kit:
	pnpm install --frozen-lockfile
	pnpm --filter @simplegoapp/kit run typecheck
	pnpm --filter @simplegoapp/kit run lint
	pnpm --filter @simplegoapp/kit run test
	EXPO_NO_TELEMETRY=1 pnpm --filter @simplegoapp/kit-fixture run check
