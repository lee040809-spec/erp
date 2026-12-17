package repository

import (
	"machining-erp/internal/models"
	"testing"
)

func TestBatchWholePartCoverage(t *testing.T) {
	var ids []int64
	var op OrderUpdateOptions
	for id := int64(1); id <= 124; id++ {
		ids = append(ids, id)
		if id%3 == 2 {
			op.Unchanged = append(op.Unchanged, id)
		} else {
			op.WholeParts = append(op.WholeParts, id)
		}
	}
	if err := verifyItemSet(ids, nil, op); err != nil {
		t.Fatal(err)
	}
	if err := verifyItemSet(ids, []models.OrderItem{{ID: 1}}, op); err == nil {
		t.Fatal("edited and bulk item overlap")
	}
	for _, id := range []int64{1, 2, 999} {
		invalid := op
		invalid.WholeParts = append(invalid.WholeParts, id)
		if verifyItemSet(ids, nil, invalid) == nil {
			t.Fatal("foreign or duplicate id")
		}
	}
}
