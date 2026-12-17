package handlers

import (
	"machining-erp/internal/models"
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
 LEFT JOIN (SELECT order_item_id, MAX(name='` + models.WholePartStep + `') whole_part,MAX(status<>'completed') unfinished FROM order_processes WHERE corp_id=? AND deleted_at IS NULL
   AND is_outsourced=1 AND name<>'送货' GROUP BY order_item_id) op ON op.order_item_id=i.id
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
	const unplaced = " AND op.unfinished=1 AND po.order_item_id IS NULL AND od.order_item_id IS NULL"
	return map[string]string{
		"all":              "",
		"unfinished":       " AND " + repository.RemainingSQL + ">0",
		"week":             available + " AND " + repository.DueSQL + " BETWEEN ? AND ?",
		"unassigned":       " AND COALESCE(op.whole_part,0)=0 AND COALESCE(pp.assignee,'')='' AND " + repository.RemainingSQL + ">0",
		"today":            " AND " + repository.RemainingSQL + ">0 AND COALESCE(pp.planned_end," + repository.DueSQL + ")=?",
		"overdue":          " AND " + repository.OverdueSQL,
		"ready":            available + " AND " + repository.AvailableSQL + ">0",
		"surplus":          " AND COALESCE(q.qualified_quantity,0)>=i.quantity AND " + repository.RemainingSQL + ">0",
		"review":           " AND " + repository.ReviewSQL,
		"blocked":          " AND COALESCE(pp.blocked_reason,'')<>''",
		"outsourced":       " AND od.at_supplier>0",
		"dispatch":         " AND po.to_send=1",
		"quality":          " AND od.rejected>0",
		"legacy_outsource": unplaced + " AND pt.order_item_id IS NULL AND op.whole_part=0",
		"needs_order":      unplaced + " AND (pt.order_item_id IS NOT NULL OR op.whole_part=1)",
		"settlement":       " AND od.needs_payment=1",
		"settled":          " AND od.paid=1",
	}
}

// Apply route and keyword filters before counting and paging, for both cards and list.
func scopedWorkbench(corp int64, view, mode, search string) (string, []interface{}) {
	base, args := workbenchBase(corp, view)
	switch mode {
	case "full":
		base += " AND op.whole_part=1"
	case "workshop":
		base += " AND COALESCE(op.whole_part,0)=0"
	}
	if search != "" {
		base += " AND (o.order_number LIKE ? OR o.customer_name LIKE ? OR o.customer_short_name LIKE ? OR i.part_name LIKE ? OR i.part_number LIKE ?)"
		for n := 0; n < 5; n++ {
			args = append(args, "%"+search+"%")
		}
	}
	return base, args
}
