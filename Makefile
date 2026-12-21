.DEFAULT_GOAL := all

TARGET     := azqr
OS         := $(if $(GOOS),$(GOOS),$(shell go env GOOS))
ARCH       := $(if $(GOARCH),$(GOARCH),$(shell go env GOARCH))
GOARM      := $(if $(GOARM),$(GOARM),)
BIN         = bin/$(OS)_$(ARCH)$(if $(GOARM),v$(GOARM),)/$(TARGET)
DEBUG_BIN   = bin/$(OS)_$(ARCH)$(if $(GOARM),v$(GOARM),)/$(TARGET)-debug
ifeq ($(OS),windows)
  BIN = bin/$(OS)_$(ARCH)$(if $(GOARM),v$(GOARM),)/$(TARGET).exe
  DEBUG_BIN = bin/$(OS)_$(ARCH)$(if $(GOARM),v$(GOARM),)/$(TARGET)-debug.exe
endif
GOLANGCI_LINT := ./bin/golangci-lint
GO_LICENSES := $(shell go env GOPATH)/bin/go-licenses
# Integration test timeout. Override on the command line for long-running fixtures
# (e.g. Azure Managed Redis takes 10-20 min to provision):
#   make test-integration INTEGRATION_TIMEOUT=90m
INTEGRATION_TIMEOUT := $(if $(INTEGRATION_TIMEOUT),$(INTEGRATION_TIMEOUT),60m)
PRODUCT_VERSION	:= $(if $(PRODUCT_VERSION),$(PRODUCT_VERSION),'0.0.0-dev')
LDFLAGS	:= -s -w -X github.com/Azure/azqr/cmd/azqr/commands.version=$(PRODUCT_VERSION)
DEBUG_LDFLAGS := -X github.com/Azure/azqr/cmd/azqr/commands.version=$(PRODUCT_VERSION)-debug
TRIM_PATH := -trimpath
BUILD_TAGS := $(if $(BUILD_TAGS),$(BUILD_TAGS),)
DEBUG_BUILD_TAGS := debug

all: $(TARGET)

build: $(TARGET)

debug: $(TARGET)-debug

help:
	@echo "Available targets:"
	@echo "  all          - Build the azqr binary (default)"
	@echo "  build        - Build the azqr binary (same as all)"
	@echo "  $(TARGET)    - Build the azqr binary (production)"
	@echo "  debug        - Build the azqr binary with profiling support"
	@echo "  lint         - Run linting checks"
	@echo "  lint-all     - Run comprehensive linting checks (includes errcheck, gosec, etc.)"
	@echo "  vet          - Run go vet checks"
	@echo "  tidy         - Tidy up go modules and check for changes"
	@echo "  api-types    - Generate web/src/api/schema.d.ts from internal/httpapi/openapi.yaml"
	@echo "  web          - Build the web UI into internal/webui/dist (requires Node.js 20.19+)"
	@echo "  web-lint     - Lint the web UI"
	@echo "  web-test     - Run the web UI tests"
	@echo "  web-e2e      - Build the web UI and the e2e server, then run the Playwright and axe journeys (Chromium)"
	@echo "  release      - Build the web UI, then the azqr binary with the UI embedded"
	@echo "  licenses     - Check third-party dependency licenses against the allowlist"
	@echo "  notice       - Regenerate NOTICE.md from third-party dependency licenses and check for changes"
	@echo "  json         - Generate JSON recommendations and check for changes"
	@echo "  validate-yaml - Validate all recommendation YAML files against schema"
	@echo "  validate-scanners - Validate APRL recommendations coverage"
	@echo "  sku          - Generate internal/skus/known_skus.yaml from Azure VM SKUs (requires Azure login)"
	@echo "  latency      - Regenerate zz_generated.latency.go (latency matrix + region clusters) from Microsoft Learn"
	@echo "  test         - Run tests (includes linting and validation)"
	@echo "  test-integration - Run integration tests (requires Azure credentials, default timeout 60m)"
	@echo "  test-integration-setup - Validate prerequisites for running integration tests"
	@echo "  terraform-fmt - Format all Terraform files"
	@echo "  terraform-validate - Validate all Terraform fixtures"
	@echo "  infra-validate - Format-check and validate the infra/ Terraform deployment"
	@echo "  clean        - Remove built binaries"
	@echo "  build-image  - Build Docker image with azqr binary"
	@echo ""
	@echo "Build options:"
	@echo "  make debug                               # Build with profiling support"
	@echo "  make $(TARGET)                          # Build production version (no profiling)"
	@echo ""
	@echo "Docker image build options:"
	@echo "  make build-image                         # Build with 'latest' tag"
	@echo "  PRODUCT_VERSION=1.0.0 make build-image   # Build with specific tag"
	@echo ""
	@echo "Environment variables:"
	@echo "  GOOS         - Target OS (default: $(OS))"
	@echo "  GOARCH       - Target architecture (default: $(ARCH))"
	@echo "  PRODUCT_VERSION - Git tag for version info and Docker tagging"
	@echo "  BUILD_TAGS   - Custom build tags to include"

lint: lint-install
	$(GOLANGCI_LINT) run

lint-all: lint-install
	$(GOLANGCI_LINT) run --enable=errcheck,govet,ineffassign,staticcheck,gocyclo,unused,gocognit,gosec,gocritic

lint-install:
	@if [ ! -f $(GOLANGCI_LINT) ]; then \
		curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s v2.16.0; \
	fi

vet:
	go vet ./...

tidy:
	go mod tidy
	git diff --exit-code ./go.mod
	git diff --exit-code ./go.sum

# Regenerate the TypeScript API types for the web UI from the OpenAPI contract.
api-types:
	npx --yes openapi-typescript internal/httpapi/openapi.yaml -o web/src/api/schema.d.ts

web-install:
	@command -v npm >/dev/null 2>&1 || { echo "npm not found: install Node.js 20.19 or later to build the web UI (a plain 'go build' works without it and serves a placeholder page)"; exit 1; }
	cd web && npm ci

web-lint: web-install
	cd web && npm run lint

web-test: web-install
	cd web && npm test

# Builds the web UI into internal/webui/dist so the next go build embeds it.
web: web-install
	cd web && npm run build

# Runs the Playwright journeys with axe scans against hack/code/e2e_server (a seeded store, no
# Azure access) serving the freshly built UI. `playwright install` downloads Chromium once and
# is a no-op afterwards; on a fresh Linux machine run `cd web && npx playwright install --with-deps chromium`
# once to add the system libraries.
web-e2e: web
	go build -o bin/e2e_server ./hack/code/e2e_server
	cd web && npx playwright install chromium
	cd web && npm run test:e2e

# Release build: web UI first, then the production binary.
# The binary build runs in a sub-make after `web` finishes so `make -j` cannot embed a half-written dist.
release: web
	$(MAKE) $(TARGET)

licenses: go-licenses-install
	$(GO_LICENSES) check ./cmd/... --allowed_licenses=MIT,Apache-2.0,BSD-3-Clause,BSD-2-Clause,ISC

notice: go-licenses-install
	PATH="$(dir $(GO_LICENSES)):$$PATH" ./hack/code/notice_gen/generate-notice.sh
	git diff --exit-code ./NOTICE.md

go-licenses-install:
	@if [ ! -f $(GO_LICENSES) ]; then \
		go install github.com/google/go-licenses/v2@latest; \
	fi

json:
	go run ./cmd/azqr/main.go rules --json > ./data/recommendations.json 
	git diff --exit-code ./data/recommendations.json

sku:
	go run ./hack/code/sku_gen/main.go

replacement-series:
	go run ./hack/code/replacement_series_gen/main.go

latency:
	go run ./hack/code/latency_gen/main.go

validate-orphan-resources:
	@echo "Validating orphan resources YAML files against schema..."
	@go run ./hack/code/validate_orphan_resources/main.go ./internal/graph/azure-orphan-resources
	
validate-yaml:
	@echo "Validating recommendation YAML files against schema..."
	@go run ./hack/code/validate_recommendations/validate-recommendations.go ./internal/graph/azqr/azure-resources ./internal/graph/aprl/azure-resources ./internal/graph/azure-orphan-resources

validate-scanners: validate-yaml
	@./hack/scripts/validate-scanner-coverage/validate-scanner-coverage.sh

test: lint vet tidy validate-yaml validate-scanners json 
	go test -race ./... -coverprofile=coverage.txt -covermode=atomic ./...

# Integration test targets
test-integration-setup: terraform-fmt terraform-validate
	@echo "Checking integration test prerequisites..."
	@if [ -z "$$AZURE_SUBSCRIPTION_ID" ]; then \
		echo "❌ AZURE_SUBSCRIPTION_ID environment variable is not set"; \
		exit 1; \
	fi
	@if [ -z "$$AZURE_TENANT_ID" ]; then \
		echo "❌ AZURE_TENANT_ID environment variable is not set"; \
		exit 1; \
	fi
	@echo "✓ AZURE_SUBSCRIPTION_ID is set: $$AZURE_SUBSCRIPTION_ID"
	@echo "✓ AZURE_TENANT_ID is set: $$AZURE_TENANT_ID"
	@command -v terraform >/dev/null 2>&1 || { echo "❌ terraform is not installed or not in PATH"; exit 1; }
	@echo "✓ terraform is installed: $$(terraform version -json 2>/dev/null | grep -oP '(?<="version":")[^"]*' || terraform version | head -1)"
	@echo "✓ Prerequisites check passed!"

test-integration: test-integration-setup
	@echo "Cleaning terraform state and lock files..."
	@find ./test/fixtures/terraform -name "terraform.tfstate*" -delete 2>/dev/null || true
	@find ./test/fixtures/terraform -name ".terraform.lock.hcl" -delete 2>/dev/null || true
	@echo "✓ Terraform state cleaned"
	@echo "Running integration tests..."
	@echo "⚠ This will provision real Azure resources and may incur costs"
	@echo "📝 Terraform output will be shown during test execution"
	go test -v -p 1 -tags=integration -timeout $(INTEGRATION_TIMEOUT) ./test/integration/... 2>&1

terraform-fmt:
	@echo "Formatting Terraform files..."
	@find ./test/fixtures/terraform -name "*.tf" -exec terraform fmt {} \;
	@echo "✓ Terraform files formatted"

terraform-validate:
	@echo "Validating Terraform fixtures..."
	@for dir in $$(find ./test/fixtures/terraform -type d -name "baseline" -o -name "scenarios" | xargs -I {} find {} -mindepth 1 -maxdepth 1 -type d); do \
		echo "Validating $$dir..."; \
		(cd "$$dir" && terraform init -backend=false >/dev/null 2>&1 && terraform validate) || exit 1; \
	done
	@echo "✓ All Terraform fixtures validated"

infra-fmt:
	@terraform -chdir=infra fmt -check -recursive

infra-validate: infra-fmt
	@terraform -chdir=infra init -backend=false -input=false >/dev/null
	@terraform -chdir=infra validate

$(TARGET): clean
	CGO_ENABLED=$(if $(CGO_ENABLED),$(CGO_ENABLED),0) go build $(TRIM_PATH) -tags "$(BUILD_TAGS)" -o $(BIN) -ldflags "$(LDFLAGS)" ./cmd/azqr/main.go

$(TARGET)-debug: clean
	CGO_ENABLED=$(if $(CGO_ENABLED),$(CGO_ENABLED),0) go build $(TRIM_PATH) -tags "$(DEBUG_BUILD_TAGS)" -o $(DEBUG_BIN) -ldflags "$(DEBUG_LDFLAGS)" ./cmd/azqr/main.go
	@echo "Debug build created at: $(DEBUG_BIN)"
	@echo "This build includes profiling support with flags: --cpu-profile, --mem-profile, --trace-profile"

clean:
	-rm -f $(BIN)
	-rm -f $(DEBUG_BIN)

# Docker image build target
IMAGE_NAME    := ghcr.io/azure/azqr
IMAGE_TAG     := $(if $(PRODUCT_VERSION),$(PRODUCT_VERSION),latest)

build-image: web
	$(MAKE) $(TARGET)
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) .
	@if [ "$(PRODUCT_VERSION)" != "" ]; then \
		docker tag $(IMAGE_NAME):$(IMAGE_TAG) $(IMAGE_NAME):latest; \
	fi
