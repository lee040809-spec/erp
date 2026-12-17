package repository

import (
	"gorm.io/gorm"
	"machining-erp/internal/models"
)

// One read per page. For a full order count each part once, not once per covered step.
func LoadOutsideTasks(db *gorm.DB, corp int64, ids []int64) (map[int64][]models.OutsideTask, error) {
	out := map[int64][]models.OutsideTask{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.OutsideTask
	err := db.Raw(`SELECT order_item_id item_id,supplier_name supplier,DATE_FORMAT(expected_return_date,'%Y-%m-%d') expected,
 status stage,open_quantity+rework_out_quantity qty,accepted_quantity accepted,rework_waiting_quantity waiting FROM outsourcing_dispatches
 WHERE corp_id=? AND order_item_id IN ? AND status<>'cancelled'
 UNION ALL
 SELECT h.order_item_id,h.supplier_name,DATE_FORMAT(h.expected_return_date,'%Y-%m-%d'),'pending',0,0,
 IF(h.scope='full',MAX(l.quantity-l.dispatched_quantity),SUM(l.quantity-l.dispatched_quantity))
 FROM outsourcing_orders h JOIN outsourcing_order_lines l ON l.outsourcing_order_id=h.id AND h.corp_id=l.corp_id
 WHERE h.corp_id=? AND h.order_item_id IN ? AND h.status NOT IN ('cancelled','deleted') AND l.quantity>l.dispatched_quantity
 GROUP BY h.id,h.order_item_id,h.supplier_name,h.expected_return_date,h.scope ORDER BY expected,supplier`, corp, ids, corp, ids).Scan(&rows).Error
	for _, v := range rows {
		out[v.ItemID] = append(out[v.ItemID], v)
	}
	return out, err
}
