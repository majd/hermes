package fairplay

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

type KeyMaterial struct {
	LogicalKey [16]byte
	Evidence   map[string]any
}

func digest(blob []byte) string {
	value := sha256.Sum256(blob)
	return hex.EncodeToString(value[:])
}

func resolveLogicalKeyWithModel(sinf, pack []byte) (KeyMaterial, error) {
	model, err := parseCurrentSINFModel(pack)
	if err != nil {
		return KeyMaterial{}, err
	}
	defer model.clear()
	modelSHA256 := digest(pack)
	modelName := "external-current-sinf-" + modelSHA256[:16]
	supportedSelector := ""
	if model.hasSelector {
		supportedSelector = model.selector.Identifier()
	}
	return resolveLogicalKey(sinf, model, modelName, modelSHA256, "runtime-macos-enrollment", supportedSelector)
}

func resolveLogicalKeyWithModels(sinf []byte, packs [][]byte) (KeyMaterial, error) {
	selector, err := ParseSINFSelector(sinf)
	if err != nil {
		return KeyMaterial{}, err
	}
	var selected KeyMaterial
	matches := 0
	for index, pack := range packs {
		model, parseErr := parseCurrentSINFModel(pack)
		if parseErr != nil {
			return KeyMaterial{}, fmt.Errorf("parse runtime FairPlay model %d: %w", index, parseErr)
		}
		modelSelector, hasSelector := model.selector, model.hasSelector
		model.clear()
		if !hasSelector || modelSelector != selector {
			continue
		}
		candidate, resolveErr := resolveLogicalKeyWithModel(sinf, pack)
		if errors.Is(resolveErr, errCurrentSINFProfileMismatch) {
			continue
		}
		if resolveErr != nil {
			clear(selected.LogicalKey[:])
			return KeyMaterial{}, resolveErr
		}
		matches++
		if matches > 1 {
			clear(selected.LogicalKey[:])
			clear(candidate.LogicalKey[:])
			return KeyMaterial{}, fmt.Errorf("multiple runtime models decode SINF selector %s", selector.Identifier())
		}
		selected = candidate
	}
	if matches != 1 {
		return KeyMaterial{}, fmt.Errorf("no runtime model decodes SINF selector %s", selector.Identifier())
	}
	return selected, nil
}

func resolveLogicalKey(sinf []byte, model currentSINFModel, modelName, modelSHA256, stateOrigin, supportedSelector string) (KeyMaterial, error) {
	var result KeyMaterial
	fields, err := parseSINFFields(sinf)
	if err != nil {
		return result, err
	}
	selector, err := sinfSelector(sinf, fields)
	if err != nil {
		return result, err
	}
	private, err := sinfPrivatePayload(sinf, fields)
	if err != nil {
		return result, err
	}
	profile := fmt.Sprintf(
		"%s (sinf_sha256=%s priv_bytes=%d priv_sha256=%s)",
		selector.Identifier(), digest(sinf), len(private), digest(private),
	)
	if supportedSelector != "" && selector.Identifier() != supportedSelector {
		return result, fmt.Errorf(
			"enrollment model is bound to selector %s, but IPA has %s",
			supportedSelector, profile,
		)
	}
	innerKey, err := currentSINFPrivateKey(model, sinf, fields)
	if err != nil {
		if errors.Is(err, errCurrentSINFProfileMismatch) {
			return result, fmt.Errorf("enrollment model cannot decode SINF %s; recover a model from the account that acquired this IPA: %w", profile, err)
		}
		return result, fmt.Errorf("decode SINF %s with enrollment model: %w", profile, err)
	}
	defer clear(innerKey[:])
	logical := logicalFromInnerKey(innerKey)
	result.LogicalKey = logical
	result.Evidence = logicalKeyEvidence(model, selector, logical, modelName, modelSHA256, stateOrigin)
	return result, nil
}

func logicalKeyEvidence(model currentSINFModel, selector SINFSelector, logical [16]byte, modelName, modelSHA256, stateOrigin string) map[string]any {
	providerKind := "current-sinf-whitebox-direct-v1"
	if model.version == 3 {
		providerKind = "current-sinf-whitebox-direct-v3"
	}
	return map[string]any{
		"provider_kind":          providerKind,
		"provider_status":        0,
		"selector_status":        0,
		"status_patched":         false,
		"device_state_imported":  false,
		"state_origin":           stateOrigin,
		"hardware_backend":       "none",
		"runtime_hardware_calls": 0,
		"request_selector":       selector.Identifier(),
		"model_name":             modelName,
		"model_sha256":           modelSHA256,
		"model_version":          model.version,
		"model_identity_sha256":  hex.EncodeToString(model.modelIdentity[:]),
		"logical_key_sha256":     digest(logical[:]),
	}
}
