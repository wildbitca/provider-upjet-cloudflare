# ====================================================================================
# Setup Project

PROJECT_NAME ?= provider-upjet-cloudflare
PROJECT_REPO ?= github.com/wildbitca/$(PROJECT_NAME)

export OPENTOFU_VERSION ?= 1.13.14

export TERRAFORM_PROVIDER_SOURCE ?= cloudflare/cloudflare
export TERRAFORM_PROVIDER_REPO ?= https://github.com/cloudflare/terraform-provider-cloudflare
export TERRAFORM_PROVIDER_VERSION ?= 5.30.0
export TERRAFORM_PROVIDER_DOWNLOAD_NAME ?= terraform-provider-cloudflare
# Cloudflare provider releases are on GitHub; HashiCorp releases URL returns 404 for 5.18+
export TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX ?= https://github.com/cloudflare/terraform-provider-cloudflare/releases/download/v$(TERRAFORM_PROVIDER_VERSION)
export TERRAFORM_NATIVE_PROVIDER_BINARY ?= terraform-provider-cloudflare_v5.30.0
export TERRAFORM_DOCS_PATH ?= docs/resources


PLATFORMS ?= linux_amd64 linux_arm64

# -include will silently skip missing files, which allows us
# to load those files with a target in the Makefile. If only
# "include" was used, the make command would fail and refuse
# to run a target until the include commands succeeded.
-include build/makelib/common.mk

# ====================================================================================
# Setup Output

-include build/makelib/output.mk

# ====================================================================================
# Setup Go

# Set a sane default so that the nprocs calculation below is less noisy on the initial
# loading of this file
NPROCS ?= 1

# each of our test suites starts a kube-apiserver and running many test suites in
# parallel can lead to high CPU utilization. by default we reduce the parallelism
# to half the number of CPU cores.
GO_TEST_PARALLEL := $(shell echo $$(( $(NPROCS) / 2 )))

GOLANGCILINT_VERSION ?= 2.16.0
# Provider family sub-packages to build. Set to specific groups to build only those.
# Provider family sub-packages to build. Use "config" for the family provider,
# or list individual API groups (e.g., "dns zone r2").
SUBPACKAGES ?= config

# Map subpackage names to Go package paths
GO_STATIC_PACKAGES = $(GO_PROJECT)/cmd/generator $(foreach sp,$(SUBPACKAGES),$(GO_PROJECT)/cmd/provider/$(sp))
GO_LDFLAGS += -X $(GO_PROJECT)/internal/version.Version=$(VERSION)
GO_SUBDIRS += cmd internal apis config
-include build/makelib/golang.mk

# ====================================================================================
# Setup Kubernetes tools

KIND_VERSION = v0.33.0
UPTEST_VERSION = v2.2.0
CRDDIFF_VERSION = v0.12.1
CROSSPLANE_CLI_VERSION = v2.5.1
# for e2e testing
CROSSPLANE_VERSION = 2.5.0
-include build/makelib/k8s_tools.mk

# ====================================================================================
# Setup Images

REGISTRY_ORGS ?= ghcr.io/wildbitca
IMAGES = $(PROJECT_NAME)
-include build/makelib/imagelight.mk

# ====================================================================================
# Setup XPKG

XPKG_REG_ORGS ?= ghcr.io/wildbitca
# NOTE(hasheddan): skip promoting on xpkg.crossplane.io as channel tags are
# inferred.
XPKG_REG_ORGS_NO_PROMOTE ?= ghcr.io/wildbitca
XPKGS = $(PROJECT_NAME)
-include build/makelib/xpkg.mk

# ====================================================================================
# Fallthrough

# run `make help` to see the targets and options

# We want submodules to be set up the first time `make` is run.
# We manage the build/ folder and its Makefiles as a submodule.
# The first time `make` is run, the includes of build/*.mk files will
# all fail, and this target will be run. The next time, the default as defined
# by the includes will be run instead.
fallthrough: submodules
	@echo Initial setup complete. Running make again . . .
	@make

# NOTE(hasheddan): we force image building to happen prior to xpkg build so that
# we ensure image is present in daemon.
xpkg.build.provider-upjet-cloudflare: do.build.images

# NOTE(hasheddan): we ensure up is installed prior to running platform-specific
# build steps in parallel to avoid encountering an installation race condition.
build.init: $(UP) $(CROSSPLANE_CLI)

# ====================================================================================
# Provider Family Build Targets

# All available family groups (auto-discovered from cmd/provider/)
FAMILY_ALL_GROUPS := $(filter-out monolith,$(shell find cmd/provider -type d -maxdepth 1 -mindepth 1 -exec basename {} \;))

# Sub-providers to build and publish. All groups are included by default.
# Override with specific groups to build a subset: make build.family FAMILY_SUBPACKAGES="config dns zone"
FAMILY_SUBPACKAGES ?= $(FAMILY_ALL_GROUPS)

# Map subpackage name to xpkg repository name
define map_repo_name
$(if $(filter config,$(1)),provider-family-cloudflare,$(if $(filter monolith,$(1)),provider-upjet-cloudflare,provider-cloudflare-$(1)))
endef

# Build Go binaries for all family sub-providers
build.family.binaries:
	@$(INFO) Building family binaries: $(FAMILY_SUBPACKAGES)
	$(foreach sp,$(FAMILY_SUBPACKAGES),@CGO_ENABLED=0 $(GO) build -v -o $(GO_OUT_DIR)/$(sp) $(GO_STATIC_FLAGS) $(GO_PROJECT)/cmd/provider/$(sp) || $(FAIL) ${\n})
	@$(OK) Built family binaries

# Build Docker image for a specific sub-provider
# Usage: make build.family.image FAMILY_SP=dns
build.family.image:
	@$(INFO) Building image for $(FAMILY_SP)
	@cp cluster/images/provider-upjet-cloudflare/Dockerfile $(IMAGE_TEMP_DIR) || $(FAIL)
	@cp cluster/images/provider-upjet-cloudflare/terraformrc.hcl $(IMAGE_TEMP_DIR) || $(FAIL)
	@cp -r $(OUTPUT_DIR)/bin/ $(IMAGE_TEMP_DIR)/bin || $(FAIL)
	@docker buildx build --load \
		--platform $(IMAGE_PLATFORM) \
		--build-arg SUBPACKAGE=$(FAMILY_SP) \
		--build-arg OPENTOFU_VERSION=$(OPENTOFU_VERSION) \
		--build-arg TERRAFORM_PROVIDER_SOURCE=$(TERRAFORM_PROVIDER_SOURCE) \
		--build-arg TERRAFORM_PROVIDER_VERSION=$(TERRAFORM_PROVIDER_VERSION) \
		--build-arg TERRAFORM_PROVIDER_DOWNLOAD_NAME=$(TERRAFORM_PROVIDER_DOWNLOAD_NAME) \
		--build-arg TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX=$(TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX) \
		--build-arg TERRAFORM_NATIVE_PROVIDER_BINARY=$(TERRAFORM_NATIVE_PROVIDER_BINARY) \
		-t $(BUILD_REGISTRY)/$(call map_repo_name,$(FAMILY_SP))-$(ARCH) \
		$(IMAGE_TEMP_DIR) || $(FAIL)
	@$(OK) Built image for $(FAMILY_SP)

# Build Docker images for all family sub-providers
build.family.images:
	@$(INFO) Building family images: $(FAMILY_SUBPACKAGES)
	$(foreach sp,$(FAMILY_SUBPACKAGES),@$(MAKE) build.family.image FAMILY_SP=$(sp) IMAGE_TEMP_DIR=$$(mktemp -d) ${\n})
	@$(OK) Built all family images

# Build xpkg for a specific sub-provider
# Usage: make build.family.xpkg FAMILY_SP=dns
build.family.xpkg:
	@./scripts/build-family.sh $(FAMILY_SP) $(VERSION) $(XPKG_OUTPUT_DIR) $(CROSSPLANE_CLI) $(BUILD_REGISTRY) $(ARCH) $(PLATFORM)

# Build xpkg for all family sub-providers
build.family.xpkgs:
	@$(INFO) Building family xpkgs: $(FAMILY_SUBPACKAGES)
	$(foreach sp,$(FAMILY_SUBPACKAGES),@$(MAKE) build.family.xpkg FAMILY_SP=$(sp) ${\n})
	@$(OK) Built all family xpkgs

# Full family build: binaries → images → xpkgs
build.family: build.family.binaries build.family.images build.family.xpkgs
	@$(INFO) Family build complete
	@echo "Built sub-providers: $(FAMILY_SUBPACKAGES)"
	@echo "Available groups: $(FAMILY_ALL_GROUPS)"

# Publish a specific family xpkg
# Usage: make publish.family.xpkg FAMILY_SP=dns
publish.family.xpkg:
	@$(INFO) Publishing $(call map_repo_name,$(FAMILY_SP)):$(VERSION)
	@$(CROSSPLANE_CLI) xpkg push \
		$(foreach p,$(XPKG_LINUX_PLATFORMS),--package-files $(XPKG_OUTPUT_DIR)/$(p)/$(call map_repo_name,$(FAMILY_SP))-$(VERSION).xpkg ) \
		$(firstword $(XPKG_REG_ORGS))/$(call map_repo_name,$(FAMILY_SP)):$(VERSION) || $(FAIL)
	@$(OK) Published $(call map_repo_name,$(FAMILY_SP)):$(VERSION)

# Publish all family xpkgs (config first, then the rest)
publish.family:
	@$(INFO) Publishing family packages
	@$(MAKE) publish.family.xpkg FAMILY_SP=config
	$(foreach sp,$(filter-out config,$(FAMILY_SUBPACKAGES)),@$(MAKE) publish.family.xpkg FAMILY_SP=$(sp) ${\n})
	@$(OK) Published all family packages

# ====================================================================================
# Setup OpenTofu for fetching provider schema (MPL-licensed drop-in replacement for Terraform)
TOFU := $(TOOLS_HOST_DIR)/tofu-$(OPENTOFU_VERSION)
TOFU_WORKDIR := $(WORK_DIR)/tofu
TOFU_ZIP = tofu_$(OPENTOFU_VERSION)_$(SAFEHOST_PLATFORM).zip
TOFU_DOWNLOAD_URL_PREFIX = https://github.com/opentofu/opentofu/releases/download/v$(OPENTOFU_VERSION)
TERRAFORM_PROVIDER_SCHEMA := config/schema.json

$(TOFU):
	@$(INFO) installing opentofu $(HOSTOS)-$(HOSTARCH)
	@mkdir -p $(TOOLS_HOST_DIR)/tmp-tofu
	@curl -fsSL $(TOFU_DOWNLOAD_URL_PREFIX)/$(TOFU_ZIP) -o $(TOOLS_HOST_DIR)/tmp-tofu/$(TOFU_ZIP)
	@curl -fsSL $(TOFU_DOWNLOAD_URL_PREFIX)/tofu_$(OPENTOFU_VERSION)_SHA256SUMS -o $(TOOLS_HOST_DIR)/tmp-tofu/SHA256SUMS
	@cd $(TOOLS_HOST_DIR)/tmp-tofu && grep ' $(TOFU_ZIP)$$' SHA256SUMS | sha256sum -c -
	@unzip $(TOOLS_HOST_DIR)/tmp-tofu/$(TOFU_ZIP) tofu -d $(TOOLS_HOST_DIR)/tmp-tofu
	@mv $(TOOLS_HOST_DIR)/tmp-tofu/tofu $(TOFU)
	@rm -fr $(TOOLS_HOST_DIR)/tmp-tofu
	@$(OK) installing opentofu $(HOSTOS)-$(HOSTARCH)

# ====================================================================================
# Tests against the real Terraform provider binary
#
# The PROVIDER_TESTS drive the released provider binary through OpenTofu against
# a local fake Cloudflare API, so they need no credentials. They skip when the
# binary or tofu is missing, so this target provides both and fails unless every
# one of them actually passed.
#
# Keep this below the TOFU definition: make expands prerequisites as it reads
# the rule, so above it $(TOFU) is empty and tofu is never installed.

PROVIDER_TEST_DIR = $(WORK_DIR)/provider-test/$(TERRAFORM_PROVIDER_VERSION)_$(SAFEHOST_PLATFORM)
PROVIDER_TEST_ZIP = $(TERRAFORM_PROVIDER_DOWNLOAD_NAME)_$(TERRAFORM_PROVIDER_VERSION)_$(SAFEHOST_PLATFORM).zip
PROVIDER_TEST_BINARY = $(PROVIDER_TEST_DIR)/$(TERRAFORM_NATIVE_PROVIDER_BINARY)
PROVIDER_TESTS = TestSecretsStoreRefresh TestSecretsStorePlanAfterRefresh TestSecretsStoreLegacyExternalNameRecreate

test.provider-binary: $(TOFU)
	@$(INFO) running provider binary tests with $(TERRAFORM_PROVIDER_DOWNLOAD_NAME) $(TERRAFORM_PROVIDER_VERSION)
	@rm -rf $(PROVIDER_TEST_DIR) && mkdir -p $(PROVIDER_TEST_DIR)/bin
	@curl -fsSL $(TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX)/$(PROVIDER_TEST_ZIP) -o $(PROVIDER_TEST_DIR)/$(PROVIDER_TEST_ZIP)
	@curl -fsSL $(TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX)/$(TERRAFORM_PROVIDER_DOWNLOAD_NAME)_$(TERRAFORM_PROVIDER_VERSION)_SHA256SUMS -o $(PROVIDER_TEST_DIR)/SHA256SUMS
	@cd $(PROVIDER_TEST_DIR) && grep ' $(PROVIDER_TEST_ZIP)$$' SHA256SUMS | sha256sum -c -
	@unzip -q $(PROVIDER_TEST_DIR)/$(PROVIDER_TEST_ZIP) $(TERRAFORM_NATIVE_PROVIDER_BINARY) -d $(PROVIDER_TEST_DIR)
	@ln -s $(TOFU) $(PROVIDER_TEST_DIR)/bin/tofu
	@set -o pipefail; PATH="$(PROVIDER_TEST_DIR)/bin:$$PATH" CLOUDFLARE_PROVIDER_BIN="$(PROVIDER_TEST_BINARY)" ORIGINPULLS_PROVIDER_BIN= \
		go test ./config -run '^($(subst $(SPACE),|,$(PROVIDER_TESTS)))$$' -count=1 -v 2>&1 | tee $(PROVIDER_TEST_DIR)/test.log
	@for t in $(PROVIDER_TESTS); do \
		grep -q "^--- PASS: $$t " $(PROVIDER_TEST_DIR)/test.log || { echo "$$t did not pass"; exit 1; }; \
	done
	@$(OK) running provider binary tests

.PHONY: test.provider-binary

$(TERRAFORM_PROVIDER_SCHEMA): $(TOFU)
	@$(INFO) generating provider schema for $(TERRAFORM_PROVIDER_SOURCE) $(TERRAFORM_PROVIDER_VERSION)
	@mkdir -p $(TOFU_WORKDIR)
	@echo '{"terraform":[{"required_providers":[{"provider":{"source":"'"$(TERRAFORM_PROVIDER_SOURCE)"'","version":"'"$(TERRAFORM_PROVIDER_VERSION)"'"}}]}]}' > $(TOFU_WORKDIR)/main.tf.json
	# -upgrade: sin esto, un .terraform.lock.hcl de una versión anterior en la caché
	# local hace fallar el init al bumpear ("locked provider ... does not match
	# configured version constraint"). CI no lo ve porque arranca en frío.
	@$(TOFU) -chdir=$(TOFU_WORKDIR) init -upgrade > $(TOFU_WORKDIR)/tofu-logs.txt 2>&1
	@$(TOFU) -chdir=$(TOFU_WORKDIR) providers schema -json=true > $(TERRAFORM_PROVIDER_SCHEMA) 2>> $(TOFU_WORKDIR)/tofu-logs.txt
	@$(OK) generating provider schema for $(TERRAFORM_PROVIDER_SOURCE) $(TERRAFORM_PROVIDER_VERSION)

pull-docs:
	@if [ -d "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)" ]; then \
		existing=$$(git -C "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)" describe --tags --exact-match 2>/dev/null || echo "unknown"); \
		if [ "$$existing" != "v$(TERRAFORM_PROVIDER_VERSION)" ]; then \
			$(INFO) removing stale docs $$existing to fetch v$(TERRAFORM_PROVIDER_VERSION); \
			rm -rf "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)"; \
		fi; \
	fi
	@if [ ! -d "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)" ]; then \
  		mkdir -p "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)" && \
		git clone -c advice.detachedHead=false --depth 1 --filter=blob:none --branch "v$(TERRAFORM_PROVIDER_VERSION)" --sparse "$(TERRAFORM_PROVIDER_REPO)" "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)"; \
	fi
	@git -C "$(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)" sparse-checkout set "$(TERRAFORM_DOCS_PATH)"

generate.init: $(TERRAFORM_PROVIDER_SCHEMA) pull-docs

.PHONY: $(TERRAFORM_PROVIDER_SCHEMA) pull-docs
# ====================================================================================
# Targets

# NOTE: the build submodule currently overrides XDG_CACHE_HOME in order to
# force the Helm 3 to use the .work/helm directory. This causes Go on Linux
# machines to use that directory as the build cache as well. We should adjust
# this behavior in the build submodule because it is also causing Linux users
# to duplicate their build cache, but for now we just make it easier to identify
# its location in CI so that we cache between builds.
go.cachedir:
	@go env GOCACHE

go.mod.cachedir:
	@go env GOMODCACHE

# Generate a coverage report for cobertura applying exclusions on
# - generated file
cobertura:
	@cat $(GO_TEST_OUTPUT)/coverage.txt | \
		grep -v zz_ | \
		$(GOCOVER_COBERTURA) > $(GO_TEST_OUTPUT)/cobertura-coverage.xml

# Update the submodules, such as the common build scripts.
submodules:
	@git submodule sync
	@git submodule update --init --recursive

# This is for running out-of-cluster locally, and is for convenience. Running
# this make target will print out the command which was used. For more control,
# try running the binary directly with different arguments.
run: go.build
	@$(INFO) Running Crossplane locally out-of-cluster . . .
	@# To see other arguments that can be provided, run the command with --help instead
	$(GO_OUT_DIR)/config --debug

# ====================================================================================
# End to End Testing
CROSSPLANE_NAMESPACE = crossplane-system
-include build/makelib/local.xpkg.mk
-include build/makelib/controlplane.mk

# This target requires the following environment variables to be set:
# - UPTEST_EXAMPLE_LIST, a comma-separated list of examples to test
#   To ensure the proper functioning of the end-to-end test resource pre-deletion hook, it is crucial to arrange your resources appropriately.
#   You can check the basic implementation here: https://github.com/crossplane/uptest/blob/main/internal/templates/03-delete.yaml.tmpl.
# - UPTEST_CLOUD_CREDENTIALS (optional), multiple sets of AWS IAM User credentials specified as key=value pairs.
#   The support keys are currently `DEFAULT` and `PEER`. So, an example for the value of this env. variable is:
#   DEFAULT='[default]
#   aws_access_key_id = REDACTED
#   aws_secret_access_key = REDACTED'
#   PEER='[default]
#   aws_access_key_id = REDACTED
#   aws_secret_access_key = REDACTED'
#   The associated `ProviderConfig`s will be named as `default` and `peer`.
# - UPTEST_DATASOURCE_PATH (optional), please see https://github.com/crossplane/uptest#injecting-dynamic-values-and-datasource
uptest: $(UPTEST) $(KUBECTL) $(CHAINSAW) $(CROSSPLANE_CLI)
	@$(INFO) running automated tests
	@KUBECTL=$(KUBECTL) CHAINSAW=$(CHAINSAW) CROSSPLANE_CLI=$(CROSSPLANE_CLI) CROSSPLANE_NAMESPACE=$(CROSSPLANE_NAMESPACE) $(UPTEST) e2e "${UPTEST_EXAMPLE_LIST}" --data-source="${UPTEST_DATASOURCE_PATH}" --setup-script=cluster/test/setup.sh --default-conditions="Test" $(if $(filter true,$(CROSSPLANE_CLI_SPLIT)),--use-library-mode) || $(FAIL)
	@$(OK) running automated tests

local-deploy: build controlplane.up local.xpkg.deploy.provider.$(PROJECT_NAME)
	@$(INFO) running locally built provider
	@$(KUBECTL) wait provider.pkg $(PROJECT_NAME) --for condition=Healthy --timeout 5m
	@$(KUBECTL) -n crossplane-system wait --for=condition=Available deployment --all --timeout=5m
	@$(OK) running locally built provider

e2e: local-deploy uptest

crddiff: $(UPTEST)
	@$(INFO) Checking breaking CRD schema changes
	@for crd in $${MODIFIED_CRD_LIST}; do \
		if ! git cat-file -e "$${GITHUB_BASE_REF}:$${crd}" 2>/dev/null; then \
			echo "CRD $${crd} does not exist in the $${GITHUB_BASE_REF} branch. Skipping..." ; \
			continue ; \
		fi ; \
		echo "Checking $${crd} for breaking API changes..." ; \
		changes_detected=$$(go run github.com/crossplane/uptest/cmd/crddiff@$(CRDDIFF_VERSION) revision --enable-upjet-extensions <(git cat-file -p "$${GITHUB_BASE_REF}:$${crd}") "$${crd}" 2>&1) ; \
		if [[ $$? != 0 ]] ; then \
			printf "\033[31m"; echo "Breaking change detected!"; printf "\033[0m" ; \
			echo "$${changes_detected}" ; \
			echo ; \
		fi ; \
	done
	@$(OK) Checking breaking CRD schema changes

schema-version-diff:
	@$(INFO) Checking for native state schema version changes
	@export PREV_PROVIDER_VERSION=$$(git cat-file -p "${GITHUB_BASE_REF}:Makefile" | sed -nr 's/^export[[:space:]]*TERRAFORM_PROVIDER_VERSION[[:space:]]*:=[[:space:]]*(.+)/\1/p'); \
	echo Detected previous provider version: $${PREV_PROVIDER_VERSION}; \
	echo Current provider version: $${TERRAFORM_PROVIDER_VERSION}; \
	mkdir -p $(WORK_DIR); \
	git cat-file -p "$${GITHUB_BASE_REF}:config/schema.json" > "$(WORK_DIR)/schema.json.$${PREV_PROVIDER_VERSION}"; \
	python3 ./scripts/version_diff.py config/generated.lst "$(WORK_DIR)/schema.json.$${PREV_PROVIDER_VERSION}" config/schema.json
	@$(OK) Checking for native state schema version changes

.PHONY: cobertura submodules fallthrough run crds.clean

# ====================================================================================
# Special Targets

define CROSSPLANE_MAKE_HELP
Crossplane Targets:
    cobertura             Generate a coverage report for cobertura applying exclusions on generated files.
    submodules            Update the submodules, such as the common build scripts.
    run                   Run crossplane locally, out-of-cluster. Useful for development.

endef
# The reason CROSSPLANE_MAKE_HELP is used instead of CROSSPLANE_HELP is because the crossplane
# binary will try to use CROSSPLANE_HELP if it is set, and this is for something different.
export CROSSPLANE_MAKE_HELP

crossplane.help:
	@echo "$$CROSSPLANE_MAKE_HELP"

help-special: crossplane.help

.PHONY: crossplane.help help-special

# TODO(negz): Update CI to use these targets.
vendor: modules.download vendor.patch
vendor.check: modules.check

# Go builds from vendor/ whenever it exists, so the patched sources are what
# every target after `make vendor` compiles.
vendor.mod: modules.download
	@$(INFO) go mod vendor
	@$(GO) mod vendor || $(FAIL)
	@$(OK) go mod vendor

# Apply patches to vendored dependencies after go mod vendor.
# These patches fix upstream issues that haven't been merged yet.
vendor.patch: vendor.mod
	@patches/apply.sh || $(FAIL)

.PHONY: vendor.mod vendor.patch
