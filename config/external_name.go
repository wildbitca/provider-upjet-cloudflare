package config

import (
	"context"
	"fmt"
	"strings"

	"github.com/crossplane/upjet/v2/pkg/config"
)

// zoneIDAsExternalName is a custom ExternalName config for singleton resources
// that are scoped to a zone but whose Terraform provider schema does not
// include an `id` attribute in the state. For these resources, the zone_id
// attribute is used as the external name / Terraform import identifier.
var zoneIDAsExternalName = config.ExternalName{
	SetIdentifierArgumentFn: config.NopSetIdentifierArgument,
	GetExternalNameFn: func(tfstate map[string]interface{}) (string, error) {
		if id, ok := tfstate["zone_id"].(string); ok && id != "" {
			return id, nil
		}
		if id, ok := tfstate["id"].(string); ok && id != "" {
			return id, nil
		}
		return "", fmt.Errorf("cannot determine external name: neither id nor zone_id found in tfstate")
	},
	GetIDFn:                config.ExternalNameAsID,
	DisableNameInitializer: true,
}

// accountIDAsExternalName is a custom ExternalName config for
// cloudflare_zero_trust_organization. This resource is a per-account
// singleton whose TF provider schema:
//   - never sets the `id` attribute in TF state (it remains null after apply/refresh)
//   - does not support `terraform import` (documented CF provider limitation)
//
// Using account_id as the external name works because:
//  1. After CREATE/UPDATE, TF state always has account_id populated.
//  2. GetExternalNameFn falls back to account_id when id is absent.
//
// Pod-restart recovery: when the ephemeral TF workspace is empty, the
// import attempt fails (unsupported). upjet then falls through to CREATE,
// which is idempotent for this singleton — CF updates the existing org.
// The next observe reads account_id from the freshly populated state.
var accountIDAsExternalName = config.ExternalName{
	SetIdentifierArgumentFn: func(base map[string]interface{}, externalName string) {
		base["account_id"] = externalName
	},
	GetExternalNameFn: func(tfstate map[string]interface{}) (string, error) {
		if id, ok := tfstate["account_id"].(string); ok && id != "" {
			return id, nil
		}
		if id, ok := tfstate["id"].(string); ok && id != "" {
			return id, nil
		}
		return "", fmt.Errorf("cannot determine external name: neither account_id nor id found in tfstate")
	},
	// cloudflare_zero_trust_organization does not support terraform import
	// (documented CF provider limitation). Return "" so upjet skips the import
	// attempt and falls through to CREATE, which is idempotent for this
	// account-level singleton — CF updates the existing org in-place.
	GetIDFn: func(_ context.Context, _ string, _ map[string]interface{}, _ map[string]interface{}) (string, error) {
		return "", nil
	},
	OmittedFields:          []string{"account_id"},
	DisableNameInitializer: true,
}

// idScope is a Cloudflare scope (account or zone) that can own a resource.
type idScope struct {
	segment string
	attr    string
}

var (
	accountScope = idScope{segment: "accounts", attr: "account_id"}
	zoneScope    = idScope{segment: "zones", attr: "zone_id"}
)

type idScopes []idScope

// parse splits "<segment>/<id>" into the scope and its ID.
func (ss idScopes) parse(externalName string) (idScope, string, bool) {
	segment, id, ok := strings.Cut(externalName, "/")
	if !ok || id == "" || strings.Contains(id, "/") {
		return idScope{}, "", false
	}
	for _, s := range ss {
		if s.segment == segment {
			return s, id, true
		}
	}
	return idScope{}, "", false
}

// nameFrom builds "<segment>/<id>" from the first scope attribute set in args.
func (ss idScopes) nameFrom(args map[string]interface{}) (string, bool) {
	for _, s := range ss {
		if id, ok := args[s.attr].(string); ok && id != "" {
			return s.segment + "/" + id, true
		}
	}
	return "", false
}

func (ss idScopes) attrs() string {
	a := make([]string, len(ss))
	for i, s := range ss {
		a[i] = s.attr
	}
	return strings.Join(a, ", ")
}

// scopeIDAsExternalName is for singletons with no `id` attribute that can be
// owned by any one of several scopes. The external name is
// "<segment>/<scope id>" (e.g. "accounts/<account_id>"), which is also the
// Terraform import ID, and it sets the matching scope argument.
func scopeIDAsExternalName(scopes ...idScope) config.ExternalName {
	ss := idScopes(scopes)
	return config.ExternalName{
		SetIdentifierArgumentFn: func(base map[string]interface{}, externalName string) {
			if s, id, ok := ss.parse(externalName); ok {
				base[s.attr] = id
			}
		},
		GetExternalNameFn: func(tfstate map[string]interface{}) (string, error) {
			if name, ok := ss.nameFrom(tfstate); ok {
				return name, nil
			}
			return "", fmt.Errorf("cannot determine external name: none of %s found in tfstate", ss.attrs())
		},
		GetIDFn: config.ExternalNameAsID,
		GetImportIDFn: func(_ context.Context, externalName string, parameters, _ map[string]interface{}) (string, error) {
			if externalName == "" {
				return "", nil
			}
			if _, _, ok := ss.parse(externalName); ok {
				return externalName, nil
			}
			if name, ok := ss.nameFrom(parameters); ok {
				return name, nil
			}
			return "", fmt.Errorf("cannot determine import ID: external name %q has no known scope prefix and none of %s is set",
				externalName, ss.attrs())
		},
		DisableNameInitializer: true,
	}
}

// bucketNameAsExternalName is a custom ExternalName config for R2
// bucket-scoped singletons (lifecycle, cors, lock, sippy, event
// notification). These resources' Terraform Plugin Framework schema:
//   - never sets the `id` attribute in TF state (PUT /lifecycle and
//     similar endpoints return 204 No Content — no id field exists)
//   - the parent bucket is unambiguously identified by `bucket_name` +
//     account_id, so the bucket name is the natural identifier.
//
// Without this, observe fails with "cannot find id in tfstate" and the
// resource stays SYNCED=False even though Create/Update went through.
var bucketNameAsExternalName = config.ExternalName{
	SetIdentifierArgumentFn: func(base map[string]interface{}, externalName string) {
		base["bucket_name"] = externalName
	},
	GetExternalNameFn: func(tfstate map[string]interface{}) (string, error) {
		if id, ok := tfstate["bucket_name"].(string); ok && id != "" {
			return id, nil
		}
		if id, ok := tfstate["id"].(string); ok && id != "" {
			return id, nil
		}
		return "", fmt.Errorf("cannot determine external name: neither bucket_name nor id found in tfstate")
	},
	// R2 bucket-scoped singletons do not support `terraform import`
	// (no documented importable id format). Return "" so upjet skips
	// the import attempt and falls through to CREATE, which is
	// idempotent for these singletons (PUT replaces the existing
	// config on the bucket).
	GetIDFn: func(_ context.Context, _ string, _ map[string]interface{}, _ map[string]interface{}) (string, error) {
		return "", nil
	},
	OmittedFields:          []string{"bucket_name"},
	DisableNameInitializer: true,
}

// attributeAsExternalName is a custom ExternalName config for resources whose
// Terraform schema has no `id` attribute but is keyed by a required argument
// (e.g. cloudflare_r2_custom_domain by `domain`). The argument stays in
// spec.forProvider and the external name is read back from it in the state.
//
// Without this, observe fails with "cannot find id in tfstate" and the
// resource stays SYNCED=False even though Create went through.
func attributeAsExternalName(attr string) config.ExternalName {
	return config.ExternalName{
		SetIdentifierArgumentFn: config.NopSetIdentifierArgument,
		GetExternalNameFn: func(tfstate map[string]interface{}) (string, error) {
			if v, ok := tfstate[attr].(string); ok && v != "" {
				return v, nil
			}
			return "", fmt.Errorf("cannot determine external name: %s not found in tfstate", attr)
		},
		GetIDFn:                config.ExternalNameAsID,
		DisableNameInitializer: true,
	}
}

// workersRouteExternalName keeps the Cloudflare route ID as the Crossplane
// external name while using the provider's required zone_id/route_id import ID.
var workersRouteExternalName = config.ExternalName{
	SetIdentifierArgumentFn: config.NopSetIdentifierArgument,
	GetExternalNameFn:       config.IDAsExternalName,
	GetIDFn:                 config.ExternalNameAsID,
	GetImportIDFn: func(_ context.Context, externalName string, parameters, _ map[string]interface{}) (string, error) {
		if externalName == "" {
			return "", nil
		}
		zoneID, ok := parameters["zone_id"].(string)
		if !ok || zoneID == "" {
			return "", fmt.Errorf("cannot determine workers route import ID: zone_id is required")
		}
		return zoneID + "/" + externalName, nil
	},
	DisableNameInitializer: true,
}

func extractLeafID(externalName string, expectedSegments int) (string, bool, error) {
	if externalName == "" {
		return "", false, nil
	}
	if !strings.Contains(externalName, "/") {
		return externalName, false, nil
	}
	parts := strings.Split(externalName, "/")
	if len(parts) != expectedSegments {
		return "", false, fmt.Errorf("invalid external name %q: expected bare ID or %d slash-separated segments", externalName, expectedSegments)
	}
	for _, p := range parts {
		if p == "" {
			return "", false, fmt.Errorf("invalid external name %q: empty segment", externalName)
		}
	}
	return parts[expectedSegments-1], true, nil
}

// scopedExternalName keeps the provider-generated leaf ID (`tfstate["id"]`) as
// the Crossplane external name and TF state ID for Refresh/Read, while building
// the slash-joined `<scopeKeys...>/<id>` import ID for `terraform import`.
// GetIDFn also accepts legacy composite external names and strips the scope
// prefix so Refresh never sends a composite path to the single-resource Read API.
func scopedExternalName(scopeKeys ...string) config.ExternalName {
	expectedSegments := len(scopeKeys) + 1
	return config.ExternalName{
		SetIdentifierArgumentFn: config.NopSetIdentifierArgument,
		GetExternalNameFn:       config.IDAsExternalName,
		GetIDFn: func(_ context.Context, externalName string, _, _ map[string]interface{}) (string, error) {
			leafID, _, err := extractLeafID(externalName, expectedSegments)
			return leafID, err
		},
		GetImportIDFn: func(_ context.Context, externalName string, parameters, _ map[string]interface{}) (string, error) {
			leafID, isComposite, err := extractLeafID(externalName, expectedSegments)
			if err != nil {
				return "", err
			}
			if leafID == "" {
				return "", nil
			}
			if isComposite {
				return externalName, nil
			}
			parts := make([]string, 0, expectedSegments)
			for _, key := range scopeKeys {
				v, ok := parameters[key].(string)
				if !ok || v == "" {
					return "", fmt.Errorf("cannot determine import ID: %s is required", key)
				}
				parts = append(parts, v)
			}
			parts = append(parts, leafID)
			return strings.Join(parts, "/"), nil
		},
		DisableNameInitializer: true,
	}
}

// ExternalNameConfigs contains all external name configurations for this
// provider. Cloudflare uses Terraform Plugin Framework. All 198 managed
// resources use IdentifierFromProvider (provider-generated IDs).
// Resources whose TF provider schema omits the `id` attribute use
// zoneIDAsExternalName / accountIDAsExternalName / scopeIDAsExternalName /
// bucketNameAsExternalName / attributeAsExternalName depending on their scope.
// See https://registry.terraform.io/providers/cloudflare/cloudflare/latest/docs
var ExternalNameConfigs = map[string]config.ExternalName{
	"cloudflare_access_rule":                                     config.IdentifierFromProvider,
	"cloudflare_account":                                         config.IdentifierFromProvider,
	"cloudflare_account_dns_settings":                            attributeAsExternalName("account_id"),
	"cloudflare_account_dns_settings_internal_view":              config.IdentifierFromProvider,
	"cloudflare_account_member":                                  config.IdentifierFromProvider,
	"cloudflare_account_subscription":                            config.IdentifierFromProvider,
	"cloudflare_account_token":                                   config.IdentifierFromProvider,
	"cloudflare_address_map":                                     config.IdentifierFromProvider,
	"cloudflare_ai_search_instance":                              config.IdentifierFromProvider,
	"cloudflare_ai_search_token":                                 config.IdentifierFromProvider,
	"cloudflare_api_shield":                                      config.IdentifierFromProvider,
	"cloudflare_api_shield_discovery_operation":                  config.IdentifierFromProvider,
	"cloudflare_api_shield_operation":                            config.IdentifierFromProvider,
	"cloudflare_api_shield_operation_schema_validation_settings": config.IdentifierFromProvider,
	"cloudflare_api_shield_schema":                               config.IdentifierFromProvider,
	"cloudflare_api_shield_schema_validation_settings":           config.IdentifierFromProvider,
	"cloudflare_api_token":                                       config.IdentifierFromProvider,
	"cloudflare_argo_smart_routing":                              config.IdentifierFromProvider,
	"cloudflare_argo_tiered_caching":                             config.IdentifierFromProvider,
	"cloudflare_authenticated_origin_pulls":                      config.IdentifierFromProvider,
	"cloudflare_authenticated_origin_pulls_certificate":          config.IdentifierFromProvider,
	"cloudflare_authenticated_origin_pulls_hostname_certificate": config.IdentifierFromProvider,
	"cloudflare_authenticated_origin_pulls_settings":             config.IdentifierFromProvider,
	"cloudflare_bot_management":                                  config.IdentifierFromProvider,
	"cloudflare_byo_ip_prefix":                                   config.IdentifierFromProvider,
	"cloudflare_calls_sfu_app":                                   config.IdentifierFromProvider,
	"cloudflare_calls_turn_app":                                  config.IdentifierFromProvider,
	"cloudflare_certificate_pack":                                config.IdentifierFromProvider,
	"cloudflare_cloud_connector_rules":                           config.IdentifierFromProvider,
	"cloudflare_cloudforce_one_request":                          config.IdentifierFromProvider,
	"cloudflare_cloudforce_one_request_asset":                    config.IdentifierFromProvider,
	"cloudflare_cloudforce_one_request_message":                  config.IdentifierFromProvider,
	"cloudflare_cloudforce_one_request_priority":                 config.IdentifierFromProvider,
	"cloudflare_connectivity_directory_service":                  config.IdentifierFromProvider,
	"cloudflare_content_scanning":                                zoneIDAsExternalName,
	"cloudflare_content_scanning_expression":                     config.IdentifierFromProvider,
	"cloudflare_custom_hostname":                                 config.IdentifierFromProvider,
	"cloudflare_custom_hostname_fallback_origin":                 config.IdentifierFromProvider,
	"cloudflare_custom_pages":                                    config.IdentifierFromProvider,
	"cloudflare_custom_ssl":                                      config.IdentifierFromProvider,
	"cloudflare_d1_database":                                     config.IdentifierFromProvider,
	"cloudflare_dns_firewall":                                    config.IdentifierFromProvider,
	"cloudflare_dns_record":                                      config.IdentifierFromProvider,
	"cloudflare_dns_zone_transfers_acl":                          config.IdentifierFromProvider,
	"cloudflare_dns_zone_transfers_incoming":                     config.IdentifierFromProvider,
	"cloudflare_dns_zone_transfers_outgoing":                     config.IdentifierFromProvider,
	"cloudflare_dns_zone_transfers_peer":                         config.IdentifierFromProvider,
	"cloudflare_dns_zone_transfers_tsig":                         config.IdentifierFromProvider,
	"cloudflare_email_routing_address":                           config.IdentifierFromProvider,
	"cloudflare_email_routing_catch_all":                         config.IdentifierFromProvider,
	"cloudflare_email_routing_dns":                               config.IdentifierFromProvider,
	"cloudflare_email_routing_rule":                              config.IdentifierFromProvider,
	"cloudflare_email_routing_settings":                          config.IdentifierFromProvider,
	"cloudflare_email_security_block_sender":                     config.IdentifierFromProvider,
	"cloudflare_email_security_impersonation_registry":           config.IdentifierFromProvider,
	"cloudflare_email_security_trusted_domains":                  config.IdentifierFromProvider,
	"cloudflare_filter":                                          config.IdentifierFromProvider,
	"cloudflare_firewall_rule":                                   config.IdentifierFromProvider,
	"cloudflare_healthcheck":                                     config.IdentifierFromProvider,
	"cloudflare_hostname_tls_setting":                            config.IdentifierFromProvider,
	"cloudflare_hyperdrive_config":                               config.IdentifierFromProvider,
	"cloudflare_image":                                           config.IdentifierFromProvider,
	"cloudflare_image_variant":                                   config.IdentifierFromProvider,
	"cloudflare_keyless_certificate":                             config.IdentifierFromProvider,
	"cloudflare_leaked_credential_check":                         zoneIDAsExternalName,
	"cloudflare_leaked_credential_check_rule":                    config.IdentifierFromProvider,
	"cloudflare_list":                                            config.IdentifierFromProvider,
	"cloudflare_list_item":                                       config.IdentifierFromProvider,
	"cloudflare_load_balancer":                                   config.IdentifierFromProvider,
	"cloudflare_load_balancer_monitor":                           config.IdentifierFromProvider,
	"cloudflare_load_balancer_pool":                              config.IdentifierFromProvider,
	"cloudflare_logpull_retention":                               config.IdentifierFromProvider,
	"cloudflare_logpush_job":                                     config.IdentifierFromProvider,
	"cloudflare_logpush_ownership_challenge":                     config.IdentifierFromProvider,
	"cloudflare_magic_network_monitoring_configuration":          attributeAsExternalName("account_id"),
	"cloudflare_magic_network_monitoring_rule":                   config.IdentifierFromProvider,
	"cloudflare_magic_transit_connector":                         config.IdentifierFromProvider,
	"cloudflare_magic_transit_site":                              config.IdentifierFromProvider,
	"cloudflare_magic_transit_site_acl":                          config.IdentifierFromProvider,
	"cloudflare_magic_transit_site_lan":                          config.IdentifierFromProvider,
	"cloudflare_magic_transit_site_wan":                          config.IdentifierFromProvider,
	"cloudflare_magic_wan_gre_tunnel":                            config.IdentifierFromProvider,
	"cloudflare_magic_wan_ipsec_tunnel":                          config.IdentifierFromProvider,
	"cloudflare_magic_wan_static_route":                          config.IdentifierFromProvider,
	"cloudflare_managed_transforms":                              zoneIDAsExternalName,
	"cloudflare_monetization_rules":                              zoneIDAsExternalName,
	"cloudflare_moq_relay":                                       config.IdentifierFromProvider,
	"cloudflare_mtls_certificate":                                config.IdentifierFromProvider,
	"cloudflare_notification_policy":                             config.IdentifierFromProvider,
	"cloudflare_notification_policy_webhooks":                    config.IdentifierFromProvider,
	"cloudflare_oauth_client":                                    config.IdentifierFromProvider,
	"cloudflare_observatory_scheduled_test":                      config.IdentifierFromProvider,
	"cloudflare_organization":                                    config.IdentifierFromProvider,
	"cloudflare_organization_profile":                            config.IdentifierFromProvider,
	"cloudflare_origin_ca_certificate":                           config.IdentifierFromProvider,
	"cloudflare_page_rule":                                       config.IdentifierFromProvider,
	"cloudflare_page_shield_policy":                              config.IdentifierFromProvider,
	"cloudflare_pages_domain":                                    config.IdentifierFromProvider,
	"cloudflare_pages_project":                                   config.IdentifierFromProvider,
	"cloudflare_queue":                                           config.IdentifierFromProvider,
	"cloudflare_queue_consumer":                                  config.IdentifierFromProvider,
	"cloudflare_r2_bucket":                                       config.IdentifierFromProvider,
	// R2 bucket-scoped singletons: TF provider does not populate `id` in
	// state (PUT endpoints return 204). Use bucket_name as external name.
	"cloudflare_r2_bucket_cors":                                          bucketNameAsExternalName,
	"cloudflare_r2_bucket_event_notification":                            bucketNameAsExternalName,
	"cloudflare_r2_bucket_lifecycle":                                     bucketNameAsExternalName,
	"cloudflare_r2_bucket_lock":                                          bucketNameAsExternalName,
	"cloudflare_r2_bucket_sippy":                                         bucketNameAsExternalName,
	"cloudflare_r2_custom_domain":                                        attributeAsExternalName("domain"),
	"cloudflare_r2_managed_domain":                                       attributeAsExternalName("bucket_name"),
	"cloudflare_rate_limit":                                              config.IdentifierFromProvider,
	"cloudflare_regional_hostname":                                       config.IdentifierFromProvider,
	"cloudflare_regional_tiered_cache":                                   config.IdentifierFromProvider,
	"cloudflare_ruleset":                                                 config.IdentifierFromProvider,
	"cloudflare_schema_validation_operation_settings":                    config.IdentifierFromProvider,
	"cloudflare_schema_validation_schemas":                               config.IdentifierFromProvider,
	"cloudflare_schema_validation_settings":                              zoneIDAsExternalName,
	"cloudflare_secrets_store":                                           scopedExternalName("account_id"),
	"cloudflare_secrets_store_secret":                                    scopedExternalName("account_id", "store_id"),
	"cloudflare_snippet":                                                 config.IdentifierFromProvider,
	"cloudflare_snippet_rules":                                           config.IdentifierFromProvider,
	"cloudflare_snippets":                                                config.IdentifierFromProvider,
	"cloudflare_spectrum_application":                                    config.IdentifierFromProvider,
	"cloudflare_sso_connector":                                           config.IdentifierFromProvider,
	"cloudflare_stream":                                                  config.IdentifierFromProvider,
	"cloudflare_stream_audio_track":                                      config.IdentifierFromProvider,
	"cloudflare_stream_caption_language":                                 config.IdentifierFromProvider,
	"cloudflare_stream_download":                                         config.IdentifierFromProvider,
	"cloudflare_stream_key":                                              scopedExternalName("account_id"),
	"cloudflare_stream_live_input":                                       config.IdentifierFromProvider,
	"cloudflare_stream_watermark":                                        config.IdentifierFromProvider,
	"cloudflare_stream_webhook":                                          config.IdentifierFromProvider,
	"cloudflare_tiered_cache":                                            config.IdentifierFromProvider,
	"cloudflare_token_validation_config":                                 config.IdentifierFromProvider,
	"cloudflare_token_validation_rules":                                  config.IdentifierFromProvider,
	"cloudflare_total_tls":                                               config.IdentifierFromProvider,
	"cloudflare_turnstile_widget":                                        config.IdentifierFromProvider,
	"cloudflare_universal_ssl_setting":                                   config.IdentifierFromProvider,
	"cloudflare_url_normalization_settings":                              config.IdentifierFromProvider,
	"cloudflare_user":                                                    config.IdentifierFromProvider,
	"cloudflare_user_agent_blocking_rule":                                config.IdentifierFromProvider,
	"cloudflare_waiting_room":                                            config.IdentifierFromProvider,
	"cloudflare_waiting_room_event":                                      config.IdentifierFromProvider,
	"cloudflare_waiting_room_rules":                                      config.IdentifierFromProvider,
	"cloudflare_waiting_room_settings":                                   config.IdentifierFromProvider,
	"cloudflare_web3_hostname":                                           config.IdentifierFromProvider,
	"cloudflare_web_analytics_rule":                                      config.IdentifierFromProvider,
	"cloudflare_web_analytics_site":                                      config.IdentifierFromProvider,
	"cloudflare_worker":                                                  config.IdentifierFromProvider,
	"cloudflare_worker_version":                                          config.IdentifierFromProvider,
	"cloudflare_workers_cron_trigger":                                    config.IdentifierFromProvider,
	"cloudflare_workers_custom_domain":                                   config.IdentifierFromProvider,
	"cloudflare_workers_deployment":                                      config.IdentifierFromProvider,
	"cloudflare_workers_for_platforms_dispatch_namespace":                config.IdentifierFromProvider,
	"cloudflare_workers_kv":                                              config.IdentifierFromProvider,
	"cloudflare_workers_kv_namespace":                                    config.IdentifierFromProvider,
	"cloudflare_workers_route":                                           workersRouteExternalName,
	"cloudflare_workers_script":                                          config.IdentifierFromProvider,
	"cloudflare_workers_script_subdomain":                                config.IdentifierFromProvider,
	"cloudflare_workflow":                                                config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_ai_controls_mcp_portal":                config.ParameterAsIdentifier("id"),
	"cloudflare_zero_trust_access_ai_controls_mcp_server":                config.ParameterAsIdentifier("id"),
	"cloudflare_zero_trust_access_application":                           config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_custom_page":                           config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_group":                                 config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_identity_provider":                     config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_infrastructure_target":                 config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_key_configuration":                     config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_mtls_certificate":                      config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_mtls_hostname_settings":                scopeIDAsExternalName(accountScope, zoneScope),
	"cloudflare_zero_trust_access_policy":                                config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_service_token":                         config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_short_lived_certificate":               config.IdentifierFromProvider,
	"cloudflare_zero_trust_access_tag":                                   config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_custom_profile":                        config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_custom_profile_local_domain_fallback":  config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_default_profile":                       config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_default_profile_certificates":          zoneIDAsExternalName,
	"cloudflare_zero_trust_device_default_profile_local_domain_fallback": config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_managed_networks":                      config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_posture_integration":                   config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_posture_rule":                          config.IdentifierFromProvider,
	"cloudflare_zero_trust_device_settings":                              attributeAsExternalName("account_id"),
	"cloudflare_zero_trust_dex_test":                                     config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_custom_entry":                             config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_custom_profile":                           config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_dataset":                                  config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_entry":                                    config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_integration_entry":                        config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_predefined_entry":                         config.IdentifierFromProvider,
	"cloudflare_zero_trust_dlp_predefined_profile":                       config.IdentifierFromProvider,
	"cloudflare_zero_trust_dns_location":                                 config.IdentifierFromProvider,
	"cloudflare_zero_trust_gateway_certificate":                          config.IdentifierFromProvider,
	"cloudflare_zero_trust_gateway_logging":                              config.IdentifierFromProvider,
	"cloudflare_zero_trust_gateway_policy":                               config.IdentifierFromProvider,
	"cloudflare_zero_trust_gateway_proxy_endpoint":                       config.IdentifierFromProvider,
	"cloudflare_zero_trust_gateway_settings":                             config.IdentifierFromProvider,
	"cloudflare_zero_trust_list":                                         config.IdentifierFromProvider,
	"cloudflare_zero_trust_network_hostname_route":                       config.IdentifierFromProvider,
	// TrustOrganization is a singleton per account; TF uses account_id as ID.
	"cloudflare_zero_trust_organization":                       accountIDAsExternalName,
	"cloudflare_zero_trust_risk_behavior":                      attributeAsExternalName("account_id"),
	"cloudflare_zero_trust_risk_scoring_integration":           config.IdentifierFromProvider,
	"cloudflare_zero_trust_tunnel_cloudflared":                 scopedExternalName("account_id"),
	"cloudflare_zero_trust_tunnel_cloudflared_config":          config.IdentifierFromProvider,
	"cloudflare_zero_trust_tunnel_cloudflared_route":           config.IdentifierFromProvider,
	"cloudflare_zero_trust_tunnel_cloudflared_virtual_network": config.IdentifierFromProvider,
	"cloudflare_zero_trust_tunnel_warp_connector":              config.IdentifierFromProvider,
	"cloudflare_zone":                config.IdentifierFromProvider,
	"cloudflare_zone_cache_reserve":  config.IdentifierFromProvider,
	"cloudflare_zone_cache_variants": config.IdentifierFromProvider,
	"cloudflare_zone_dns_settings":   zoneIDAsExternalName,
	"cloudflare_zone_dnssec":         config.IdentifierFromProvider,
	"cloudflare_zone_hold":           config.IdentifierFromProvider,
	"cloudflare_zone_lockdown":       config.IdentifierFromProvider,
	"cloudflare_zone_setting":        config.IdentifierFromProvider,
	"cloudflare_zone_subscription":   config.IdentifierFromProvider,
}

// ExternalNameConfigurations applies all external name configs listed in the
// table ExternalNameConfigs and sets the version of those resources to v1beta1
// assuming they will be tested.
func ExternalNameConfigurations() config.ResourceOption {
	return func(r *config.Resource) {
		if e, ok := ExternalNameConfigs[r.Name]; ok {
			r.ExternalName = e
		}
		if r.Name == originPullsResource {
			r.InitializerFns = append(r.InitializerFns, originPullsInitializer)
		}
	}
}

// ExternalNameConfigured returns the list of all resources whose external name
// is configured manually.
func ExternalNameConfigured() []string {
	l := make([]string, 0, len(ExternalNameConfigs))
	for name := range ExternalNameConfigs {
		// $ is added to match the exact string since the format is regex.
		l = append(l, name+"$")
	}
	return l
}
