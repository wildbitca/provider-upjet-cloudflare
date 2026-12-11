package connectivity

import ujconfig "github.com/crossplane/upjet/v2/pkg/config"

// Configure adds Connectivity reference configurators.
func Configure(p *ujconfig.Provider) {
	p.AddResourceConfigurator("cloudflare_connectivity_directory_service", func(r *ujconfig.Resource) {
		r.References["host.network.tunnel_id"] = ujconfig.Reference{TerraformName: "cloudflare_zero_trust_tunnel_cloudflared"}
		r.References["host.resolver_network.tunnel_id"] = ujconfig.Reference{TerraformName: "cloudflare_zero_trust_tunnel_cloudflared"}
	})
}
