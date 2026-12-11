package config

import (
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

func TestWorkerDirectoryServiceReference(t *testing.T) {
	for _, scope := range []struct {
		name     string
		provider func() *ujconfig.Provider
	}{
		{name: "cluster", provider: GetProvider},
		{name: "namespaced", provider: GetProviderNamespaced},
	} {
		t.Run(scope.name, func(t *testing.T) {
			script := scope.provider().Resources["cloudflare_workers_script"]
			if got := script.References["bindings.service_id"].TerraformName; got != "cloudflare_connectivity_directory_service" {
				t.Errorf("VPC service binding reference targets %q", got)
			}
		})
	}
}
