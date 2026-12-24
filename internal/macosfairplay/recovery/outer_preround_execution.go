package recovery

import "math/bits"

type outerPreRoundContext struct {
	table *[outerTableWords]uint32
	base  uint32
	state *outerTableRoundState
}

type outerPreRoundOpeningValues struct {
	c8, c9, c10, c11, c12 uint32
}

type outerPreRoundMiddleValues struct {
	c16, c18, c20, c21, c22, c26, c28 uint32
}

func (c outerPreRoundContext) tap(offset uint32) uint32 {
	return c.table[(c.base+offset)%outerTableWords]
}

func (c outerPreRoundContext) hardware(offset int) uint32 {
	index := (int(c.state.HardwareIndex) + offset) % len(c.state.Hardware)
	return uint32(c.state.Hardware[index])
}

func (c outerPreRoundContext) codec(offset int) uint32 {
	return uint32(c.state.Codec[offset])
}

func outerPreRoundPivotMix(a, b, pivot, mask uint32) uint32 {
	return (a &^ outerPreRoundTapMask) ^ (b & outerPreRoundTapMask) ^ (pivot & (a ^ b ^ mask))
}

func outerPreRoundPairMix(a, b, third, mask uint32) uint32 {
	return ((a ^ outerPreRoundTapMask) &^ (b ^ outerPreRoundTapMask)) ^ (third & mask)
}

// applyOuterPreRound performs the live state writes in program order.
// Five overwritten writes are omitted because no later read observes them.
func applyOuterPreRound(table *[outerTableWords]uint32, base uint32, state *outerTableRoundState) bool {
	if table == nil || state == nil || base >= outerTableWords || state.HardwareIndex >= uint8(len(state.Hardware)) {
		return false
	}
	context := outerPreRoundContext{table: table, base: base, state: state}
	opening := calculateOuterPreRoundOpening(context)
	middle := calculateOuterPreRoundMiddle(context, opening)
	state.Words = calculateOuterPreRoundClosing(context, middle)
	return true
}

func calculateOuterPreRoundOpening(context outerPreRoundContext) outerPreRoundOpeningValues {
	tap, h, c := context.tap, context.hardware, context.codec
	w0, w1, w2, w3, w4 := context.state.Words[0], context.state.Words[1], context.state.Words[2], context.state.Words[3], context.state.Words[4]
	inputs1 := [...]uint32{w1, w2, w3, w4, tap(20), tap(22), tap(62), tap(63), tap(104), tap(105), tap(146), tap(147)}
	c1 := outerFrontPolynomial(inputs1[:], outerPreRoundStep1Terms[:])
	inputs3 := [...]uint32{w0, tap(19), tap(61), tap(103), tap(144)}
	c3 := outerFrontPolynomial(inputs3[:], outerPreRoundStep3Terms[:])
	inputs5 := [...]uint32{w4, tap(18), tap(22), tap(60), tap(63), tap(105), tap(143), tap(147)}
	c5 := outerFrontPolynomial(inputs5[:], outerPreRoundStep5Terms[:])
	c6 := 0x80f13aff ^ w1 ^ tap(17) ^ tap(100) ^ tap(142)
	c7 := 0x16812fc0 ^ w2 ^ 0x525c4637 ^ outerPreRoundPivotMix(tap(141), tap(57), tap(99), 0x28001aef)
	c8 := 0x7d32827c ^ c1 ^ tap(14) ^ tap(56) ^ tap(98)
	c9 := c3 ^ h(2)<<7 ^ c(14)<<8 ^ h(3)<<14 ^ c(12)<<16 ^ bits.RotateLeft32(h(4), -7) ^ c(10)<<21
	c10 := c5 ^ h(3)<<6 ^ c(6)<<3 ^ h(4)<<11 ^ c(4)<<17 ^ h(5)<<24 ^ bits.RotateLeft32(c(15), -2)
	c11 := c6 ^ h(4)<<1 ^ c(11)<<9 ^ h(5)<<9 ^ c(9)<<19 ^ bits.RotateLeft32(h(0), -3) ^ bits.RotateLeft32(c(7), -1)
	c12 := c7 ^ h(5)<<4 ^ c(16)<<11 ^ h(0)<<12 ^ c(14)<<20 ^ h(1)<<20 ^ bits.RotateLeft32(c(12), -6)
	return outerPreRoundOpeningValues{c8: c8, c9: c9, c10: c10, c11: c11, c12: c12}
}

func calculateOuterPreRoundMiddle(context outerPreRoundContext, opening outerPreRoundOpeningValues) outerPreRoundMiddleValues {
	tap := context.tap
	c8, c9, c10, c11, c12 := opening.c8, opening.c9, opening.c10, opening.c11, opening.c12
	inputs13 := [...]uint32{bits.RotateLeft32(c10, -2), c8, bits.RotateLeft32(c8, 2), bits.RotateLeft32(c9, 3), bits.RotateLeft32(c9, -15)}
	c13 := outerFrontPolynomial(inputs13[:], outerPreRoundStep13Terms[:])
	c14 := 0x8865aa8f ^ c10
	inputs16 := [...]uint32{c10, c11, c12, c9, tap(12), tap(13), tap(53), tap(55), tap(95), tap(137), tap(138)}
	c16 := outerFrontPolynomial(inputs16[:], outerPreRoundStep16Terms[:])
	c17 := c9 ^ 0xdd3114c4 ^ outerPreRoundPairMix(tap(13), tap(55), tap(138), 0xfd7fb7cf)
	inputs18 := [...]uint32{c14, tap(10), tap(52), tap(94), tap(136)}
	c18 := outerFrontPolynomial(inputs18[:], outerPreRoundStep18Terms[:])
	inputs20 := [...]uint32{c10, c11, c12, c14, c17, c9, tap(9), tap(12), tap(13), tap(51), tap(53), tap(55), tap(93), tap(95), tap(137), tap(138)}
	c20 := outerFrontPolynomial(inputs20[:], outerPreRoundStep20Terms[:])
	inputs21 := [...]uint32{c13, tap(8), tap(50), tap(91), tap(133)}
	c21 := outerFrontPolynomial(inputs21[:], outerPreRoundStep21Terms[:])
	inputs22 := [...]uint32{c17, tap(7), tap(48), tap(90), tap(132)}
	c22 := outerFrontPolynomial(inputs22[:], outerPreRoundStep22Terms[:])
	c26 := 0xfbd326d7 ^ c21 ^ tap(2) ^ tap(85) ^ tap(127)
	inputs28 := [...]uint32{c18, c20, c21, c22, tap(3), tap(4), tap(42), tap(45), tap(46), tap(84), tap(88), tap(126), tap(128)}
	c28 := outerFrontPolynomial(inputs28[:], outerPreRoundStep28Terms[:])
	return outerPreRoundMiddleValues{c16: c16, c18: c18, c20: c20, c21: c21, c22: c22, c26: c26, c28: c28}
}

func calculateOuterPreRoundClosing(context outerPreRoundContext, middle outerPreRoundMiddleValues) [5]uint32 {
	tap := context.tap
	c30 := middle.c18 ^ 0xd8010444 ^ outerPreRoundPairMix(tap(46), tap(88), tap(4), 0x2ff6ffcb) ^
		outerPreRoundPairMix(tap(165), tap(40), tap(123), 0xf7fffb9f)
	c31 := middle.c20 ^ 0xa6499ec5 ^ tap(164) ^ tap(80) ^ tap(122) ^
		outerPreRoundPivotMix(tap(45), tap(128), tap(3), 0xb4757417)
	inputs32 := [...]uint32{middle.c26, tap(162), tap(37), tap(79), tap(121)}
	c32 := outerFrontPolynomial(inputs32[:], outerPreRoundStep32Terms[:])
	c33 := middle.c28 ^ 0x51b15c84 ^ outerPreRoundPairMix(tap(36), tap(78), tap(161), 0x73b9dfae)
	c34 := middle.c16 ^ 0x21440c1c ^ outerPreRoundPivotMix(tap(131), tap(47), tap(89), 0x20741d9d) ^
		outerPreRoundPairMix(tap(41), tap(83), tap(166), 0xed4af7e9) ^
		outerPreRoundPivotMix(tap(35), tap(118), tap(160), 0x6c24fc61)
	inputs35 := [...]uint32{c30, tap(33), tap(75), tap(117), tap(159)}
	c35 := outerFrontPolynomial(inputs35[:], outerPreRoundStep35Terms[:])
	inputs36 := [...]uint32{c31, tap(32), tap(74), tap(116), tap(157)}
	c36 := outerFrontPolynomial(inputs36[:], outerPreRoundStep36Terms[:])
	c37 := c32 ^ 0x7ae11e0b ^ outerPreRoundPivotMix(tap(73), tap(156), tap(31), 0x45ce9fb5)
	inputs38 := [...]uint32{c33, tap(30), tap(71), tap(113), tap(155)}
	c38 := outerFrontPolynomial(inputs38[:], outerPreRoundStep38Terms[:])
	return [5]uint32{c38, c35, c34, c37, c36}
}
