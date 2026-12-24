package fairplay

import (
	"archive/zip"
	"fmt"
)

type ipaLicense struct {
	material KeyMaterial
	mask     [16]byte
	deriver  *pageKeyDeriver
}

type licenseReport struct {
	Member           string         `json:"member"`
	Provider         string         `json:"provider"`
	ModelBuild       string         `json:"model_build"`
	LogicalKeySHA256 string         `json:"logical_key_sha256"`
	Oracle           map[string]any `json:"oracle"`
}

// resolveIPALicenses resolves every executable's adjacent license before any
// decrypted output is staged. Models exist only in memory for this call.
func resolveIPALicenses(inventory ipaInventory, files map[string]*zip.File, models [][]byte) (map[string]*ipaLicense, []licenseReport, error) {
	if len(models) == 0 {
		return nil, nil, fmt.Errorf("FairPlay enrollment model is unavailable")
	}
	packs := make([][]byte, len(models))
	for index, model := range models {
		packs[index] = append([]byte(nil), model...)
	}
	defer func() {
		for _, pack := range packs {
			clear(pack)
		}
	}()
	resolve := func(sinf []byte) (KeyMaterial, error) { return resolveLogicalKeyWithModels(sinf, packs) }
	licenses := make(map[string]*ipaLicense)
	var reports []licenseReport
	complete := false
	defer func() {
		if complete {
			return
		}
		for _, license := range licenses {
			clear(license.material.LogicalKey[:])
			clear(license.mask[:])
		}
	}()
	for _, image := range inventory.images {
		if _, ok := licenses[image.sinfMember]; ok {
			continue
		}
		license, report, err := resolveIPALicense(image.sinfMember, files[image.sinfMember], inventory.sha256, resolve)
		if err != nil {
			return nil, nil, err
		}
		licenses[image.sinfMember], reports = license, append(reports, report)
	}
	complete = true
	return licenses, reports, nil
}

func resolveIPALicense(member string, file *zip.File, ipaHash string, resolve func([]byte) (KeyMaterial, error)) (*ipaLicense, licenseReport, error) {
	if file == nil {
		return nil, licenseReport{}, fmt.Errorf("missing inventoried SINF %q", member)
	}
	sinf, err := zipBytes(file)
	if err != nil {
		return nil, licenseReport{}, err
	}
	material, err := resolve(sinf)
	sinfHash := digest(sinf)
	clear(sinf)
	if err != nil {
		return nil, licenseReport{}, fmt.Errorf("SINF %q: %w", member, err)
	}
	if material.Evidence == nil {
		material.Evidence = make(map[string]any)
	}
	material.Evidence["request_ipa_sha256"], material.Evidence["request_sinf_sha256"] = ipaHash, sinfHash
	mask := appMaskFromLogicalKey(material.LogicalKey)
	license := &ipaLicense{material: material, mask: mask, deriver: newPageKeyDeriver(mask)}
	provider, _ := material.Evidence["provider_kind"].(string)
	model, _ := material.Evidence["model_name"].(string)
	if provider == "" {
		provider = "unknown"
	}
	if model == "" {
		model = "unknown"
	}
	report := licenseReport{Member: member, Provider: provider, ModelBuild: model, LogicalKeySHA256: digest(material.LogicalKey[:]), Oracle: material.Evidence}
	return license, report, nil
}
