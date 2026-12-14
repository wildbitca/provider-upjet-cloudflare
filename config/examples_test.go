package config

import (
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

// The example generator reads each example's Paved; the corrections must
// reach it in both scopes.
func TestExampleCorrectionsReachGenerator(t *testing.T) {
	for scope, provider := range map[string]*ujconfig.Provider{"cluster": GetProvider(), "namespaced": GetProviderNamespaced()} {
		example := func(resource string) map[string]any {
			r, ok := provider.Resources[resource]
			if !ok || r.MetaResource == nil || len(r.MetaResource.Examples) == 0 {
				t.Fatalf("%s: no example for %s", scope, resource)
			}
			return r.MetaResource.Examples[0].Paved.UnstructuredContent()
		}
		for _, resource := range []string{"cloudflare_worker", "cloudflare_workers_script"} {
			if o, _ := example(resource)["observability"].(map[string]any); o["agents"] != nil {
				t.Errorf("%s %s example still sets observability.agents", scope, resource)
			}
		}
		if p, _ := example("cloudflare_worker")["previews_base_config"].(map[string]any); p != nil {
			if o, _ := p["observability"].(map[string]any); o["agents"] != nil {
				t.Errorf("%s cloudflare_worker example still sets previews_base_config.observability.agents", scope)
			}
		}
		for _, resource := range []string{"cloudflare_zero_trust_device_custom_profile", "cloudflare_zero_trust_device_default_profile"} {
			m := example(resource)
			for _, k := range []string{"always_exclude", "always_include", "speed_test_settings"} {
				if _, ok := m[k]; ok {
					t.Errorf("%s %s example still sets %s", scope, resource, k)
				}
			}
		}
		settings, _ := example("cloudflare_zero_trust_gateway_settings")["settings"].(map[string]any)
		regions, _ := settings["regions"].(map[string]any)
		for name, r := range regions {
			region, _ := r.(map[string]any)
			if _, ok := region["tls_decrypt"]; ok {
				t.Errorf("%s gateway settings example region %s still uses tls_decrypt", scope, name)
			}
		}
	}
}
