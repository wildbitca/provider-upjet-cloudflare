package workers

import ujconfig "github.com/crossplane/upjet/v2/pkg/config"

// Configure adds Workers reference configurators.
func Configure(p *ujconfig.Provider) {
	p.AddResourceConfigurator("cloudflare_workers_script", func(r *ujconfig.Resource) {
		r.References["bindings.service_id"] = ujconfig.Reference{TerraformName: "cloudflare_connectivity_directory_service"}
		r.References["bindings.service"] = ujconfig.Reference{TerraformName: "cloudflare_workers_script"}
	})
}
