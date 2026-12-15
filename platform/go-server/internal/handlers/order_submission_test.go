package handlers

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"machining-erp/internal/repository"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withTestRevision(t *testing.T, db *gorm.DB, id int64, body string) string {
	t.Helper()
	result, err := repository.NewOrderRepository(db).GetWithFilters(repository.OrderFilters{CorpID: 0, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range result.Orders {
		if o.ID == id && o.EditToken != "" {
			return strings.Replace(body, "{", `{"edit_token":"`+o.EditToken+`",`, 1)
		}
	}
	t.Fatalf("missing revision for order %d", id)
	return ""
}

func TestLocalOrderSubmissionReceipt(t *testing.T) {
	req := CreateOrderRequest{RequestID: "test-123", OrderNumber: "manual"}
	path, digest, err := localReceipt(0, 5, req)
	if err != nil {
		t.Fatal(err)
	}
	req.OrderNumber = "changed"
	same, changed, _ := localReceipt(0, 5, req)
	other, _, _ := localReceipt(1, 5, req)
	another, _, _ := localReceipt(0, 6, req)
	if same != path || other == path || another == path || changed == digest {
		t.Fatal("company/user/request/payload scope")
	}
	req.RequestID = "../err"
	if _, _, err := localReceipt(0, 5, req); err == nil {
		t.Fatal("bad request id")
	}
	p := filepath.Join(t.TempDir(), path)
	if err := writeReceipt(p, digest, 21); err != nil {
		t.Fatal(err)
	}
	if err := writeReceipt(p, changed, 22); !errors.Is(err, errReceipt) {
		t.Fatal("receipt overwritten")
	}
	data, err := os.ReadFile(p)
	var saved orderReceipt
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.OrderID != 21 || saved.Digest != digest || strings.Contains(string(data), "manual") {
		t.Fatal("receipt replay")
	}
}
func TestOrderWriteInputs(t *testing.T) {
	for _, create := range []bool{false, true} {
		for _, price := range []float64{0, 3.2, 99999999.99, -1, 0.001, 100000000} {
			items, err := orderRequestItems([]CreateOrderItemRequest{{PartName: "A", Quantity: 1, UnitPrice: &price, TotalPrice: 100}}, create)
			if price >= 0 && price != 0.001 && price < 100000000 {
				if err != nil || items[0].TotalPrice != 0 || items[0].UnitPrice != price {
					t.Fatalf("wrong total/price %v", price)
				}
			} else if err == nil {
				t.Fatal("invalid price accepted")
			}
		}
		if _, err := orderRequestItems([]CreateOrderItemRequest{{PartName: "A", Quantity: 10, ProductionQuantity: 8}}, create); err == nil {
			t.Fatal("short production accepted")
		}
	}
}
