//go:build goexperiment.simd

package main

import "simd"

var (
	vecByteWidth int
	hasHWClMul   bool
)

func init() {
	if !simd.Emulated() {
		// My assumptions rely on the fact that i*w == 64 for some i.
		if w := simd.VectorBitSize() / 8; w > 0 && w <= 64 && 64%w == 0 {
			vecByteWidth = w
		}
		hasHWClMul = simd.HasHardwareCarrylessMultiply()
	}
}

func VectorByteWidth() int { return vecByteWidth }
func HasHWClMul() bool     { return hasHWClMul }

// PrefixXor takes the prefix XOR of x.
func PrefixXor(x uint64, allOnes simd.Uint64s) uint64 {
	if hasHWClMul {
		return prefixXorClMul(x, allOnes)
	}
	return prefixXorScalar(x)
}

func prefixXorClMul(x uint64, allOnes simd.Uint64s) uint64 {
	res := simd.BroadcastUint64s(x).CarrylessMultiplyEven(allOnes)
	out := [1]uint64{}
	res.StorePart(out[:])
	return out[0]
}

func prefixXorScalar(x uint64) uint64 {
	x ^= x << 1
	x ^= x << 2
	x ^= x << 4
	x ^= x << 8
	x ^= x << 16
	x ^= x << 32
	return x
}

// MaskToBits turns a mask m with bit positions bitPos into a uint64 bitset.
func MaskToBits(m simd.Mask8s, bitPos simd.Uint8s) (bits uint64) {
	w := bitPos.Masked(m).ReshapeToUint64s()
	w = w.Or(w.ShiftAllRight(32))
	w = w.Or(w.ShiftAllRight(16))
	w = w.Or(w.ShiftAllRight(8))
	tmp := make([]uint64, w.Len())
	w.Store(tmp)
	for i := range w.Len() {
		bits |= (tmp[i] & 0xFF) << (i * 8)
	}
	return bits
}

// PackMask8s collects mask m into bitsets in uint64s.
func PackMask8s(m simd.Mask8s, off uint64) simd.Uint64s {
	// Little-endian positions of the mask m.
	bitPos := simd.BroadcastUint64s(0x80_40_20_10_08_04_02_01).ReshapeToUint8s()
	w := bitPos.Masked(m).ReshapeToUint64s()
	// Push the set positions to the bottom 8 bits.
	w = w.Or(w.ShiftAllRight(32))
	w = w.Or(w.ShiftAllRight(16))
	w = w.Or(w.ShiftAllRight(8))
	// Clear all but bottom 8 bits and shift by offset off.
	return w.ShiftAllLeft(56).ShiftAllRight(56 - off)
}

// UnpackBitset64 takes accumulated bitsets acc and unpacks into a single uint64 bitset.
func UnpackBitset64(acc simd.Uint64s) (bits uint64) {
	tmp := make([]uint64, acc.Len())
	acc.Store(tmp)
	for i := range acc.Len() {
		bits |= tmp[i] << (i * 8)
	}
	return bits
}
