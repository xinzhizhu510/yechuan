.PHONY: install dev api web build verify smoke init-env setup-code up

init-env:
	./scripts/init-env.sh

setup-code: init-env
	@sed -n 's/^YECHUAN_SETUP_CODE=//p' .env

up: init-env
	docker compose build app
	docker compose up -d --no-build --wait --wait-timeout 120

install:
	npm ci --no-audit --no-fund

web:
	npm run dev

api: init-env
	./scripts/dev.sh api

dev: init-env
	./scripts/dev.sh

build:
	npm run build
	cd apps/api && go build -trimpath -o ../../.bin/yechuan ./cmd/yechuan

verify:
	cd apps/api && test -z "$$(gofmt -l .)" && go mod tidy -diff && go mod verify && go vet ./... && go test -count=1 -race ./... && go build -mod=readonly -trimpath -o ../../.bin/yechuan ./cmd/yechuan
	npm run verify
	MYSQL_ROOT_PASSWORD=validation MYSQL_PASSWORD=validation docker compose config --quiet
	MYSQL_ROOT_PASSWORD=validation MYSQL_PASSWORD=validation docker compose -f compose.yaml -f compose.dev.yaml config --quiet

smoke:
	./scripts/smoke.sh

.PHONY: guide dist-check
guide:
	node scripts/guide.mjs

dist-check: guide
	sh scripts/release.sh
	sh scripts/check-release.sh
