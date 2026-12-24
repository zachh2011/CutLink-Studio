package main

// Win32 RECT stores the exclusive bottom/right edge in virtual desktop pixels.
type frame struct{ Left, Top, Right, Bottom int32 }

func (r frame) valid() bool {
	return r.Right > r.Left && r.Bottom > r.Top
}
func (r frame) point(x, y float64) (int32, int32, bool) {
	if !r.valid() || !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
		return 0, 0, false
	}
	return r.Left + int32(x*float64(r.Right-r.Left-1)+.5),
		r.Top + int32(y*float64(r.Bottom-r.Top-1)+.5), true
}
func packedPoint(x, y int32) uintptr {
	return uintptr(uint64(uint32(x)) | uint64(uint32(y))<<32)
}
