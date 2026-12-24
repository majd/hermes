package recovery

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
)

const typedEnrollmentModelBytes = 8 + 4 + 4 + 32 + 4 + 4 + 16 + 16 + 16*256

// typedEnrollmentAlgorithmIdentity is the SHA-256 of
// "unfairplay/typed-current-enrollment/v1". It identifies the portable
// algorithm carried by the model, not any Apple executable or OS build.
var typedEnrollmentAlgorithmIdentity = [32]byte{
	0xa3, 0xaa, 0x88, 0x17, 0x49, 0x84, 0x86, 0x36,
	0xd8, 0x8a, 0x8b, 0x0e, 0xc0, 0x2a, 0xdb, 0x35,
	0xb7, 0x71, 0x01, 0xd0, 0xa0, 0x01, 0xde, 0xa6,
	0xa0, 0x67, 0x16, 0x96, 0xd8, 0x59, 0x54, 0x02,
}

func enrollmentSINFSelector(blob []byte) (uint32, uint32, error) {
	parsed, err := parseRecoverySINF(blob)
	if err != nil {
		return 0, 0, err
	}
	return parsed.selector.User, parsed.selector.Key, nil
}

func currentEnrollmentPackWithContextEvidence(ctx context.Context, files map[string][]byte, registries []decodedSIDBRegistryCandidate, hardware []byte, progress func(Progress)) ([]byte, selectedRouteEvidence, error) {
	var sinf []byte
	for suffix, data := range files {
		if strings.HasSuffix(suffix, ".sinf") {
			if sinf != nil {
				return nil, selectedRouteEvidence{}, fmt.Errorf("enrollment model requires exactly one installed SINF")
			}
			sinf = data
		}
	}
	if sinf == nil {
		return nil, selectedRouteEvidence{}, fmt.Errorf("enrollment model requires one installed SINF mapping")
	}
	user, keyID, err := enrollmentSINFSelector(sinf)
	if err != nil {
		return nil, selectedRouteEvidence{}, err
	}
	selected, err := selectAuthenticatedEnrollmentClassPrecursorWithContext(ctx, sinf, registries, hardware, user, keyID, progress)
	if err != nil {
		return nil, selectedRouteEvidence{}, err
	}
	pack, err := enrollmentPackForPrecursor(typedEnrollmentAlgorithmIdentity, user, keyID, selected.Precursor)
	clear(selected.Precursor[:])
	if err != nil {
		return nil, selectedRouteEvidence{}, err
	}
	evidence := selected.routeEvidence
	evidence.SINFSelector = fmt.Sprintf("%08x:%08x", user, keyID)
	return pack, evidence, nil
}

func enrollmentPackForPrecursor(algorithmIdentity [32]byte, user, keyID uint32, precursor [16]byte) ([]byte, error) {
	pack := make([]byte, 0, typedEnrollmentModelBytes)
	pack = append(pack, []byte("FPSENR2\x00")...)
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], 2)
	pack = append(pack, word[:]...)
	binary.LittleEndian.PutUint32(word[:], typedEnrollmentModelBytes)
	pack = append(pack, word[:]...)
	pack = append(pack, algorithmIdentity[:]...)
	binary.LittleEndian.PutUint32(word[:], user)
	pack = append(pack, word[:]...)
	binary.LittleEndian.PutUint32(word[:], keyID)
	pack = append(pack, word[:]...)
	modelKey := currentSINFModelKeyFromPrecursor(precursor)
	pack = append(pack, modelKey[:]...)
	pack = append(pack, make([]byte, 16)...)
	for range 16 {
		for value := range 256 {
			pack = append(pack, byte(value))
		}
	}
	clear(modelKey[:])
	if len(pack) != typedEnrollmentModelBytes {
		clear(pack)
		return nil, fmt.Errorf("typed enrollment model has invalid size %d", len(pack))
	}
	return pack, nil
}
