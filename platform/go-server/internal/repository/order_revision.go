package repository

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"machining-erp/internal/models"
	"os"
	"sort"
	"strings"
	"sync"
)

var ErrOrderConflict = errors.New("订单已变化，草稿已保留。请刷新订单后核对再保存")
var ErrOrderDetail = errors.New("零件清单不完整，请核对后重新保存")
var ErrOrderAttachment = errors.New("零件有关联图纸或历史工序，请保留原单核查，不能直接删除")
var ErrPostedExpansion = errors.New("已有备用件或缺少历史完工依据，不能直接修改数量，请核对原单或另建追加订单")

func deliveredCount(i models.OrderItem) int {
	if i.DeliveredQty == nil {
		return 0
	}
	return *i.DeliveredQty
}

// A price digest exposed to a production-only account must not act as a
// dictionary of possible prices. Scope the MAC to this application and order.
var orderRevisionKey = sync.OnceValue(func() []byte {
	if secret := os.Getenv("JWT_SECRET"); len(secret) >= 32 {
		k := hmac.New(sha256.New, []byte(secret))
		k.Write([]byte("erp/order-revision/v1"))
		return k.Sum(nil)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
})

// Hash persisted, editable fields only. A summary loaded for display is not a
// revision. Compare with a current read under the same locks as the mutation.
func orderEditToken(o models.Order, items []models.OrderItem) string {
	header := []any{o.ID, o.CorpID, o.CustomerID, o.CustomerName, o.CustomerShortName, o.OrderNumber, o.OrderName, o.ContactName, o.Priority, o.StartDate, o.DueDate, o.Notes}
	parts := append([]models.OrderItem(nil), items...)
	sort.Slice(parts, func(i, j int) bool { return parts[i].ID < parts[j].ID })
	var fields, amounts, routes []any
	for _, it := range parts {
		if it.ProductionQuantity == 0 {
			it.ProductionQuantity = it.Quantity
		}
		fields = append(fields, []any{it.ID, it.PartName, it.PartNumber, it.StartDate, it.DueDate, it.Quantity, it.ProductionQuantity, it.ScrapQuantity, it.DeliveredQty, it.Status, it.CompletionDate, it.Notes, it.ItemNotes, it.SupplyMode, it.Currency, it.TaxInclusive})
		amounts = append(amounts, []any{it.ID, it.UnitPrice, it.ToolCost, it.MaterialCost, it.FixtureCost, it.OtherCost})
		steps := append([]models.OrderProcess(nil), it.Processes...)
		sort.Slice(steps, func(i, j int) bool { return steps[i].ID < steps[j].ID })
		if len(steps) > 0 {
			routes = append(routes, steps)
		}
	}
	var tokens []string
	for index, v := range []any{header, fields, amounts, routes} {
		b, _ := json.Marshal(v)
		mac := hmac.New(sha256.New, orderRevisionKey())
		fmt.Fprintf(mac, "%d/%d/%d/", o.CorpID, o.ID, index)
		mac.Write(b)
		tokens = append(tokens, fmt.Sprintf("%x", mac.Sum(nil)))
	}
	return strings.Join(tokens, ".")
}

func verifyOrderEdit(tx *gorm.DB, existing models.Order, old, items []models.OrderItem, op OrderUpdateOptions) error {
	ids := make([]int64, 0, len(old))
	for _, it := range old {
		ids = append(ids, it.ID)
	}
	var steps []models.OrderProcess
	if len(ids) > 0 {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("corp_id=? AND order_item_id IN ?", existing.CorpID, ids).Order("id").Find(&steps).Error; err != nil {
			return err
		}
	}
	grouped := map[int64][]models.OrderProcess{}
	for _, step := range steps {
		grouped[step.OrderItemID] = append(grouped[step.OrderItemID], step)
	}
	for i := range old {
		old[i].Processes = grouped[old[i].ID]
	}
	current := orderEditToken(existing, old)
	if current != op.EditToken {
		expected := strings.Split(op.EditToken, ".")
		var changes []string
		labels := []string{"订单资料", "零件或交付数量", "单价或费用", "工序安排"}
		for n, s := range strings.Split(current, ".") {
			if n >= len(expected) || expected[n] != s {
				changes = append(changes, labels[n])
			}
		}
		return fmt.Errorf("%w（%s）", ErrOrderConflict, strings.Join(changes, "、"))
	}
	return verifyItemSet(ids, items, op)
}

func verifyItemSet(ids []int64, items []models.OrderItem, op OrderUpdateOptions) error {
	keep := map[int64]bool{}
	for _, id := range ids {
		keep[id] = true
	}
	consume := func(id int64) bool {
		if !keep[id] {
			return false
		}
		delete(keep, id)
		return true
	}
	for _, it := range items {
		if it.ID != 0 && !consume(it.ID) {
			return ErrOrderDetail
		}
	}
	for _, id := range op.Removed {
		if !consume(id) {
			return ErrOrderDetail
		}
	}
	for _, id := range append(append([]int64{}, op.Unchanged...), op.WholeParts...) {
		if !consume(id) {
			return ErrOrderDetail
		}
	}
	if len(keep) != 0 || len(items)+len(op.Unchanged)+len(op.WholeParts) == 0 {
		return ErrOrderDetail
	}
	return nil
}
