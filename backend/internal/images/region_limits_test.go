package images

import (
	"fmt"
	"image"
	"testing"
)

func TestEditRegionCoordinateEdges(t *testing.T) {
	for _, tc := range []struct {
		region EditRegion
		want   image.Rectangle
	}{
		{EditRegion{Right: 10000, Bottom: 10000}, image.Rect(0, 0, 20, 10)},
		{EditRegion{Right: 1, Bottom: 1}, image.Rect(0, 0, 1, 1)},
		{EditRegion{Left: 9999, Top: 9999, Right: 10000, Bottom: 10000}, image.Rect(19, 9, 20, 10)},
		{EditRegion{Left: 500, Top: 1000, Right: 1000, Bottom: 2000}, image.Rect(1, 1, 2, 2)},
		{EditRegion{Left: 499, Top: 999, Right: 1001, Bottom: 2001}, image.Rect(0, 0, 3, 3)},
	} {
		if !tc.region.valid() {
			t.Fatalf("rejected valid region %+v", tc.region)
		}
		if got := tc.region.pixels(20, 10); got != tc.want {
			t.Errorf("region %+v covers %v, want %v", tc.region, got, tc.want)
		}
	}
	for _, r := range []EditRegion{
		{Left: -1, Right: 1, Bottom: 1}, {Top: -1, Right: 1, Bottom: 1},
		{Right: 10001, Bottom: 1}, {Right: 1, Bottom: 10001},
	} {
		if r.valid() {
			t.Errorf("accepted out-of-range region %+v", r)
		}
	}
}

func TestFreehandPointLimits(t *testing.T) {
	// Even the two-point case spans the entire box, so only the point count can reject it.
	points := make([]RegionPoint, 513)
	points[1] = RegionPoint{X: 10000, Y: 10000}
	for i := 2; i < len(points); i++ {
		points[i] = RegionPoint{Y: 10000 - i}
	}
	for _, tc := range []struct {
		count int
		valid bool
	}{{2, false}, {3, true}, {512, true}, {513, false}} {
		r := EditRegion{Right: 10000, Bottom: 10000, Shape: "freehand", Points: points[:tc.count]}
		if r.valid() != tc.valid {
			t.Errorf("freehand with %d points: want valid=%v", tc.count, tc.valid)
		}
	}
}

func TestAdditionalRegionAndReferenceLimits(t *testing.T) {
	base := EditRegion{Right: 10000, Bottom: 10000}
	r := base
	for range 7 {
		r.Additional = append(r.Additional, base)
	}
	if !r.valid() {
		t.Fatal("rejected seven additional regions")
	}
	r.Additional = append(r.Additional, base)
	if r.valid() {
		t.Fatal("accepted eight additional regions")
	}

	// Keep eight valid regions so every reference has a distinct destination.
	r.Additional = r.Additional[:7]
	c := &Composition{Mode: "references"}
	r.Composition = c
	for n := 1; n <= 8; n++ {
		c.AssetIDs = append(c.AssetIDs, fmt.Sprintf("40000000-0000-0000-0000-%012d", n))
		c.RegionNumbers = append(c.RegionNumbers, n)
		if r.valid() != (n <= 7) {
			t.Errorf("unexpected validation for %d reference images", n)
		}
	}
}
