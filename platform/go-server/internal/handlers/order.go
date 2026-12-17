package handlers

import (
	"errors"
	"fmt"
	"machining-erp/internal/middleware"
	"machining-erp/internal/models"
	"machining-erp/internal/repository"
	"machining-erp/internal/services"
	"machining-erp/pkg/utils"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type OrderHandler struct {
	db          *gorm.DB
	repo        *repository.OrderRepository
	itemRepo    *repository.OrderItemRepository
	processRepo *repository.OrderProcessRepository
	orderNumSvc *services.OrderNumberService
}

func NewOrderHandler(repo *repository.OrderRepository, itemRepo *repository.OrderItemRepository, processRepo *repository.OrderProcessRepository, orderNumSvc *services.OrderNumberService, db *gorm.DB) *OrderHandler {
	return &OrderHandler{
		db:          db,
		repo:        repo,
		itemRepo:    itemRepo,
		processRepo: processRepo,
		orderNumSvc: orderNumSvc,
	}
}

func (h *OrderHandler) List(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders", "dashboard", "production_dashboard", "overdue", "warning_orders", "imminent_orders", "production_overdue", "production_warning", "production_imminent", "production_delivery", "reconciliation") {
		return
	}
	startTime := time.Now()
	page, pageSize, _ := boundedPage(c, 20)

	filters := repository.OrderFilters{
		CorpID:       middleware.GetCorpID(c),
		DueDateStart: c.Query("dueDateStart"),
		DueDateEnd:   c.Query("dueDateEnd"),
		OrderNumber:  c.Query("orderNumber"),
		PartNumber:   c.Query("partNumber"),
		PartName:     strings.TrimSpace(c.Query("partName")),
		CustomerName: c.Query("customerName"),
		Priority:     c.Query("priority"),
		Status:       c.Query("status"),
		DateType:     c.Query("dateType"), // overdue, warning, near_due
		Page:         page,
		PageSize:     pageSize,
	}

	result, err := h.repo.GetWithFilters(filters)
	elapsed := time.Since(startTime)
	fmt.Printf("[Order List] Query took %v ms\n", elapsed.Milliseconds())
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	var data interface{} = result.Orders
	if !canViewOrderAmounts(h.db, c) {
		data = withoutAmounts(data)
	}
	c.JSON(200, gin.H{
		"data":     data,
		"total":    result.Total,
		"page":     page,
		"pageSize": pageSize,
	})
}

type CreateOrderRequest struct {
	RequestID         string                   `json:"request_id"`
	CustomerID        *int64                   `json:"customer_id"`
	CustomerName      *string                  `json:"customer_name"`
	CustomerShortName *string                  `json:"customer_short_name"`
	OrderNumber       string                   `json:"order_number"`
	OrderName         *string                  `json:"order_name"`
	ContactName       *string                  `json:"contact_name"`
	Priority          models.Priority          `json:"priority"`
	StartDate         string                   `json:"start_date"`
	DueDate           string                   `json:"due_date"`
	TotalAmount       float64                  `json:"total_amount"`
	Notes             *string                  `json:"notes"`
	Items             []CreateOrderItemRequest `json:"items"`
}

// CreateOrderItemRequest 创建订单项请求结构体（日期用string避免解析问题）
type CreateOrderItemRequest struct {
	DeliveryPlan        []models.DeliveryBatchInput `json:"delivery_plan"`
	ID                  *int64                      `json:"id"`
	OrderID             *int64                      `json:"order_id"`
	PartName            string                      `json:"part_name"`
	PartNumber          *string                     `json:"part_number"`
	ProductionQuantity  int                         `json:"production_quantity"`
	Quantity            int                         `json:"quantity"`
	ScrapQuantity       int                         `json:"scrap_quantity"`
	UnitPrice           *float64                    `json:"unit_price"`
	TotalPrice          float64                     `json:"total_price"`
	Status              models.OrderStatus          `json:"status"`
	DrawingData         *string                     `json:"drawing_data"`
	DrawingIDs          []int64                     `json:"drawing_ids"`
	DrawingChangeReason string                      `json:"drawing_change_reason"`
	Notes               *string                     `json:"notes"`
	StartDate           string                      `json:"start_date"`
	DueDate             string                      `json:"due_date"`
	DeliveredQty        int                         `json:"delivered_quantity"`
	ToolCost            *float64                    `json:"tool_cost"`
	FixtureCost         *float64                    `json:"fixture_cost"`
	MaterialCost        *float64                    `json:"material_cost"`
	OtherCost           *float64                    `json:"other_cost"`
	SupplyMode          string                      `json:"supply_mode"`
	Currency            string                      `json:"currency"`
	TaxInclusive        *bool                       `json:"tax_inclusive"`
	ItemNotes           *string                     `json:"item_notes"`
	CompletionDate      string                      `json:"completion_date"`
	Processes           []ProcessRequest            `json:"processes"`
}

// ProcessRequest 工序请求结构体
type ProcessRequest struct {
	CuttingSpec    *string              `json:"cutting_spec"`
	ID             *int64               `json:"id"`
	OrderItemID    *int64               `json:"order_item_id"`
	Name           string               `json:"name"`
	IsOutsourced   bool                 `json:"is_outsourced"`
	OutsourcingFee float64              `json:"outsourcing_fee"`
	Status         models.ProcessStatus `json:"status"`
	SortOrder      int                  `json:"sort_order"`
	PlannedStart   *string              `json:"planned_start_at"`
	PlannedEnd     *string              `json:"planned_end_at"`
}

func (p ProcessRequest) planDates() (*time.Time, *time.Time, error) {
	start, err := parseProcessNode(p.PlannedStart, nil)
	if err != nil {
		return nil, nil, err
	}
	end, err := parseProcessNode(p.PlannedEnd, nil)
	if err != nil {
		return nil, nil, err
	}
	if p.Name == "送货" && (start != nil || end != nil) {
		return nil, nil, errors.New("送货日期请在交货记录中登记")
	}
	return start, end, utils.ValidateProcessPlan(start, end)
}

func parseDate(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

func floatValue(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func floatPtr(v float64) *float64 {
	return &v
}

func intPtr(v int) *int {
	return &v
}

func (h *OrderHandler) Create(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders") {
		return
	}
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	if req.CustomerID == nil || req.StartDate == "" || req.DueDate == "" {
		c.JSON(400, gin.H{"error": "请填写客户、订单日期和客户交期"})
		return
	}

	if len(req.Items) == 0 {
		c.JSON(400, gin.H{"error": "订单必须包含至少一个零件"})
		return
	}

	orderNumber := strings.TrimSpace(req.OrderNumber)

	order := &models.Order{
		CorpID:            middleware.GetCorpID(c),
		CustomerID:        req.CustomerID,
		CustomerName:      req.CustomerName,
		CustomerShortName: req.CustomerShortName,
		OrderNumber:       orderNumber,
		OrderName:         req.OrderName,
		ContactName:       req.ContactName,
		Priority:          req.Priority,
		StartDate:         parseDate(req.StartDate),
		DueDate:           parseDate(req.DueDate),
		Notes:             req.Notes,
	}

	items, err := orderRequestItems(req.Items, true)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if !hasModuleAccess(h.db, c, "orders") {
		for i := range items {
			items[i].UnitPrice = 0
			items[i].ToolCost, items[i].FixtureCost = nil, nil
			items[i].MaterialCost, items[i].OtherCost = nil, nil
			for j := range items[i].Processes {
				items[i].Processes[j].OutsourcingFee = 0
			}
		}
	}
	id, err := h.submitOrder(req, order, items, middleware.GetUserID(c))
	if err != nil {
		orderMutationError(c, err)
		return
	}
	c.JSON(200, gin.H{"id": id, "order_number": order.OrderNumber})
}

type UpdateOrderRequest struct {
	WholeParts        []int64                  `json:"whole_part_ids"`
	EditToken         string                   `json:"edit_token"`
	Removed           []int64                  `json:"removed_item_ids"`
	Unchanged         []int64                  `json:"unchanged_item_ids"`
	CustomerID        *int64                   `json:"customer_id"`
	CustomerName      *string                  `json:"customer_name"`
	CustomerShortName *string                  `json:"customer_short_name"`
	OrderNumber       string                   `json:"order_number"`
	OrderName         *string                  `json:"order_name"`
	ContactName       *string                  `json:"contact_name"`
	Priority          models.Priority          `json:"priority"`
	StartDate         string                   `json:"start_date"`
	DueDate           string                   `json:"due_date"`
	Notes             *string                  `json:"notes"`
	TotalAmount       float64                  `json:"total_amount"`
	Status            models.OrderStatus       `json:"status"`
	Items             []CreateOrderItemRequest `json:"items"`
}

func (h *OrderHandler) Update(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders") {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	corpID := middleware.GetCorpID(c)

	var req UpdateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if req.EditToken == "" {
		orderMutationError(c, repository.ErrOrderConflict)
		return
	}
	if len(req.Items)+len(req.Unchanged)+len(req.WholeParts) == 0 {
		orderMutationError(c, repository.ErrOrderDetail)
		return
	}

	if req.StartDate == "" || req.DueDate == "" {
		c.JSON(400, gin.H{"error": "请填写订单日期和客户交期"})
		return
	}

	order := &models.Order{
		ID:                id,
		CorpID:            corpID,
		CustomerID:        req.CustomerID,
		CustomerName:      req.CustomerName,
		CustomerShortName: req.CustomerShortName,
		OrderNumber:       req.OrderNumber,
		OrderName:         req.OrderName,
		ContactName:       req.ContactName,
		Priority:          req.Priority,
		StartDate:         parseDate(req.StartDate),
		DueDate:           parseDate(req.DueDate),
		Notes:             req.Notes,
	}

	items, err := orderRequestItems(req.Items, false)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	canPrice := hasModuleAccess(h.db, c, "orders")
	taxFlags := map[int64]bool{}
	priceFlags := map[int64]bool{}
	planFlags := map[int64]bool{}
	for i, item := range req.Items {
		for _, process := range item.Processes {
			if process.ID != nil {
				planFlags[*process.ID] = process.PlannedStart != nil || process.PlannedEnd != nil
			}
		}
		taxFlags[items[i].ID] = item.TaxInclusive != nil
		priceFlags[items[i].ID] = item.UnitPrice != nil && canPrice
	}
	defer lockWriter(corpID)()
	if err := h.repo.Update(order, items, repository.OrderUpdateOptions{Verify: true, EditToken: req.EditToken, Removed: req.Removed, Unchanged: req.Unchanged, WholeParts: req.WholeParts, ActorID: middleware.GetUserID(c), ProcessPlansProvided: planFlags, TaxProvided: taxFlags, UnitPriceProvided: priceFlags, ProtectAmounts: !canPrice}); err != nil {
		orderMutationError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true})
}

func (h *OrderHandler) Delete(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders") {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)

	if err := h.repo.Delete(id, middleware.GetCorpID(c)); err != nil {
		orderMutationError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true})
}

func orderMutationError(c *gin.Context, err error) {
	if errors.Is(err, repository.ErrOrderConflict) || errors.Is(err, repository.ErrOrderDetail) || errors.Is(err, repository.ErrOrderAttachment) || errors.Is(err, repository.ErrPostedExpansion) || errors.Is(err, errSubmission) || errors.Is(err, errReceipt) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	for _, prefix := range []string{"全工序外协", "已有分批", "零件已有", "零件下单日期", "投产数量", "零件总金额", "订单总金额", "零件数量或单价", "交货批次", "交货计划", "下料尺寸", "批次", "订单日期", "订单第", "订单单价", "零件交期", "工序计划", "送货节点", "送货日期", "工序名称", "新增工序", "同一工序", "已启用数量", "不能删除", "调整后的末道", "工序不属于", "无法变更", "工序已有"} {
		if strings.HasPrefix(err.Error(), prefix) {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
	}
	if errors.Is(err, repository.ErrDuplicateOrderNumber) {
		c.JSON(409, gin.H{"error": err.Error(), "code": "duplicate_order_number"})
		return
	}
	if errors.Is(err, repository.ErrEmptyOrderNumber) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, repository.ErrOrderScope) {
		c.JSON(404, gin.H{"error": "订单、零件或工序不存在"})
		return
	}
	if errors.Is(err, repository.ErrTimedProcess) || errors.Is(err, repository.ErrCompletionState) || errors.Is(err, repository.ErrDeliveryState) || errors.Is(err, repository.ErrCompletionDate) || errors.Is(err, repository.ErrPostedOrder) || errors.Is(err, repository.ErrPostedQuantity) || errors.Is(err, repository.ErrPostedBasis) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	c.JSON(500, gin.H{"error": "订单保存失败，请重试"})
}

// GetDashboardItems 获取工作看板零件数据
func (h *OrderHandler) GetDashboardItems(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders", "dashboard", "production_dashboard", "overdue", "warning_orders", "imminent_orders", "production_overdue", "production_warning", "production_imminent", "production_delivery", "reconciliation") {
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("pageSize"))

	result, err := h.repo.GetDashboardItems(middleware.GetCorpID(c), page, pageSize)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	var data interface{} = result
	if !canViewOrderAmounts(h.db, c) {
		data = withoutAmounts(data)
	}
	c.JSON(200, gin.H{
		"code": 0,
		"data": data,
	})
}

// GetDashboardStats 获取看板卡片统计数据
func (h *OrderHandler) GetDashboardStats(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders", "dashboard", "production_dashboard", "overdue", "warning_orders", "imminent_orders", "production_overdue", "production_warning", "production_imminent", "production_delivery", "reconciliation") {
		return
	}
	stats, err := h.repo.GetDashboardStats(middleware.GetCorpID(c))
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{
		"code": 0,
		"data": stats,
	})
}

// Drawing is fetched separately from lists and remains scoped to the caller's company.
func (h *OrderHandler) Drawing(c *gin.Context) {
	if !requireModuleAccess(h.db, c, "orders", "production_orders", "dashboard", "production_dashboard", "overdue", "warning_orders", "imminent_orders", "production_overdue", "production_warning", "production_imminent", "production_delivery", "reconciliation") {
		return
	}
	id, err := strconv.ParseInt(c.Param("itemId"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(400, gin.H{"error": "零件编号无效"})
		return
	}
	var item models.OrderItem
	if err = h.db.Select("id,drawing_data").Where("id=? AND corp_id=?", id, middleware.GetCorpID(c)).Take(&item).Error; err != nil {
		c.JSON(404, gin.H{"error": "零件不存在"})
		return
	}
	c.JSON(200, gin.H{"data": gin.H{"drawing_data": item.DrawingData}})
}
