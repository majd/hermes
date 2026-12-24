package recovery

const classWorkspaceModulus = uint32(0x7fff)

// classWorkspacePolynomialWord folds a 3x3 product matrix into one semantic
// base-256 polynomial product. Limbs are semantic residues in row-major order.
func classWorkspacePolynomialWord(limbs [9]uint16) uint32 {
	diagonal0 := uint32(limbs[0]) + uint32(limbs[8])
	diagonal1 := uint32(limbs[1]) + uint32(limbs[3])
	diagonal2 := uint32(limbs[2]) + uint32(limbs[4]) + uint32(limbs[6])
	diagonal3 := uint32(limbs[5]) + uint32(limbs[7])
	return diagonal0 + diagonal1<<8 + diagonal2<<16 + diagonal3<<24
}

func classWorkspaceGaloisMultiply(left, right byte) (result byte) {
	for range 8 {
		if right&1 != 0 {
			result ^= left
		}
		high := left & 0x80
		left <<= 1
		if high != 0 {
			left ^= 0x1b
		}
		right >>= 1
	}
	return result
}

// classWorkspacePowerFactor reduces the squared norm of three semantic
// residues, then applies the fixed exponent used by the class workspace. The
// native 65,536-entry protected decoder is exactly this x^45 operation modulo
// 32767 on its accepted representation.
func classWorkspacePowerFactor(components [3]uint16) uint16 {
	var norm uint64
	for _, component := range components {
		value := uint64(component)
		norm += value * value
	}
	norm %= uint64(classWorkspaceModulus)
	square := norm * norm % uint64(classWorkspaceModulus)
	fourth := square * square % uint64(classWorkspaceModulus)
	eighth := fourth * fourth % uint64(classWorkspaceModulus)
	sixteenth := eighth * eighth % uint64(classWorkspaceModulus)
	thirtySecond := sixteenth * sixteenth % uint64(classWorkspaceModulus)
	return uint16(thirtySecond * eighth % uint64(classWorkspaceModulus) * fourth % uint64(classWorkspaceModulus) * norm % uint64(classWorkspaceModulus))
}

func classWorkspaceModularPower(base, exponent uint16) uint16 {
	return classWorkspaceModularPower32(base, uint32(exponent))
}

func classWorkspaceModularPower32(base uint16, exponent uint32) uint16 {
	value := uint64(base)
	result := uint64(1)
	for exponent != 0 {
		if exponent&1 != 0 {
			result = result * value % uint64(classWorkspaceModulus)
		}
		value = value * value % uint64(classWorkspaceModulus)
		exponent >>= 1
	}
	return uint16(result)
}
