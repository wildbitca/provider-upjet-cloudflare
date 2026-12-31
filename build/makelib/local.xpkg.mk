# Copyright 2025 The Crossplane Authors. All rights reserved.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

KIND_CLUSTER_NAME ?= local-dev
CROSSPLANE_NAMESPACE ?= crossplane-system
XPKG_SKIP_DEP_RESOLUTION ?= false

local.xpkg.init: $(KUBECTL)
	@$(INFO) patching Crossplane with dev sidecar
	@if ! $(KUBECTL) -n $(CROSSPLANE_NAMESPACE) get deployment crossplane -o jsonpath="{.spec.template.spec.containers[*].name}" | grep "dev" > /dev/null; then \
		$(KUBECTL) -n $(CROSSPLANE_NAMESPACE) patch deployment/crossplane --type='json' -p='[{"op":"add","path":"/spec/template/spec/containers/1","value":{"image":"alpine","name":"dev","command":["sleep","infinity"],"volumeMounts":[{"mountPath":"/tmp/cache","name":"package-cache"}]}},{"op":"add","path":"/spec/template/metadata/labels/patched","value":"true"}]'; \
		$(KUBECTL) -n $(CROSSPLANE_NAMESPACE) wait deploy crossplane --for condition=Available --timeout=60s; \
		$(KUBECTL) -n $(CROSSPLANE_NAMESPACE) wait pods -l app=crossplane,patched=true --for condition=Ready --timeout=60s; \
	fi
	@$(OK) patching Crossplane with dev sidecar

# local.xpkg.digest is the digest the locally built package $(1) is deployed
# under. Crossplane >=2.2 names a cached package after the first 50 characters
# of its source and the first 12 of its digest, so packages whose names share a
# long prefix, for example provider-aws-redshift and
# provider-aws-redshiftserverless, overwrite each other in the cache unless
# their digests differ. Each package therefore gets a digest derived from its
# name. Set LOCAL_XPKG_DIGEST to deploy every package under that digest instead.
local.xpkg.digest = $(or $(LOCAL_XPKG_DIGEST),sha256:$$(printf '%s' "$(1)" | $(SHA256SUM) | cut -c1-64))

local.xpkg.sync: local.xpkg.init $(CROSSPLANE_CLI)
	@$(INFO) copying local xpkg cache to Crossplane pod
	@mkdir -p $(XPKG_OUTPUT_DIR)/cache/xpkg.crossplane.internal/dev
	@# Extract each .xpkg and place it under two cache keys so that both
	@# Crossplane <=2.1 and >=2.2 find the package with pullPolicy: Never.
	@# - <source>@<digest>.gz — Crossplane <=2.1 uses GetSource() as cache key
	@# - <friendlyid>.gz     — Crossplane >=2.2 uses FriendlyID() as cache key
	@#   FriendlyID is ToDNSLabel(truncate(source,50) + "-" + truncate(digest,12)),
	@#   where ToDNSLabel maps non-alphanumeric chars to "-" and caps at 63 chars.
	@#   See https://github.com/crossplane/crossplane/blob/v2.2.0-rc.1/internal/xpkg/name.go
	@for pkg in $(XPKG_OUTPUT_DIR)/linux_*/*; do \
		pkgname=$$(basename $$pkg | sed 's/-v\([0-9]*\.[0-9]*\.[0-9]*.*\)\.xpkg//'); \
		digest="$(call local.xpkg.digest,$$pkgname)"; \
		$(CROSSPLANE_CLI) xpkg extract --from-xpkg $$pkg -o "$(XPKG_OUTPUT_DIR)/cache/xpkg.crossplane.internal/dev/$$pkgname@$$digest.gz"; \
		friendlyid=$$(printf '%.50s-%.12s' "xpkg.crossplane.internal/dev/$$pkgname" "$$digest" | sed 's/[^a-z0-9]/-/g' | cut -c1-63 | sed 's/-*$$//'); \
		cp "$(XPKG_OUTPUT_DIR)/cache/xpkg.crossplane.internal/dev/$$pkgname@$$digest.gz" $(XPKG_OUTPUT_DIR)/cache/$$friendlyid.gz; \
	done
	@XPPOD=$$($(KUBECTL) -n $(CROSSPLANE_NAMESPACE) get pod -l app=crossplane,patched=true -o jsonpath="{.items[0].metadata.name}"); \
		$(KUBECTL) -n $(CROSSPLANE_NAMESPACE) cp $(XPKG_OUTPUT_DIR)/cache -c dev $$XPPOD:/tmp
	@$(OK) copying local xpkg cache to Crossplane pod

local.xpkg.deploy.configuration.%: local.xpkg.sync
	@$(INFO) deploying configuration package $* $(VERSION)
	@digest="$(call local.xpkg.digest,$*)"; \
		echo '{"apiVersion":"pkg.crossplane.io/v1","kind":"Configuration","metadata":{"name":"$*"},"spec":{"package":"xpkg.crossplane.internal/dev/$*@'"$$digest"'","packagePullPolicy":"Never"}}' | $(KUBECTL) apply -f -
	@$(OK) deploying configuration package $* $(VERSION)

local.xpkg.deploy.provider.%: $(KIND) $(YQ) local.xpkg.sync
	@$(INFO) deploying provider package $* $(VERSION)
	@$(KIND) load docker-image $(BUILD_REGISTRY)/$*-$(ARCH) -n $(KIND_CLUSTER_NAME)
	@if [ -f "$(DRC_FILE)" ]; then \
		echo "Using custom DeploymentRuntimeConfig from $(DRC_FILE)"; \
		if [ ! -f "$(YQ)" ]; then echo "Error: YQ is required for custom DRC processing but not available. Please ensure YQ dependency is included in your target."; $(FAIL); fi; \
		drc_content=$$(cat "$(DRC_FILE)" | $(YQ) '.metadata.name = "runtimeconfig-$*" | (.spec.deploymentTemplate.spec.template.spec.containers[] | select(.name == "package-runtime")).image = "$(BUILD_REGISTRY)/$*-$(ARCH)"') && \
		echo "$$drc_content" | $(KUBECTL) apply -f - || $(FAIL); \
	else \
		echo '{"apiVersion":"pkg.crossplane.io/v1beta1","kind":"DeploymentRuntimeConfig","metadata":{"name":"runtimeconfig-$*"},"spec":{"deploymentTemplate":{"spec":{"selector":{},"strategy":{},"template":{"spec":{"containers":[{"args":["--debug"],"image":"$(BUILD_REGISTRY)/$*-$(ARCH)","name":"package-runtime"}]}}}}}}' | $(KUBECTL) apply -f -; \
	fi
	@digest="$(call local.xpkg.digest,$*)"; \
		echo '{"apiVersion":"pkg.crossplane.io/v1","kind":"Provider","metadata":{"name":"$*"},"spec":{"package":"xpkg.crossplane.internal/dev/$*@'"$$digest"'","skipDependencyResolution": $(XPKG_SKIP_DEP_RESOLUTION), "packagePullPolicy":"Never","runtimeConfigRef":{"name":"runtimeconfig-$*"}}}' | $(KUBECTL) apply -f -
	@$(OK) deploying provider package $* $(VERSION)
