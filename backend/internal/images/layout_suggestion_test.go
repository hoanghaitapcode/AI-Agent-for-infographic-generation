package images

import (
	"encoding/json"
	"testing"
)

func TestLayoutReviewRequiresDistinctCatalogIDs(t *testing.T) {
	var review layoutReview
	err := json.Unmarshal([]byte(`{"topic":"Recycling","kind":"Process","language":"en","summary":"Plastic is collected and washed.","sections":["Collect","Wash"],"recommendations":[{"layoutId":"linear-progression","variantId":"process","reason":"Ordered steps"}]}`), &review)
	if err != nil || !review.valid() {
		t.Fatal("valid process rejected", err)
	}
	for _, id := range []string{"", "pro-con", "unknown"} {
		review.Recommendations[0].VariantID = id
		if review.valid() {
			t.Fatalf("accepted invalid variant %q", id)
		}
	}
	review.Recommendations[0].VariantID = "process"
	review.Recommendations = append(review.Recommendations, review.Recommendations[0])
	if review.valid() {
		t.Fatal("duplicate layout accepted")
	}
	review.Recommendations[1].LayoutID = "unknown"
	if review.valid() {
		t.Fatal("unknown layout accepted")
	}
}
