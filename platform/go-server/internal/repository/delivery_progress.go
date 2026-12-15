package repository

// Both queries use i for the order item. Filter each aggregate by company
// before grouping. Bind the company ID three times in the order below.
const DeliveryJoins = `
 LEFT JOIN (
  SELECT b.order_item_id,MIN(CASE WHEN COALESCE(d.qty,0)<b.quantity THEN b.due_date END) AS next_due
  FROM order_delivery_batches b LEFT JOIN (
    SELECT delivery_batch_id,SUM(quantity) qty FROM order_business_records
    WHERE corp_id=? AND kind='delivery' AND status='confirmed' GROUP BY delivery_batch_id
  ) d ON d.delivery_batch_id=b.id WHERE b.corp_id=? GROUP BY b.order_item_id
 ) bd ON bd.order_item_id=i.id
 LEFT JOIN (
  SELECT order_item_id,SUM(qualified_quantity) qualified_quantity,SUM(billable_quantity) billable_quantity
  FROM production_completions WHERE corp_id=? AND status='confirmed' GROUP BY order_item_id
 ) q ON q.order_item_id=i.id `

const (
	DueSQL         = "IF(bd.order_item_id IS NULL,i.due_date,bd.next_due)"
	DeliveryGapSQL = "GREATEST(i.quantity-COALESCE(i.delivered_quantity,0),0)"
	AvailableSQL   = "GREATEST(LEAST(i.quantity,COALESCE(q.qualified_quantity,0))-COALESCE(i.delivered_quantity,0),0)"
	RemainingSQL   = "GREATEST(COALESCE(NULLIF(i.production_quantity,0),i.quantity)-COALESCE(i.scrap_quantity,0)-COALESCE(q.qualified_quantity,0),0)"
	// Never infer shipping from a legacy completed flag.
	ReviewSQL      = "(" + DeliveryGapSQL + ">0 AND (i.status='delivered' OR (i.status='completed' AND COALESCE(q.qualified_quantity,0)=0) OR (bd.order_item_id IS NOT NULL AND bd.next_due IS NULL)))"
	OutstandingSQL = "(" + DeliveryGapSQL + ">0 AND NOT " + ReviewSQL + ")"
	OverdueSQL     = "(" + OutstandingSQL + " AND " + DueSQL + "<?)"
)
