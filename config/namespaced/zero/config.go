package zero

import (
	"encoding/json"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

// Configure adds Zero Trust resource configurators.
func Configure(p *ujconfig.Provider) {
	// The API returns a computed secret version even when no rotation was requested.
	// Configuring it requires a previous-secret expiry, so it must not be late-initialized.
	p.AddResourceConfigurator("cloudflare_zero_trust_access_service_token", func(r *ujconfig.Resource) {
		r.LateInitializer.IgnoredFields = append(r.LateInitializer.IgnoredFields, "client_secret_version")
		r.Sensitive.AdditionalConnectionDetailsFn = serviceTokenConnectionDetails
	})

	// CF GET for self-hosted apps always returns both destinations and
	// self_hosted_domains (they mirror each other). Late-init must ignore both
	// so upjet doesn't write them into spec alongside whichever field the user
	// chose, which would cause TF ConflictsWith on every refresh.
	// The user picks exactly one of the two fields in their spec; the other
	// must be absent so TF only sees a single field in main.tf.json.
	p.AddResourceConfigurator("cloudflare_zero_trust_access_application", func(r *ujconfig.Resource) {
		r.References["policies.include.service_token.token_id"] = ujconfig.Reference{
			TerraformName: "cloudflare_zero_trust_access_service_token",
		}
		r.LateInitializer = ujconfig.LateInitializer{
			IgnoredFields: []string{"destinations", "self_hosted_domains"},
		}
	})

	// CF GET for any IdP type includes scim_config in the response, but
	// the TF schema disallows scim_config for type=onetimepin. Late-init
	// would write scim_config to spec, causing ConflictsWith on next reconcile.
	p.AddResourceConfigurator("cloudflare_zero_trust_access_identity_provider", func(r *ujconfig.Resource) {
		r.LateInitializer = ujconfig.LateInitializer{
			IgnoredFields: []string{"scim_config"},
		}
	})

	// settings.regions is a map of objects. The generated late initializer
	// copies it because Upjet's generic late initializer cannot.
	p.AddResourceConfigurator("cloudflare_zero_trust_gateway_settings", func(r *ujconfig.Resource) {
		r.LateInitializer.IgnoredFields = append(r.LateInitializer.IgnoredFields, "settings.regions")
	})

	p.AddResourceConfigurator("cloudflare_zero_trust_tunnel_cloudflared", func(r *ujconfig.Resource) {
		r.Sensitive.AdditionalConnectionDetailsFn = tunnelConnectionDetails
	})
}

func serviceTokenConnectionDetails(attrs map[string]any) (map[string][]byte, error) {
	details := map[string][]byte{}
	for _, key := range []string{"client_id", "client_secret"} {
		if value, ok := attrs[key].(string); ok && value != "" {
			details[key] = []byte(value)
		}
	}
	return details, nil
}

func tunnelConnectionDetails(attrs map[string]any) (map[string][]byte, error) {
	accountTag, _ := attrs["account_id"].(string)
	tunnelID, _ := attrs["id"].(string)
	tunnelSecret, _ := attrs["tunnel_secret"].(string)
	if accountTag == "" || tunnelID == "" || tunnelSecret == "" {
		return nil, nil
	}
	credentials, err := json.Marshal(map[string]string{
		"AccountTag":   accountTag,
		"TunnelID":     tunnelID,
		"TunnelSecret": tunnelSecret,
	})
	if err != nil {
		return nil, err
	}
	return map[string][]byte{"credentials.json": credentials, "tunnel_id": []byte(tunnelID)}, nil
}
