package handlers

import (
	"fmt"
	"machining-erp/internal/models"
	"math"
	"strings"
)

// Apply the same validation before both writes. The server recomputes totals.
func orderRequestItems(input []CreateOrderItemRequest, create bool) ([]models.OrderItem, error) {
	items := make([]models.OrderItem, len(input))
	for i, reqItem := range input {

		reqItem.PartName = strings.TrimSpace(reqItem.PartName)
		if reqItem.PartName == "" {
			return nil, fmt.Errorf("第%d项零件名称不能为空", i+1)
		}
		if reqItem.SupplyMode != "" && reqItem.SupplyMode != "self_purchased" && reqItem.SupplyMode != "customer_supplied" {
			return nil, fmt.Errorf("第%d项材料来源无效", i+1)
		}
		price := floatValue(reqItem.UnitPrice)
		if reqItem.Quantity <= 0 || reqItem.Quantity > math.MaxInt32 || reqItem.ProductionQuantity < 0 || reqItem.ProductionQuantity > math.MaxInt32 ||
			(reqItem.ProductionQuantity > 0 && reqItem.ProductionQuantity < reqItem.Quantity) {
			return nil, fmt.Errorf("第%d项订单数量须为正整数，投产数量不能少于订单数量", i+1)
		}
		if math.IsNaN(price) || math.IsInf(price, 0) || price < 0 || price > 99999999.99 || math.Abs(price*100-math.Round(price*100)) > 0.000002 {
			return nil, fmt.Errorf("第%d项单价请填写0至99999999.99，最多两位小数", i+1)
		}
		if create && reqItem.ID != nil && *reqItem.ID != 0 {
			return nil, fmt.Errorf("第%d项不能复用原零件编号，请使用复制订单", i+1)
		}
		if reqItem.ID == nil || *reqItem.ID == 0 {
			if reqItem.SupplyMode == "" {
				reqItem.SupplyMode = "self_purchased"
			}
			if reqItem.Currency == "" {
				reqItem.Currency = "CNY"
			}
		}
		// 转换工序
		processes := make([]models.OrderProcess, len(reqItem.Processes))
		for j, p := range reqItem.Processes {
			var processID, orderItemID int64
			if p.ID != nil {
				if create && *p.ID != 0 {
					return nil, fmt.Errorf("第%d项不能复用原工序编号", i+1)
				}
				processID = *p.ID
			}
			if p.OrderItemID != nil {
				orderItemID = *p.OrderItemID
			}
			plannedStart, plannedEnd, planErr := p.planDates()
			if planErr != nil {
				return nil, fmt.Errorf("第%d项零件的%s：%s", i+1, p.Name, planErr.Error())
			}
			processes[j] = models.OrderProcess{
				ID:             processID,
				OrderItemID:    orderItemID,
				Name:           p.Name,
				IsOutsourced:   p.IsOutsourced,
				OutsourcingFee: p.OutsourcingFee,
				CuttingSpec:    p.CuttingSpec,
				Status:         p.Status,
				PlannedStartAt: plannedStart,
				PlannedEndAt:   plannedEnd,
			}
		}
		if err := models.ValidateWholePart(processes); err != nil {
			return nil, fmt.Errorf("第%d项：%w", i+1, err)
		}
		var itemID, orderID int64
		if reqItem.ID != nil {
			itemID = *reqItem.ID
		}
		if reqItem.OrderID != nil {
			orderID = *reqItem.OrderID
		}
		items[i] = models.OrderItem{
			ID:                 itemID,
			OrderID:            orderID,
			PartName:           reqItem.PartName,
			PartNumber:         reqItem.PartNumber,
			ProductionQuantity: reqItem.ProductionQuantity,
			Quantity:           reqItem.Quantity,
			ScrapQuantity:      reqItem.ScrapQuantity,
			UnitPrice:          floatValue(reqItem.UnitPrice),

			Status:              reqItem.Status,
			DrawingData:         reqItem.DrawingData,
			DrawingIDs:          reqItem.DrawingIDs,
			DrawingChangeReason: reqItem.DrawingChangeReason,
			Notes:               reqItem.Notes,
			StartDate:           parseDate(reqItem.StartDate),
			DueDate:             parseDate(reqItem.DueDate),
			DeliveredQty:        intPtr(reqItem.DeliveredQty),
			ToolCost:            reqItem.ToolCost,
			FixtureCost:         reqItem.FixtureCost,
			MaterialCost:        reqItem.MaterialCost,
			OtherCost:           reqItem.OtherCost,
			SupplyMode:          reqItem.SupplyMode,
			Currency:            reqItem.Currency,
			TaxInclusive:        reqItem.TaxInclusive != nil && *reqItem.TaxInclusive,
			ItemNotes:           reqItem.ItemNotes,
			CompletionDate:      parseDate(reqItem.CompletionDate),
			Processes:           processes,
			DeliveryPlan:        reqItem.DeliveryPlan,
		}
	}
	return items, nil
}
