package main

import (
	"math"
	"testing"
)

func TestMapping(t *testing.T) {
	for _, test := range []struct {
		box  frame
		u, v float64
		x, y int32
	}{
		{frame{0, 0, 3440, 1440}, 1, 1, 3439, 1439},
		{frame{-1080, -320, 0, 1600}, 0, 0, -1080, -320},
		{frame{-1080, -320, 0, 1600}, .5, .5, -540, 640},
		{frame{93, 72, 794, 773}, .25, .75, 268, 597},
		{frame{93, 72, 1094, 473}, .25, .75, 343, 372},
		{frame{100, 100, 101, 101}, 1, 1, 100, 100},
	} {
		x, y, ok := test.box.point(test.u, test.v)
		if !ok || x != test.x || y != test.y {
			t.Fatalf("%+v -> %d %d", test, x, y)
		}
		got := packedPoint(x, y)
		if int32(got) != test.x || int32(got>>32) != test.y {
			t.Fatal("bad signed coordinate packing")
		}
	}
	for _, x := range []float64{-.1, 1.1, math.NaN()} {
		if _, _, ok := (frame{0, 0, 3, 4}).point(x, .5); ok {
			t.Fatal("outside video")
		}
	}
	if _, _, ok := (frame{}).point(.1, .9); ok {
		t.Fatal("empty window")
	}
}
