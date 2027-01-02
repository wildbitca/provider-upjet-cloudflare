# Changelog

All notable changes to this provider family are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- CI runs `TestSecretsStoreRefresh` against the released Terraform provider binary (`make test.provider-binary`). It was skipped in every workflow because no binary was provided.
- The OpenTofu download is checked against the release `SHA256SUMS`.
- The same CI step runs `TestSecretsStorePlanAfterRefresh` and `TestSecretsStoreLegacyExternalNameRecreate`. With provider 5.30.0 against a fake API, a refreshed `StoreSecret` plans no change. A `Store` with `force` unset and a policy that reaches `Plan` is not up to date (`force = false` is planned, and the apply fails on an inconsistent `.force`), and declaring `force` on a `Store` already in state plans its replacement. Keep `Store` on `Observe`, `LateInitialize` and leave `force` unset. The second test reproduces `400 secret_name_already_exists` with the external-name config of v2.0.0 and v2.0.1.

### Changed

- The wrapped Terraform provider moves from cloudflare 5.29.0 to [5.30.0](https://github.com/cloudflare/terraform-provider-cloudflare/releases/tag/v5.30.0). Its upgrade notes apply. The ones that need action in Kubernetes:
  - `workers` `Script` `bindings[].outbound.params` changes from a list of strings to a list of `{name}` objects in `forProvider`, `initProvider` and `status.atProvider`, under the same `v1alpha1` version. A stored Script that has string `params` (in spec or status) no longer decodes in the new controller. Before upgrading, remove `outbound.params` from every Script that sets it and wait until its `status.atProvider` no longer shows them; after upgrading, set them again as `params: [{name: foo}]`. Terraform upgrades its own state (schema version 500 to 501); that does not touch Kubernetes objects. Scripts without `outbound.params` need nothing.
  - `zero` `TrustTunnelCloudflaredConfig`: deleting the managed resource now resets the tunnel's remote configuration (ingress rules and origin request settings) through the API; with 5.29.0 deletion only dropped it from state. To stop managing a configuration while keeping the live tunnel, first set `managementPolicies` to a set without `Delete` (for example `["Observe", "Create", "Update", "LateInitialize"]`), wait for it to sync, then delete or prune the object.
  - `notification` `PolicyWebhooks`: changing `url`, or adding, changing or removing `secret`, now makes Terraform replace the webhook (new ID); an imported webhook whose spec sets `secret` is replaced once because the API never returns it. Upjet plans with `prevent_destroy`, so such a change leaves the managed resource `Synced=False` instead of replacing it. To change them, create a new `PolicyWebhooks` with the new values, point the notification `Policy` objects at its ID, then delete the old one.
  - `cloudflare` `Worker` and `workers` `Script` gain `observability.redactQueryString`, which defaults to `false`. A live Worker with query-string redaction on whose manifest already declares `observability` would have redaction turned off by the first reconcile after the upgrade (late initialization does not fill a block the spec already sets). Before upgrading, pause those objects (`crossplane.io/paused: "true"`); once the new CRDs are installed, set `spec.forProvider.observability.redactQueryString: true` on them, then unpause.
  - `r2` `Bucket` gains `forceDestroy`, which lets a delete empty a nonempty bucket. It is kept only in Terraform state and is not late-initialized, so removing it from the spec revokes it. Revoking it needs a management policy that includes `Update` (or `*`); with `Observe`, `Create`, `Delete` the Bucket reports `Synced=True` but Terraform state keeps `true`. Before deleting a Bucket that ever had it, check that a fresh observation shows `status.atProvider.forceDestroy` false or absent.
  - `zero` `TrustGatewaySettings` gains `settings.regions` (per-region TLS decryption and certificate), a map of objects that is optional and not computed, so a configuration without it removes the account's live regional settings. When the spec has no `settings.regions` and late initialization is allowed, the live map is copied into the spec whole (false values included), also when the spec sets other settings; a declared map is kept as it is. Upjet's generic late initializer cannot copy a map of objects, so this is a generated hook for this resource only. With a management policy that includes `Update` but not `LateInitialize`, the new field cannot be declared before the new CRD is served, so: before upgrading, pause each such object (`crossplane.io/paused: "true"`); once the new CRD is served, set `spec.forProvider.settings.regions` to the live region map; then unpause.
  - `zero` `TrustDeviceCustomProfile` and `TrustDeviceDefaultProfile` gain `alwaysExclude`, `alwaysInclude` and `speedTestSettings`, which the API ignores; leave them unset (the generated examples omit them).
  - `zero` `TrustGatewayPolicy` `ruleSettings`, `schedule` and `expiration` are no longer computed, so leaving one out now removes it from the policy.
  - `cloudflare` `Worker` `observability.agents` needs the account feature and plans an update on every run while set; leave it unset. The generated `Worker` examples leave it out, although the upstream documentation they are built from sets it.
  - `stream` `Key` imports now use `<account_id>/<key_id>`. The provider builds that import path from the existing account ID and external name and keeps the bare key ID for reads.
  - `turnstile` `Widget` removes `direction`, `filter`, `order`, `page` and `perPage`; delete them from your manifests.
  - Zero Trust MCP portal `servers` is now an ordered list: order is significant, so reordering the entries plans an update.
  - `secretsstore` `StoreSecret` `scopes` are now validated at plan time. Accepted values: `access`, `agents`, `ai_gateway`, `containers`, `dex`, `websearch`, `workers`.
  - Request pacing is on by default: 4 requests per second (burst 1), 4 retries and 1 to 30 seconds of backoff. The limit applies to each Terraform provider process, and this provider starts one per Terraform operation, so it does not cap the total rate of a provider pod or of an account. To override it, set `CLOUDFLARE_V5_RPS`, `CLOUDFLARE_V5_RETRIES`, `CLOUDFLARE_V5_MIN_BACKOFF` or `CLOUDFLARE_V5_MAX_BACKOFF` on the provider container through a `DeploymentRuntimeConfig` (setting RPS to `0` turns pacing off, and setting retries to `0` turns retries off).
- Go moves from 1.27.4 to 1.27.5, OpenTofu from 1.13.9 to 1.13.14, golangci-lint from 2.15.0 to 2.16.0 and the runtime image from Alpine 3.24.4 to 3.25.1.
- Libraries: `crossplane-runtime` 2.5.1, `crossplane/apis` 2.5.0, Kubernetes libraries 0.37.4, `grpc` 1.86.0, OpenTelemetry 1.48.0, `mergo` 1.1.0, `afero` 1.16.1 and `x/tools` 0.54.0.
- Build and test tooling: the vendored `build/` directory is synced with `crossplane/build` 748c24dd, the Crossplane CLI moves to 2.5.1 (now downloaded from `cli.crossplane.io`), end-to-end tests run Crossplane 2.5.0 on kind 0.33.0, and the pinned GitHub Actions are updated.

### Fixed

- `dns` `Record` (`cloudflare_dns_record`): an external name written as `<zone_id>/<dns_record_id>` stopped being observed after a provider restart, because the whole string was used as the record ID (`GET .../dns_records/<zone_id>/<zone_id>/<dns_record_id>`, HTTP 400). Both that form and the bare record ID are now accepted; upjet derives the external name from the observed state, so it writes the bare record ID back; prefer that form where GitOps owns the annotation. No CRD changes.
- `secretsstore` `Store` and `StoreSecret` (`cloudflare_secrets_store`, `cloudflare_secrets_store_secret`): `Refresh` failed with `Exists=false` and retried `Create` (`400 secret_name_already_exists`) after pod restarts or version bumps whenever `crossplane.io/external-name` carried the Terraform import path (`<account_id>/<store_id>/<secret_id>`), because `IdentifierFromProvider` wrote the composite path into `tfstate["id"]` where Terraform's `Read` expects only the bare leaf ID, while `Import` (Observe-only) conversely failed on a bare ID because `terraform import` requires the slash-joined path. Switched both resources to `scopedExternalName` (`GetExternalNameFn = IDAsExternalName`, `GetIDFn` stripping any scope prefix to the bare leaf ID, and `GetImportIDFn` building `<account_id>/[<store_id>/]<id>`), covered by unit tests and `TestSecretsStoreRefresh`.

- `zone` `Setting` (`cloudflare_zone_setting`, and other resources with Terraform `DynamicPseudoType` attributes): `Update` failed every `PATCH` with `400 Invalid value for zone setting <id>` because upjet's `NewTFDynamicValueConversion` wraps `value` in a `{"type": ..., "value": ...}` envelope on `ToTerraform` and `FileProducer.BuildMainTF` wrote that envelope directly into `main.tf.json`, where OpenTofu treats it as a literal 2-field object instead of the setting value. Added `patches/upjet-dynamic-config-no-envelope.patch` so `main.tf.json` receives the unwrapped (and canonicalized) HCL JSON values while `EnsureTFState` keeps applying `dynamicValueConversion` to `terraform.tfstate`. Covered by unit tests in `config/vendor_patch_test.go` and an integration test (`TestZoneSettingUpdate`) against the real Cloudflare Terraform provider binary.
- A new managed resource whose external name is provider-generated (`IdentifierFromProvider`, e.g. `dns` `Record`) failed every observe with `cannot run refresh: refresh failed: failed to make http request: missing required dns_record_id parameter` and was never created. Upjet v2.5.1 writes a synthetic Terraform state with `id = ""` before the first refresh, and the Cloudflare v5 Read rejects an empty id client-side. `make vendor` now runs `go mod vendor` and applies `patches/*.patch`, failing if a patch does not apply; the vendored upjet carries [crossplane/upjet#789](https://github.com/crossplane/upjet/pull/789), which skips the synthetic state until the resource has an id. This restores the behaviour of the `wildbitca/upjet` fork used before 1.0.0. Previously `patches/apply.sh` silently patched nothing, because `make vendor` never created `vendor/`.

## [1.0.4] - 2026-11-10

### Fixed

- `authenticated` `OriginPulls`: v1.0.3 seeded the computed top-level `hostname` into the Terraform parameters, which made every existing resource fail with "Invalid Configuration for Read-Only Attribute". The seed is removed; `hostname` is now injected only into the in-memory observation (used as prior state, never as configuration) by an initializer, so new resources refresh correctly and existing ones are unaffected. Covered by an integration test against the real pinned provider binary.

## [1.0.3] - 2026-11-10

### Fixed

- `authenticated` `OriginPulls` (`cloudflare_authenticated_origin_pulls`): a newly created managed resource failed its first refresh with "missing required hostname parameter" because the upstream Read() uses the computed top-level `hostname`, which is empty in the reconstructed state. The top-level `hostname` is now seeded from `config[0].hostname`; existing resources are unaffected.

## [1.0.0] - 2026-10-29

First stable release of the provider family (all Wildbit upjet providers move
to 1.x). Upgrades the toolchain and the wrapped Terraform provider.

### Migration

See [docs/migration/cloudflare-5.28-breaking-changes.md](docs/migration/cloudflare-5.28-breaking-changes.md).
Before upgrading: delete or migrate any `Domain` (`registrar`) resources and
remove the `provider-cloudflare-registrar` package from your cluster (old
registrar package versions remain on the registry but receive no updates);
update manifests that use the renamed or newly required fields listed under
"Breaking schema changes". Install the new `provider-cloudflare-monetization`
package only if you need `Rules`.

### Changed

- Upgraded the upstream Cloudflare Terraform provider from `v5.27.0` to `v5.28.1`; schema, CRDs and controllers regenerated.
- Upgraded OpenTofu (provider schema extraction and image build) from `1.11.5` to `1.13.2`.
- Upgraded `crossplane/upjet` from the `wildbitca/upjet` fork `v2.2.3` to upstream `v2.5.1` (the `replace` directive was dropped), `crossplane-runtime` to `v2.4.0`, added `crossplane/apis/v2` `v2.4.1`, `controller-runtime` to `v0.24.1`, Kubernetes libraries to `v0.36.3`, `controller-tools` to `v0.20.0` and `crossplane-tools` to the latest. Go directive is now `1.26.8`.
- `ProviderConfig` types now use `crossplane/apis/v2/core/v2` (`xpv2`) instead of `crossplane-runtime` `apis/common/v1|v2`; the CRD schema is unchanged.
- Hand-written `providerconfig` controllers expose `SetupWebhookWithManager`, and the generated main now registers the conversion webhooks (only when a webhook certificate directory is configured).

### Added

- `Rules` (from `cloudflare_monetization_rules`, new in upstream `v5.28.0`) in the new `monetization` sub-provider, zone-scoped with `zoneId` references; the zone ID is used as the external name.
- New optional fields: `workers` `KVNamespace` `mode` (KV Instant), `Script` `bindingsInherit = strict` and Durable Object binding `retry`, `zero` access application `targetCriteria` include/require/exclude, identity provider `config.loginPageAutoPrompt` and `passkeys` type, gateway certificate `region`, pages project `buildImageAutoUpgrade.fromVersion|toVersion`, `ai` search instance `metadata.createdFromEmdashPlugin`.

### Removed

- **BREAKING** — `Domain` (`registrar` group, from `cloudflare_registrar_domain`) and the `registrar` sub-provider: removed upstream in `v5.28.0` with no replacement.

### Breaking schema changes (upstream `v5.28.0`)

- **BREAKING** — `ShieldDiscoveryOperation` (`api` group): `operationId` renamed to `discoveryId`, `zoneId` is now required.
- **BREAKING** — `SecurityTrustedDomains` (`email` group): `isRecent`, `isRegex` and `isSimilarity` are now required.
- **BREAKING** — `TrustOrganization` (`zero` group): `mfaSshPivKeyRequirements` replaced by `mfaPivKeyRequirements`.
- `zero` DLP entries: the computed `wordList` attribute is now a list of strings (observation only).

### Fork patches

- `wildbitca/upjet` fork `v2.2.3` is no longer used. `cloudflare_zone_setting` does not receive a CEL required-parameter rule for the dynamic `value` under upstream `v2.5.1`; the dynamic envelope unwrap is not needed by the CLI runtime.

## [0.2.12] - 2026-07-10

Exposes two managed resources that the upstream Cloudflare Terraform provider
`v5.22.0` made available. Both are folded into existing sub-providers, so no new
family package or cluster wiring is introduced. Purely additive.

### Added

- `MOQRelay` (from `cloudflare_moq_relay`) — a Media over QUIC (MoQ) relay, new in upstream `v5.22.0`. It is homed in the existing `stream` sub-provider (`xpkg.upbound.io/wildbitca/provider-cloudflare-stream`) rather than a standalone group, so no new package/wiring is required. Account-scoped; `accountId` supports cross-resource references/selectors (`accountIdRef`/`accountIdSelector`). Available in both the cluster-scoped (`stream.upjet-cloudflare.upbound.io`) and namespaced (`stream.upjet-cloudflare.m.upbound.io`) API groups.
- `OAuthClient` (from `cloudflare_oauth_client`) — an account-scoped OAuth application. The upstream resource gained full CRUD in `v5.22.0` (it was previously incomplete and therefore not exposed), so it is now included. It is homed in the existing `account` sub-provider (`xpkg.upbound.io/wildbitca/provider-cloudflare-account`); `accountId` supports references/selectors. Available in both `account.upjet-cloudflare.upbound.io` and `account.upjet-cloudflare.m.upbound.io` groups.
- Managed resource count increased from 213 to 215 per scope. No sub-providers were added or removed.

## [0.2.11] - 2026-07-10

Upgrades the upstream Cloudflare Terraform provider from `v5.21.1` to `v5.22.0`
and regenerates the provider schema, CRDs, and controllers. This is a minor
upstream release and is almost entirely additive (many resources gained new
optional fields). One managed resource has a **breaking** schema change — see
below.

### Changed

- Upgraded the upstream Cloudflare Terraform provider from `v5.21.1` to `v5.22.0`; provider schema, CRDs, and controllers were regenerated. No sub-providers were added or removed (213 managed resources per scope, unchanged).
- **BREAKING** — `SearchInstance` (`ai` group, from `cloudflare_ai_search_instance`): the `crawlOptions` block (`spec.forProvider.crawlOptions` with `depth`, `includeExternalLinks`, `includeSubdomains`, `maxAge`, `source`) was removed upstream and replaced by a new optional `customDomains` (`custom_domains`) string list. Any resource that set `crawlOptions` must migrate to `customDomains`.
- Relaxed from required to optional (non-breaking): `Transforms` (`managed` group) — `managedRequestHeaders` and `managedResponseHeaders` are no longer required.
- Additive new optional fields across many resources, notably `workers` `Script` and `worker` `Version` (e.g. `cacheOptions`, `packageDependencies`), `stream` `LiveInput` (`keysRotatedAt`), and several `zero` trust resources.

## [0.2.10] - 2026-07-09

Upgrades the upstream Cloudflare Terraform provider from `v5.18.0` to `v5.21.1`
and adds a new Secrets Store sub-provider. Despite the patch-level tag, this
release contains **breaking changes** to several existing managed resources
(driven by the upstream provider upgrade). See
[`docs/migration/cloudflare-5.21-breaking-changes.md`](docs/migration/cloudflare-5.21-breaking-changes.md)
and the migration notes below **before** upgrading sub-providers that manage
live resources.

### Added

- New `secretsstore` sub-provider (`xpkg.upbound.io/wildbitca/provider-cloudflare-secretsstore`) with two managed resources:
  - `Store` (from `cloudflare_secrets_store`) — an account-scoped secrets store.
  - `StoreSecret` (from `cloudflare_secrets_store_secret`) — a secret within a store.
  - Available in both the cluster-scoped (`secretsstore.upjet-cloudflare.upbound.io`) and namespaced (`secretsstore.upjet-cloudflare.m.upbound.io`) API groups.
  - `StoreSecret.spec.forProvider.value` is provided as a Kubernetes `Secret` reference (`valueSecretRef`); the plaintext value is never stored in the resource spec.
  - `storeId` and `accountId` support cross-resource references/selectors (`storeIdRef`/`storeIdSelector`, `accountIdRef`/`accountIdSelector`).

### Changed

- Upgraded the upstream Cloudflare Terraform provider from `v5.18.0` to `v5.21.1`; provider schema, CRDs, and controllers were regenerated. Many resources gained new optional fields (additive).
- Hardened the runtime image build (`apk add`) with retries to tolerate transient Alpine mirror timeouts in the parallel publish matrix.
- **BREAKING** — `EmailSecurityTrustedDomains` (`email` group): `pattern` is now **required** (was optional); the `body` block was removed.
- **BREAKING** — `NetworkMonitoringRule` (`magic` group): `automaticAdvertisement`, `prefixes`, and `type` are now **required** (were optional).
- **BREAKING** — `Job` and `OwnershipChallenge` (`logpush` group): `destinationConf` is now **sensitive** and must be supplied via `destinationConfSecretRef` (a Kubernetes `Secret` reference) instead of a plaintext field.
- **BREAKING** — `TrustAccessAIControlsMcpServer` (`zero` group): `authCredentials` is now **sensitive** and must be supplied via `authCredentialsSecretRef`.
- `id` changed type from number to string on `EmailSecurityBlockSender`, `EmailSecurityImpersonationRegistry`, and `EmailSecurityTrustedDomains` (computed/status field; re-observed on reconcile).
- Relaxed from required to optional (non-breaking): `source`/`type` on `AI SearchInstance`, `zoneId` on `ApiShieldDiscoveryOperation` and `WorkersCustomDomain`, `ssl` on `CustomHostname`, `notificationUrl` on `StreamWebhook`.

### Removed

- **BREAKING** — `NetworkMonitoringRule` (`magic` group): the `bandwidth` field was removed; use `bandwidthThreshold` instead.
- `Watermark` (`stream` group): the previously required `file` field was removed (watermarks are now created from `url`). Existing, already-created watermarks are unaffected; manifests still setting `file` will have it pruned.
- `EmailSecurityTrustedDomains` (`email` group): the `body` block was removed (superseded by the flat `pattern`/`isRegex`/`isRecent`/`isSimilarity` fields).

### Migration notes

For providers that manage **live** resources of the affected kinds, reconcile the managed-resource manifests **before** upgrading, otherwise updates will fail schema/CEL validation. Full before/after examples are in
[`docs/migration/cloudflare-5.21-breaking-changes.md`](docs/migration/cloudflare-5.21-breaking-changes.md).

- `EmailSecurityTrustedDomains`: add `spec.forProvider.pattern`.
- `NetworkMonitoringRule`: add `automaticAdvertisement`, `prefixes`, `type`; replace `bandwidth` with `bandwidthThreshold`.
- `logpush` `Job` / `OwnershipChallenge`: create a Kubernetes `Secret` with the destination configuration and reference it via `destinationConfSecretRef` (remove the plaintext `destinationConf`).
- `zero` `TrustAccessAIControlsMcpServer`: move `authCredentials` into a Kubernetes `Secret` referenced by `authCredentialsSecretRef`.
- `stream` `Watermark`: no action for existing watermarks; drop `file` from manifests.

[Unreleased]: https://github.com/wildbitca/provider-upjet-cloudflare/compare/v0.2.10...HEAD
[0.2.10]: https://github.com/wildbitca/provider-upjet-cloudflare/compare/v0.2.6...v0.2.10
