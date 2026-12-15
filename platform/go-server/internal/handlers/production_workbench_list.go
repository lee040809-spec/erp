package handlers

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"log"
	"machining-erp/internal/drawings"
	"machining-erp/internal/middleware"
	"machining-erp/internal/models"
	"machining-erp/internal/productionflow"
	"machining-erp/internal/repository"
	"machining-erp/pkg/database"
	"machining-erp/pkg/response"
	"strconv"
	"strings"
	"time"
)

func (h *ProductionWorkbenchHandler) List(c *gin.Context) {
	if !h.allowed(c, false) {
		return
	}
	corp := middleware.GetCorpID(c)
	page, size, offset := boundedPage(c, 20)
	today := productionflow.Today()
	view := c.DefaultQuery("view", "all")
	base, baseArgs := workbenchBase(corp, view)
	type counts struct {
		View   string `gorm:"column:metric_key" json:"-"`
		Orders int64  `json:"orders"`
		Items  int64  `json:"items"`
		Pieces int64  `json:"pieces"`
	}
	conditions := workbenchConditions()
	metricKeys := []string{"all", "unassigned", "today", "overdue", "blocked", "outsourced", "ready", "surplus", "dispatch", "quality", "legacy_outsource", "needs_order", "settlement"}
	metricSQL := []string{}
	metricArgs := []interface{}{}
	for _, key := range metricKeys {
		condition := strings.TrimPrefix(conditions[key], " AND ")
		if key == "all" {
			condition = "1=1"
		}
		metricSQL = append(metricSQL, "COUNT(DISTINCT CASE WHEN "+condition+" THEN o.id END)", "COALESCE(SUM(CASE WHEN "+condition+" THEN 1 ELSE 0 END),0)", "COALESCE(SUM(CASE WHEN "+condition+" THEN i.quantity ELSE 0 END),0)")
		if key == "today" || key == "overdue" {
			metricArgs = append(metricArgs, today, today, today)
		}
	}
	metricBase, metricBaseArgs := workbenchBase(corp, "all")
	metricArgs = append(metricArgs, metricBaseArgs...)
	metricResult, metricErr := h.db.Raw("SELECT "+strings.Join(metricSQL, ",")+metricBase, metricArgs...).Rows()
	if metricErr != nil {
		response.InternalError(c, response.CodeInternal, "读取订单和零件数量失败")
		return
	}
	values := make([]int64, len(metricKeys)*3)
	pointers := make([]interface{}, len(values))
	for n := range values {
		pointers[n] = &values[n]
	}
	if !metricResult.Next() {
		metricResult.Close()
		response.InternalError(c, response.CodeInternal, "读取订单和零件数量失败")
		return
	}
	metricErr = metricResult.Scan(pointers...)
	metricResult.Close()
	if metricErr != nil {
		response.InternalError(c, response.CodeInternal, "读取订单和零件数量失败")
		return
	}
	metrics := map[string]counts{}
	for n, key := range metricKeys {
		metrics[key] = counts{Orders: values[n*3], Items: values[n*3+1], Pieces: values[n*3+2]}
	}
	args := baseArgs
	condition, valid := conditions[view]
	if !valid {
		response.BadRequest(c, response.CodeInvalidRequest, "筛选无效")
		return
	}
	base += condition
	if view == "week" {
		now := time.Now().In(productionflow.Zone)
		weekday := (int(now.Weekday()) + 6) % 7
		args = append(args, today, now.AddDate(0, 0, 6-weekday).Format("2006-01-02"))
	}
	if view == "today" || view == "overdue" {
		args = append(args, today)
	}

	if search := strings.TrimSpace(c.Query("search")); search != "" {
		base += " AND (o.order_number LIKE ? OR o.customer_name LIKE ? OR o.customer_short_name LIKE ? OR i.part_name LIKE ? OR i.part_number LIKE ?)"
		for n := 0; n < 5; n++ {
			args = append(args, "%"+search+"%")
		}
	}
	var summary counts
	_, metricView := metrics[view]
	if strings.TrimSpace(c.Query("search")) == "" && metricView {
		summary = metrics[view]
	} else {
		if err := h.db.Raw("SELECT COUNT(DISTINCT o.id) AS orders,COUNT(*) AS items,COALESCE(SUM(i.quantity),0) AS pieces"+base, args...).Scan(&summary).Error; err != nil {
			log.Printf("workbench summary error: %v", err)
			response.InternalError(c, response.CodeInternal, "读取工作台数量失败")
			return
		}
	}

	showCosts := canViewOrderAmounts(h.db, c)
	type row struct {
		EnteredMaterial    string                     `json:"-"`
		EnteredTool        string                     `json:"-"`
		EnteredFixture     string                     `json:"-"`
		EnteredOther       string                     `json:"-"`
		OrderCosts         *models.OrderCostTotals    `gorm:"-" json:"order_costs,omitempty"`
		Flow               productionflow.Summary     `gorm:"-" json:"flow"`
		ItemID             int64                      `json:"item_id"`
		OrderID            int64                      `json:"order_id"`
		OrderNumber        string                     `json:"order_number"`
		CustomerName       string                     `json:"customer_name"`
		PartName           string                     `json:"part_name"`
		PartNumber         string                     `json:"part_number"`
		Priority           string                     `json:"priority"`
		Status             string                     `json:"status"`
		Quantity           int                        `json:"quantity"`
		ProductionQuantity int                        `json:"production_quantity"`
		BillableQuantity   float64                    `json:"billable_quantity"`
		ReserveQuantity    float64                    `json:"reserve_quantity"`
		DeliveryReview     bool                       `json:"delivery_review"`
		DeliveryOverdue    bool                       `json:"delivery_overdue"`
		AvailableDelivery  float64                    `json:"available_delivery"`
		NextDue            string                     `json:"next_due"`
		Outside            []outsideTask              `gorm:"-" json:"outside,omitempty"`
		DeliveryGap        float64                    `json:"delivery_gap"`
		ScrapQuantity      int                        `json:"scrap_quantity"`
		QualifiedQuantity  float64                    `json:"qualified_quantity"`
		RemainingQuantity  float64                    `json:"remaining_quantity"`
		DueDate            string                     `json:"due_date"`
		StartDate          string                     `json:"start_date"`
		Assignee           string                     `json:"assignee"`
		Equipment          string                     `json:"equipment"`
		PlannedStart       string                     `json:"planned_start"`
		PlannedEnd         string                     `json:"planned_end"`
		EstimatedHours     string                     `json:"estimated_hours"`
		BlockedReason      string                     `json:"blocked_reason"`
		Notes              string                     `json:"notes"`
		DrawingCount       int                        `json:"drawing_count"`
		HasDrawing         bool                       `json:"has_drawing"`
		Delivery           repository.DeliverySummary `gorm:"-" json:"delivery"`
		Processes          []models.OrderProcess      `gorm:"-" json:"processes"`
	}
	rows := []row{}
	selectSQL := `SELECT i.id AS item_id,o.id AS order_id,o.order_number,COALESCE(o.customer_short_name,o.customer_name,'') AS customer_name,i.part_name,COALESCE(i.part_number,'') AS part_number,o.priority,i.status,i.quantity,COALESCE(NULLIF(i.production_quantity,0),i.quantity) AS production_quantity, COALESCE(q.billable_quantity,0) AS billable_quantity, COALESCE(q.qualified_quantity,0)-COALESCE(q.billable_quantity,0) AS reserve_quantity, ` + repository.DeliveryGapSQL + ` AS delivery_gap,` + repository.AvailableSQL + ` AS available_delivery,` + repository.ReviewSQL + ` AS delivery_review, COALESCE(DATE_FORMAT(` + repository.DueSQL + `,'%Y-%m-%d'),'') AS next_due,COALESCE(i.scrap_quantity,0) AS scrap_quantity,COALESCE(q.qualified_quantity,0) AS qualified_quantity,` + repository.RemainingSQL + ` AS remaining_quantity,COALESCE(DATE_FORMAT(i.due_date,'%Y-%m-%d'),'') AS due_date,
 COALESCE(DATE_FORMAT(COALESCE(i.start_date,o.start_date),'%Y-%m-%d'),'') AS start_date,COALESCE(pp.assignee,'') AS assignee,COALESCE(pp.equipment,'') AS equipment,COALESCE(DATE_FORMAT(pp.planned_start,'%Y-%m-%d'),'') AS planned_start,COALESCE(DATE_FORMAT(pp.planned_end,'%Y-%m-%d'),'') AS planned_end,COALESCE(CAST(pp.estimated_hours AS CHAR),'0.00') AS estimated_hours,COALESCE(pp.blocked_reason,'') AS blocked_reason,COALESCE(pp.notes,'') AS notes,0 AS has_drawing`
	selectSQL += "," + drawings.CountSQL("i") + " AS drawing_count"
	if showCosts {
		selectSQL += workbenchOrderCostColumns
	}
	queryArgs := append(append([]interface{}{}, args...), size, offset)
	err := h.db.Raw(selectSQL+base+` ORDER BY COALESCE(i.start_date,o.start_date) DESC,o.id DESC,i.id DESC LIMIT ? OFFSET ?`, queryArgs...).Scan(&rows).Error
	if err != nil {
		log.Printf("workbench list error: %v", err)
		response.InternalError(c, response.CodeInternal, "读取工作台失败")
		return
	}
	ids := []int64{}
	for _, r := range rows {
		ids = append(ids, r.ItemID)
	}
	processes := []models.OrderProcess{}
	var outside map[int64][]outsideTask
	var deliveries map[int64]repository.DeliverySummary
	var flows map[int64]productionflow.Summary
	err = database.ReadParallel(h.db.WithContext(c.Request.Context()),
		func(db *gorm.DB) error {
			if len(ids) == 0 {
				return nil
			}
			fields := "id,order_item_id,corp_id,name,cutting_spec,is_outsourced,status,sort_order,planned_start_at,planned_end_at,actual_start_at,actual_end_at"
			if showCosts {
				fields += ",outsourcing_fee"
			}
			return db.Select(fields).Where("corp_id=? AND order_item_id IN ?", corp, ids).Order("sort_order,id").Find(&processes).Error
		},
		func(db *gorm.DB) error {
			var e error
			deliveries, e = repository.LoadDeliverySummaries(db, corp, ids)
			return e
		},
		func(db *gorm.DB) error { var e error; outside, e = loadOutsideTasks(db, corp, ids); return e },
		func(db *gorm.DB) error { var e error; flows, e = productionflow.Summaries(db, corp, ids); return e },
	)
	if err != nil {
		log.Printf("workbench details error: %v", err)
		response.InternalError(c, response.CodeInternal, "读取工序、送货与分批信息失败")
		return
	}
	processesByItem := make(map[int64][]models.OrderProcess, len(ids))
	for _, process := range processes {
		processesByItem[process.OrderItemID] = append(processesByItem[process.OrderItemID], process)
	}
	for n := range rows {
		if showCosts {
			cost := models.OrderCostTotals{Material: rows[n].EnteredMaterial, Outsourcing: "0.00", Tool: rows[n].EnteredTool, Fixture: rows[n].EnteredFixture, Other: rows[n].EnteredOther}
			for _, process := range processesByItem[rows[n].ItemID] {
				if process.IsOutsourced && process.Name != "送货" {
					cost.Outsourcing = decimalAdd(cost.Outsourcing, strconv.FormatFloat(process.OutsourcingFee, 'f', 2, 64))
				}
			}
			rows[n].OrderCosts = &cost
		}
		rows[n].HasDrawing = rows[n].DrawingCount > 0
		rows[n].Outside = outside[rows[n].ItemID]
		rows[n].DeliveryOverdue = !rows[n].DeliveryReview && rows[n].DeliveryGap > 0 && rows[n].NextDue != "" && rows[n].NextDue < today
		rows[n].Flow = flows[rows[n].ItemID]
		rows[n].Delivery = deliveries[rows[n].ItemID]
		rows[n].Processes = []models.OrderProcess{}
		if itemProcesses := processesByItem[rows[n].ItemID]; itemProcesses != nil {
			rows[n].Processes = itemProcesses
		}
	}
	stats := gin.H{"total": metrics["all"].Items, "unassigned": metrics["unassigned"].Items, "today": metrics["today"].Items, "overdue": metrics["overdue"].Items, "blocked": metrics["blocked"].Items, "outsourced": metrics["outsourced"].Items}
	response.Success(c, gin.H{"items": rows, "total": summary.Items, "summary": summary, "metrics": metrics, "can_manage": h.canManage(c), "page": page, "page_size": size, "stats": stats})
}
