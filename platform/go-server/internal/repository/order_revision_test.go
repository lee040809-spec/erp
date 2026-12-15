package repository

import (
	"machining-erp/internal/models"
	"testing"
)

func TestRevisionTracksPersistedFields(t *testing.T) {
	o := models.Order{ID: 9, CorpID: 1}
	a := models.OrderItem{ID: 12, Quantity: 10, Processes: []models.OrderProcess{{ID: 88, Name: "下料"}}}
	b := models.OrderItem{ID: 15, Quantity: 3}
	token := orderEditToken(o, []models.OrderItem{a, b})
	check := func(same bool) {
		if (token == orderEditToken(o, []models.OrderItem{b, a})) != same {
			t.Fatal("stale revision or nondeterministic ordering")
		}
	}
	a.DeliveryOverdue = true
	a.ProductionQuantity = 10
	check(true)
	a.UnitPrice = 7
	check(false)
	a.UnitPrice = 0
	spec := "30mm"
	a.Processes[0].CuttingSpec = &spec
	check(false)
	a.Processes[0].CuttingSpec = nil
	a.Quantity = 11
	check(false)
	a.Quantity = 10
	check(true)
	if token == orderEditToken(o, []models.OrderItem{a}) {
		t.Fatal("missing item undetected")
	}
	o.OrderNumber = "changed"
	check(false)
}
func TestOrderRequiresExactItemSet(t *testing.T) {
	ids := []int64{1, 2, 3}
	parts := []models.OrderItem{{ID: 1}, {ID: 0}}
	op := OrderUpdateOptions{Unchanged: []int64{2}, Removed: []int64{3}}
	if err := verifyItemSet(ids, parts, op); err != nil {
		t.Fatal(err)
	}
	for _, op := range []OrderUpdateOptions{{}, {Removed: []int64{2, 3, 4}}, {Removed: []int64{1, 2, 3}}, {Unchanged: []int64{2, 2, 3}}} {
		if verifyItemSet(ids, parts, op) == nil {
			t.Fatal("accepted stale, foreign, or implicit deletion")
		}
	}
	if verifyItemSet(ids, nil, OrderUpdateOptions{Removed: ids}) == nil {
		t.Fatal("empty replacement accepted")
	}
}
func TestOrderExpansionReopensDelivered(t *testing.T) {
	n := 10
	old := models.OrderItem{Quantity: 10, DeliveredQty: &n, Status: models.OrderStatusDelivered}
	if !deliveryComplete(old, 10) || deliveryComplete(old, 12) {
		t.Fatal("shipping state still tied to old quantity")
	}
}
