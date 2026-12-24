package fairplay

import "fmt"

const maximumCurrentSINFRightsBytes = 256

// ValidateCurrentSINFRights checks the bounded geometry of current rights data.
func ValidateCurrentSINFRights(rights []byte) error {
	if len(rights) < 80 || len(rights) > maximumCurrentSINFRightsBytes || len(rights)%8 != 0 {
		return fmt.Errorf("current SINF rights have invalid geometry: %d bytes", len(rights))
	}
	return nil
}
