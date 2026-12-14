package config

import (
	// Note(turkenh): we are importing this to embed provider schema document
	_ "embed"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"

	"github.com/wildbitca/provider-upjet-cloudflare/hack"

	accountCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/account"
	addressCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/address"
	connectivityCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/connectivity"
	dnsCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/dns"
	secretsstoreCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/secretsstore"
	streamCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/stream"
	workersCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/workers"
	zeroCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/zero"
	zoneCluster "github.com/wildbitca/provider-upjet-cloudflare/config/cluster/zone"
	accountNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/account"
	addressNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/address"
	connectivityNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/connectivity"
	dnsNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/dns"
	secretsstoreNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/secretsstore"
	streamNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/stream"
	workersNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/workers"
	zeroNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/zero"
	zoneNamespaced "github.com/wildbitca/provider-upjet-cloudflare/config/namespaced/zone"
)

const (
	resourcePrefix = "upjet-cloudflare"
	modulePath     = "github.com/wildbitca/provider-upjet-cloudflare"
)

//go:embed schema.json
var providerSchema string

//go:embed provider-metadata.yaml
var providerMetadata string

// GetProvider returns provider configuration
func GetProvider() *ujconfig.Provider {
	pc := ujconfig.NewProvider([]byte(providerSchema), resourcePrefix, modulePath, []byte(providerMetadata),
		ujconfig.WithRootGroup("upjet-cloudflare.upbound.io"),
		ujconfig.WithIncludeList(ExternalNameConfigured()),
		ujconfig.WithFeaturesPackage("internal/features"),
		ujconfig.WithMainTemplate(hack.MainTemplate),
		ujconfig.WithTerraformedTemplate(hack.TerraformedTemplate),
		ujconfig.WithDefaultResourceOptions(
			ExternalNameConfigurations(),
		))

	for _, configure := range []func(provider *ujconfig.Provider){
		addressCluster.Configure,
		zoneCluster.Configure,
		dnsCluster.Configure,
		accountCluster.Configure,
		zeroCluster.Configure,
		secretsstoreCluster.Configure,
		streamCluster.Configure,
		connectivityCluster.Configure,
		workersCluster.Configure,
	} {
		configure(pc)
	}

	fixExamples(pc)
	configureScriptPlacement(pc)
	pc.ConfigureResources()
	return pc
}

// GetProviderNamespaced returns the namespaced provider configuration
func GetProviderNamespaced() *ujconfig.Provider {
	pc := ujconfig.NewProvider([]byte(providerSchema), resourcePrefix, modulePath, []byte(providerMetadata),
		ujconfig.WithRootGroup("upjet-cloudflare.m.upbound.io"),
		ujconfig.WithIncludeList(ExternalNameConfigured()),
		ujconfig.WithFeaturesPackage("internal/features"),
		ujconfig.WithMainTemplate(hack.MainTemplate),
		ujconfig.WithTerraformedTemplate(hack.TerraformedTemplate),
		ujconfig.WithDefaultResourceOptions(
			ExternalNameConfigurations(),
		),
		ujconfig.WithExampleManifestConfiguration(ujconfig.ExampleManifestConfiguration{
			ManagedResourceNamespace: "crossplane-system",
		}))

	for _, configure := range []func(provider *ujconfig.Provider){
		addressNamespaced.Configure,
		zoneNamespaced.Configure,
		dnsNamespaced.Configure,
		accountNamespaced.Configure,
		zeroNamespaced.Configure,
		secretsstoreNamespaced.Configure,
		streamNamespaced.Configure,
		connectivityNamespaced.Configure,
		workersNamespaced.Configure,
	} {
		configure(pc)
	}

	fixExamples(pc)
	configureScriptPlacement(pc)
	pc.ConfigureResources()
	return pc
}
