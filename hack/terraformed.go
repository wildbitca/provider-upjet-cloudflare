package hack

import (
	"strings"

	"github.com/crossplane/upjet/v2/pkg/pipeline/templates"
)

// TerraformedTemplate adds resource-specific Terraform behavior.
var TerraformedTemplate = workerPlacementTerraformedTemplate(gatewaySettingsTerraformedTemplate)

// gatewaySettingsTerraformedTemplate preserves the observed region map when a Gateway
// settings manifest leaves regions unset. Upjet's generic late initializer
// cannot copy a map of structs.
var gatewaySettingsTerraformedTemplate = replaceTerraformedTemplate(
	templates.TerraformedTemplate,
	"    return li.LateInitialize(&tr.Spec.ForProvider, params)",
	`{{ if eq .Terraform.ResourceType "cloudflare_zero_trust_gateway_settings" }}    changed, err := li.LateInitialize(&tr.Spec.ForProvider, params)
    if err != nil || params.Settings == nil || len(params.Settings.Regions) == 0 {
        return changed, err
    }
    if tr.Spec.ForProvider.Settings == nil {
        tr.Spec.ForProvider.Settings = &TrustGatewaySettingsSettingsParameters{}
    }
    if tr.Spec.ForProvider.Settings.Regions != nil {
        return changed, nil
    }
    tr.Spec.ForProvider.Settings.Regions = make(map[string]RegionsParameters, len(params.Settings.Regions))
    for region, setting := range params.Settings.Regions {
        tr.Spec.ForProvider.Settings.Regions[region] = *setting.DeepCopy()
    }
    return true, nil
{{ else }}    return li.LateInitialize(&tr.Spec.ForProvider, params){{ end }}`,
)

func workerPlacementTerraformedTemplate(source string) string {
	const anchor = `    return base, json.TFParser.Unmarshal(p, &base)
}

// SetParameters`
	return replaceTerraformedTemplate(source, anchor, `{{ if eq .Terraform.ResourceType "cloudflare_workers_script" }}    if err := json.TFParser.Unmarshal(p, &base); err != nil {
        return nil, err
    }
    if tr.GetDeletionTimestamp() == nil {
        // Terraform keeps an omitted placement. Send an empty object only
        // while Cloudflare still reports a mode, which clears it on upload.
        if placement, ok := base["placement"].(map[string]any); ok && len(placement) == 0 {
            delete(base, "placement")
        }
        observed := tr.Status.AtProvider.Placement
        if _, declared := base["placement"]; !declared && observed != nil && observed.Mode != nil && *observed.Mode != "" {
            base["placement"] = map[string]any{}
        }
    }
    return base, nil
{{ else }}    return base, json.TFParser.Unmarshal(p, &base)
{{ end }}}

// SetParameters`)
}

func replaceTerraformedTemplate(source, anchor, replacement string) string {
	if strings.Count(source, anchor) != 1 {
		panic("Upjet terraformed template changed around " + anchor)
	}
	return strings.Replace(source, anchor, replacement, 1)
}
