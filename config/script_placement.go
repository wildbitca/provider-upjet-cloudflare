package config

import ujconfig "github.com/crossplane/upjet/v2/pkg/config"

// configureScriptPlacement keeps a removed placement out of the spec and
// corrects the descriptions pulled from same-named fields in the upstream docs.
func configureScriptPlacement(p *ujconfig.Provider) {
	p.AddResourceConfigurator("cloudflare_workers_script", func(r *ujconfig.Resource) {
		r.LateInitializer.IgnoredFields = append(r.LateInitializer.IgnoredFields, "placement")
		if r.MetaResource == nil {
			return
		}
		for field, description := range map[string]string{
			"placement.mode":            `(String) Use "smart" for Smart Placement or "targeted" with a single target.`,
			"placement.target.region":   `(String) Cloud region in provider:region format, such as "aws:us-east-1".`,
			"placement.target.hostname": `(String) HTTP hostname for targeted placement.`,
			"placement.target.host":     `(String) TCP host:port for targeted placement.`,
			"placement.region":          `(String) Use placement.target[].region with mode "targeted".`,
		} {
			r.MetaResource.ArgumentDocs[field] = description
		}
	})
}
