OAPI_CODEGEN_VERSION := v2.7.0
OAPI_CODEGEN := go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPI_CODEGEN_VERSION)

V1_DIR := core/platform/userinterface/api
V1_GEN_DIR := $(V1_DIR)/gen
V1_CLIENT_DIR := core/platform/infrastructure/gavelapi
V1_CLIENT_GEN_DIR := $(V1_CLIENT_DIR)/gen
V1_SPEC := openapi/v1/openapi.yaml
V1_BUNDLE := /tmp/gavel-openapi-bundled.yaml

CATALOG_DST := core/platform/infrastructure/bazel/catalog/catalog.yaml

.PHONY: openapi-bundle openapi-gen openapi-gen-ts openapi-check clispec-gen clispec-check catalog-sync catalog-check baseline-check context-map-gen context-map-check context-map-code promises-list promises-kept promises-proven e2e e2e-web e2e-server e2e-cli release

openapi-bundle:
	cd apps/web && npx redocly bundle ../../$(V1_SPEC) -o $(V1_BUNDLE)

openapi-gen: openapi-bundle openapi-gen-ts
	cd $(V1_GEN_DIR) && $(OAPI_CODEGEN) -config oapi-codegen.yaml $(V1_BUNDLE)
	cd tools && go run ./stripcomments ../$(V1_GEN_DIR)/api.gen.go
	cd $(V1_CLIENT_GEN_DIR) && $(OAPI_CODEGEN) -config oapi-codegen.yaml $(V1_BUNDLE)
	cd tools && go run ./stripcomments ../$(V1_CLIENT_GEN_DIR)/api.gen.go

openapi-gen-ts: openapi-bundle
	cd apps/web && pnpm run openapi-gen

openapi-check: openapi-gen
	@git diff --exit-code -- $(V1_DIR) $(V1_CLIENT_DIR) apps/web/src/shared/api/v1.gen.ts \
		|| (echo "openapi drift detected: run 'make openapi-gen' and commit"; exit 1)

clispec-gen:
	cd tools && go run ./clispec-gen ../clispec/v1/clispec.yaml

clispec-check: clispec-gen
	@git diff --exit-code -- core/*/userinterface/cli/*/flags.gen.go \
		|| (echo "clispec drift detected: run 'make clispec-gen' and commit"; exit 1)
	bazel test //apps/cli/test/integration/clispec/...

catalog-sync:
	@bazel build @gavel_tools//lint:catalog.yaml >/dev/null 2>&1
	@cp "$$(bazel info execution_root)/$$(bazel cquery --output=files @gavel_tools//lint:catalog.yaml 2>/dev/null)" $(CATALOG_DST)

catalog-check: catalog-sync
	@git diff --exit-code -- $(CATALOG_DST) \
		|| (echo "catalog drift detected: run 'make catalog-sync' and commit"; exit 1)

baseline-check:
	@for project in $$(awk '/^  - name:/ {print $$3}' .gavel/gavel.yaml); do \
		test -f .gavel/baseline/$$project/findings \
			|| { echo "$$project has no baseline: its first run would accept every finding"; exit 1; }; \
	done
	@! grep -c . .gavel/baseline/*/findings .gavel/baseline/*/architecture | grep -v ':0$$' \
		|| { echo "the baseline accepts findings: correct them in the code"; exit 1; }

context-map-gen:
	cd tools && go run ./contextmap/cmd/contextmap draw ..

context-map-check:
	cd tools && go run ./contextmap/cmd/contextmap check ..

context-map-code:
	cd tools && go run ./contextmap/cmd/contextmap code ..

BASE ?= origin/main
RESULTS ?=

promises-list:
	cd tools && go run ./promises/cmd/promises list ..

promises-kept:
	cd tools && go run ./promises/cmd/promises kept .. $(BASE)

promises-proven:
	cd tools && go run ./promises/cmd/promises proven .. $(abspath $(RESULTS))

e2e: e2e-cli e2e-server e2e-web

e2e-web:
	bazel build //apps/server/cmd/gavel-server
	cd apps/web && npx playwright test

e2e-server:
	bash apps/server/test/e2e/run.sh

e2e-cli:
	bash apps/cli/test/e2e/run.sh

release:
	@test -n "$(VERSION)" || { echo "usage: make release VERSION=X.Y.Z"; exit 1; }
	@bash hack/release.sh $(VERSION)
