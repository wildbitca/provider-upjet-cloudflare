package config

import (
	"encoding/json"

	"github.com/crossplane/crossplane-runtime/v2/pkg/fieldpath"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

// fixExamples corrects generated examples that the upstream documentation
// gets wrong for Crossplane users.
func fixExamples(p *ujconfig.Provider) {
	// Terraform provider 5.30.0: agents needs an account feature and is never
	// returned by the API, so setting it plans an update on every run.
	editExamples(p, "cloudflare_worker", func(m map[string]any) {
		dropAgents(m)
		if previews, ok := m["previews_base_config"].(map[string]any); ok {
			dropAgents(previews)
		}
	})
	editExamples(p, "cloudflare_workers_script", dropAgents)
	// Terraform provider 5.30.0 ignores these device profile fields.
	for _, profile := range []string{"cloudflare_zero_trust_device_custom_profile", "cloudflare_zero_trust_device_default_profile"} {
		editExamples(p, profile, func(m map[string]any) {
			for _, k := range []string{"always_exclude", "always_include", "speed_test_settings"} {
				delete(m, k)
			}
		})
	}
	// regions is a map, so the example converter cannot camel-case the keys
	// under each region; the CRD field is tlsDecrypt.
	editExamples(p, "cloudflare_zero_trust_gateway_settings", func(m map[string]any) {
		settings, _ := m["settings"].(map[string]any)
		regions, _ := settings["regions"].(map[string]any)
		for _, r := range regions {
			region, ok := r.(map[string]any)
			if !ok {
				continue
			}
			if v, ok := region["tls_decrypt"]; ok {
				region["tlsDecrypt"] = v
				delete(region, "tls_decrypt")
			}
		}
	})
}

func dropAgents(m map[string]any) {
	if o, ok := m["observability"].(map[string]any); ok {
		delete(o, "agents")
	}
}

func editExamples(p *ujconfig.Provider, resource string, edit func(map[string]any)) {
	p.AddResourceConfigurator(resource, func(r *ujconfig.Resource) {
		if r.MetaResource == nil {
			return
		}
		for i, e := range r.MetaResource.Examples {
			var m map[string]any
			if err := json.Unmarshal([]byte(e.Manifest), &m); err != nil {
				panic(err)
			}
			edit(m)
			b, err := json.Marshal(m)
			if err != nil {
				panic(err)
			}
			// The example generator reads Paved, which was built from Manifest
			// when the metadata was loaded. Replace it: unmarshalling into it
			// would keep deleted top-level keys.
			r.MetaResource.Examples[i].Manifest = string(b)
			r.MetaResource.Examples[i].Paved = *fieldpath.Pave(m)
		}
	})
}
