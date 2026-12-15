package repository

import (
	"gorm.io/gorm"
	"machining-erp/internal/models"
)

type completionTotals struct {
	OrderItemID int64
	Count       int64
	Quantity    float64
	Billable    float64
}

func loadOrderProgress(tx *gorm.DB, corp int64, items []models.OrderItem) (map[int64]completionTotals, error) {
	result := make(map[int64]completionTotals)
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		if it.ID != 0 {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return result, nil
	}
	var rows []completionTotals
	err := tx.Raw(`SELECT order_item_id,COUNT(*) AS count,
 COALESCE(SUM(CASE WHEN status='confirmed' THEN qualified_quantity ELSE 0 END),0) AS quantity,
 COALESCE(SUM(CASE WHEN status='confirmed' THEN billable_quantity ELSE 0 END),0) AS billable
 FROM production_completions WHERE corp_id=? AND order_item_id IN ? GROUP BY order_item_id`, corp, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		result[r.OrderItemID] = r
	}
	return result, nil
}
