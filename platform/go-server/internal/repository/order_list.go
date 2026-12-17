package repository

import (
	"fmt"
	"gorm.io/gorm"
	"machining-erp/internal/models"
	"machining-erp/internal/productionflow"
	"machining-erp/pkg/database"
	"sort"
	"time"
)

// OrderFilters 订单筛选条件
type OrderFilters struct {
	CorpID       int64
	DueDateStart string
	DueDateEnd   string
	OrderNumber  string
	PartName     string
	PartNumber   string
	CustomerName string
	Priority     string
	Status       string
	Page         int
	PageSize     int
	DateType     string // "overdue" 逾期, "warning" 告警, "near_due" 临期
}

// OrderListResult 订单列表返回结果
type OrderListResult struct {
	Orders []models.Order
	Total  int64
}

func (r *OrderRepository) GetWithFilters(filters OrderFilters) (OrderListResult, error) {
	startTime := time.Now()
	if filters.PageSize <= 0 {
		filters.PageSize = 20
	}
	if filters.PageSize > 100 {
		filters.PageSize = 100
	}
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.Page > 1000000 {
		filters.Page = 1000000
	}

	// 1. 构建基础查询
	baseQuery := r.db.Model(&models.Order{})

	// 按 corpID 过滤
	baseQuery = baseQuery.Where("corp_id = ?", filters.CorpID)

	// 应用订单级别筛选
	if filters.Status == "delivery_ready" {
		baseQuery = baseQuery.Where(deliveryReadyFilter)
	} else if filters.Status != "" {
		baseQuery = baseQuery.Where("status = ?", filters.Status)
	}
	if filters.OrderNumber != "" {
		baseQuery = baseQuery.Where("order_number LIKE ?", "%"+filters.OrderNumber+"%")
	}
	if filters.CustomerName != "" {
		baseQuery = baseQuery.Where("customer_name LIKE ? OR customer_short_name LIKE ?",
			"%"+filters.CustomerName+"%", "%"+filters.CustomerName+"%")
	}
	if filters.Priority != "" {
		baseQuery = baseQuery.Where("priority = ?", filters.Priority)
	}

	// 根据期限类型筛选
	today := productionflow.Today()

	if filters.DateType != "" && filters.DateType != "overdue" {
		baseQuery = baseQuery.Where("status NOT IN ?", []string{"delivered", "completed"})
		ruleType := map[string]string{"near_due": "imminent", "warning": "warning"}[filters.DateType]
		if ruleType == "" {
			baseQuery = baseQuery.Where("1 = 0")
		} else {
			ids, err := r.getOrderIDsByRuleType(int(filters.CorpID), ruleType)
			if err != nil {
				return OrderListResult{}, err
			}
			if len(ids) > 0 {
				baseQuery = baseQuery.Where("id IN ?", ids)
			} else {
				baseQuery = baseQuery.Where("1=0")
			}
		}
	}

	// 如果有零件级别筛选，需要子查询
	if filters.DueDateStart != "" || filters.DueDateEnd != "" || filters.PartNumber != "" || filters.PartName != "" || filters.DateType == "overdue" {
		dueColumn := "due_date"
		subQuery := r.db.Model(&models.OrderItem{}).Select("DISTINCT order_id").Where("corp_id = ?", filters.CorpID)
		if filters.DateType == "overdue" {
			dueColumn = DueSQL
			subQuery = r.db.Table("order_items AS i").Select("DISTINCT i.order_id").
				Joins(DeliveryJoins, filters.CorpID, filters.CorpID, filters.CorpID).
				Where("i.corp_id=? AND "+OverdueSQL, filters.CorpID, today)
		}
		if filters.DueDateStart != "" {
			subQuery = subQuery.Where(dueColumn+" >= ?", filters.DueDateStart)
		}
		if filters.DueDateEnd != "" {
			subQuery = subQuery.Where(dueColumn+" <= ?", filters.DueDateEnd)
		}
		if filters.PartName != "" {
			subQuery = subQuery.Where("part_name LIKE ?", "%"+filters.PartName+"%")
		}
		if filters.PartNumber != "" {
			subQuery = subQuery.Where("part_number LIKE ?", "%"+filters.PartNumber+"%")
		}
		baseQuery = baseQuery.Where("id IN (?)", subQuery)
	}

	var total int64
	var orders []models.Order
	offset := (filters.Page - 1) * filters.PageSize
	err := database.ReadParallel(r.db,
		func(db *gorm.DB) error { return baseQuery.Session(&gorm.Session{}).Count(&total).Error },
		func(db *gorm.DB) error {
			return baseQuery.Session(&gorm.Session{}).Order("start_date DESC, id DESC").Limit(filters.PageSize).Offset(offset).Find(&orders).Error
		},
	)
	if err != nil {
		return OrderListResult{}, err
	}
	if len(orders) == 0 {
		return OrderListResult{Orders: []models.Order{}, Total: total}, nil
	}

	// 收集订单ID
	orderIDs := make([]int64, len(orders))
	for i, o := range orders {
		orderIDs[i] = o.ID
	}

	items, err := loadOrderListItems(r.db, filters.CorpID, orderIDs)
	if err != nil {
		return OrderListResult{}, err
	}
	itemIDs := make([]int64, len(items))
	for i, item := range items {
		itemIDs[i] = item.ID
	}
	var processes []models.OrderProcess
	var summaries map[int64]productionflow.Summary
	var outside map[int64][]models.OutsideTask
	err = database.ReadParallel(r.db,
		func(db *gorm.DB) error {
			if len(itemIDs) == 0 {
				return nil
			}
			return db.Where("order_item_id IN ? AND corp_id=?", itemIDs, filters.CorpID).Order("sort_order ASC").Find(&processes).Error
		},
		func(db *gorm.DB) error {
			var e error
			outside, e = LoadOutsideTasks(db, filters.CorpID, itemIDs)
			return e
		},
		func(db *gorm.DB) error {
			var e error
			summaries, e = productionflow.Summaries(db, filters.CorpID, itemIDs)
			return e
		},
	)
	if err != nil {
		return OrderListResult{}, err
	}
	for n := range items {
		it := &items[n]
		s := summaries[it.ID]
		it.FlowTracking = s.Tracking
		it.DeliveryBatches = s.Batches
		it.NextBatchDueDate = s.NextDueDate
		due := s.NextDueDate
		if len(s.Batches) == 0 && it.DueDate != nil {
			due = it.DueDate.Format("2006-01-02")
		}
		it.DeliveryReview = it.DeliveryGap > 0 && (it.Status == models.OrderStatusDelivered || (it.Status == models.OrderStatusCompleted && it.QualifiedQuantity <= 0) || (len(s.Batches) > 0 && due == ""))
		it.DeliveryOverdue = it.DeliveryGap > 0 && !it.DeliveryReview && due != "" && due < today
		it.OpenOutsourcing = s.OpenOutsourcing
		it.Outside = outside[it.ID]
	}
	// 6. 组装数据
	// 构建工序映射
	processMap := make(map[int64][]models.OrderProcess)
	for _, p := range processes {
		processMap[p.OrderItemID] = append(processMap[p.OrderItemID], p)
	}

	// 构建零件映射
	itemMap := make(map[int64][]models.OrderItem)
	for _, it := range items {
		it.Processes = processMap[it.ID]
		itemMap[it.OrderID] = append(itemMap[it.OrderID], it)
	}

	// 组装订单
	for i := range orders {
		orders[i].Items = itemMap[orders[i].ID]
		sortOrderItemsByDate(orders[i].Items, orders[i].StartDate)
		orders[i].EditToken = orderEditToken(orders[i], orders[i].Items)
	}

	fmt.Printf("[OrderRepo] GetWithFilters total took %v ms\n", time.Since(startTime).Milliseconds())
	return OrderListResult{Orders: orders, Total: total}, nil
}

func (r *OrderRepository) GetAllWithItems() ([]models.Order, error) {
	result, err := r.GetWithFilters(OrderFilters{})
	if err != nil {
		return nil, err
	}
	return result.Orders, nil
}

// Parts use their own business date, falling back only to their parent order.
// Undated parts stay last; IDs make equal dates stable across refreshes.
func sortOrderItemsByDate(items []models.OrderItem, orderDate *time.Time) {
	date := func(item models.OrderItem) *time.Time {
		if item.StartDate != nil {
			return item.StartDate
		}
		return orderDate
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := date(items[i]), date(items[j])
		if a == nil && b != nil {
			return false
		}
		if a != nil && b == nil {
			return true
		}
		if a != nil && b != nil && !a.Equal(*b) {
			return a.After(*b)
		}
		return items[i].ID > items[j].ID
	})
}
