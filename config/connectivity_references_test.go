package config

import (
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

func TestDirectoryServiceTunnelReferences(t *testing.T) {
	for _, scope := range []struct {
		name     string
		provider func() *ujconfig.Provider
	}{
		{name: "cluster", provider: GetProvider},
		{name: "namespaced", provider: GetProviderNamespaced},
	} {
		t.Run(scope.name, func(t *testing.T) {
			service := scope.provider().Resources["cloudflare_connectivity_directory_service"]
			for _, path := range []string{"host.network.tunnel_id", "host.resolver_network.tunnel_id"} {
				if got := service.References[path].TerraformName; got != "cloudflare_zero_trust_tunnel_cloudflared" {
					t.Errorf("%s reference targets %q", path, got)
				}
			}
		})
	}
}
