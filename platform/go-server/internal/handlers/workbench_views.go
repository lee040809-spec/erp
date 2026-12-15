package handlers

import (
	"gorm.io/gorm"
	"machining-erp/internal/repository"
)

// Keep delivery, production and supplier obligations independent. Each join
// returns at most one row per part, even when multiple suppliers share a step.
func workbenchBase(corp int64, view string) (string, []interface{}) {
	base := ` FROM order_items i JOIN orders o ON o.id=i.order_id AND o.corp_id=i.corp_id ` + repository.DeliveryJoins + `
 LEFT JOIN production_plans pp ON pp.corp_id=i.corp_id AND pp.order_item_id=i.id
 LEFT JOIN (SELECT order_item_id,SUM(open_quantity+rework_out_quantity) at_supplier,
   SUM(rework_waiting_quantity) rejected,MAX(status='returned') needs_payment,MAX(status='settled') paid
   FROM outsourcing_dispatches WHERE corp_id=? AND status<>'cancelled' GROUP BY order_item_id) od ON od.order_item_id=i.id
 LEFT JOIN (SELECT l.order_item_id,MAX(l.quantity>l.dispatched_quantity) to_send
   FROM outsourcing_order_lines l JOIN outsourcing_orders h ON h.id=l.outsourcing_order_id AND h.corp_id=l.corp_id
   WHERE l.corp_id=? AND h.status NOT IN ('cancelled','deleted') GROUP BY l.order_item_id) po ON po.order_item_id=i.id
 LEFT JOIN (SELECT DISTINCT order_item_id FROM order_processes WHERE corp_id=? AND deleted_at IS NULL
   AND is_outsourced=1 AND name<>'送货' AND status<>'completed') op ON op.order_item_id=i.id
 LEFT JOIN (SELECT DISTINCT order_item_id FROM process_quantity_totals WHERE corp_id=?) pt ON pt.order_item_id=i.id
 WHERE i.corp_id=?`
	switch view {
	case "review", "settled": // Separate history from live tasks.
	default:
		base += " AND (" + repository.OutstandingSQL + " OR (COALESCE(q.qualified_quantity,0)>0 AND " + repository.RemainingSQL + ">0) OR od.at_supplier>0 OR od.rejected>0 OR od.needs_payment=1 OR po.to_send=1)"
	}
	return base, []interface{}{corp, corp, corp, corp, corp, corp, corp, corp}
}

func workbenchConditions() map[string]string {
	const available = " AND " + repository.OutstandingSQL
	const unplaced = " AND op.order_item_id IS NOT NULL AND po.order_item_id IS NULL AND od.order_item_id IS NULL"
	return map[string]string{
		"all":              "",
		"unfinished":       " AND " + repository.RemainingSQL + ">0",
		"week":             available + " AND " + repository.DueSQL + " BETWEEN ? AND ?",
		"unassigned":       " AND COALESCE(pp.assignee,'')='' AND " + repository.RemainingSQL + ">0",
		"today":            " AND " + repository.RemainingSQL + ">0 AND COALESCE(pp.planned_end," + repository.DueSQL + ")=?",
		"overdue":          " AND " + repository.OverdueSQL,
		"ready":            available + " AND " + repository.AvailableSQL + ">0",
		"surplus":          " AND COALESCE(q.qualified_quantity,0)>=i.quantity AND " + repository.RemainingSQL + ">0",
		"review":           " AND " + repository.ReviewSQL,
		"blocked":          " AND COALESCE(pp.blocked_reason,'')<>''",
		"outsourced":       " AND od.at_supplier>0",
		"dispatch":         " AND po.to_send=1",
		"quality":          " AND od.rejected>0",
		"legacy_outsource": unplaced + " AND pt.order_item_id IS NULL",
		"needs_order":      unplaced + " AND pt.order_item_id IS NOT NULL",
		"settlement":       " AND od.needs_payment=1",
		"settled":          " AND od.paid=1",
	}
}

type outsideTask struct {
	ItemID   int64  `json:"-"`
	Supplier string `json:"supplier"`
	Expected string `json:"expected"`
	Stage    string `json:"stage"`
	Qty      int    `json:"qty"`
	Waiting  int    `json:"waiting"`
}

func loadOutsideTasks(db *gorm.DB, corp int64, ids []int64) (map[int64][]outsideTask, error) {
	out := map[int64][]outsideTask{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []outsideTask
	err := db.Raw(`SELECT order_item_id item_id,supplier_name supplier,DATE_FORMAT(expected_return_date,'%Y-%m-%d') expected,
 status stage,open_quantity+rework_out_quantity qty,rework_waiting_quantity waiting FROM outsourcing_dispatches
 WHERE corp_id=? AND order_item_id IN ? AND status<>'cancelled'
 UNION ALL
 SELECT h.order_item_id,h.supplier_name,DATE_FORMAT(h.expected_return_date,'%Y-%m-%d'),'pending',0,
 IF(h.scope='full',MAX(l.quantity-l.dispatched_quantity),SUM(l.quantity-l.dispatched_quantity))
 FROM outsourcing_orders h JOIN outsourcing_order_lines l ON l.outsourcing_order_id=h.id AND h.corp_id=l.corp_id
 WHERE h.corp_id=? AND h.order_item_id IN ? AND h.status NOT IN ('cancelled','deleted') AND l.quantity>l.dispatched_quantity
 GROUP BY h.id,h.order_item_id,h.supplier_name,h.expected_return_date,h.scope ORDER BY expected,supplier`, corp, ids, corp, ids).Scan(&rows).Error
	for _, v := range rows {
		out[v.ItemID] = append(out[v.ItemID], v)
	}
	return out, err
}
