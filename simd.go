//go:build goexperiment.simd

package main

import "simd"

func init() {
	emulated := simd.Emulated()
	if emulated {
		return
	}
	vecWidth = simd.VectorBitSize()
}

var vecWidth int

func VectorBitSize() int {
	return vecWidth
}
