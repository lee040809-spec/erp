package handlers

import (
	"github.com/gin-gonic/gin"
	"machining-erp/internal/middleware"
	"machining-erp/pkg/response"
	"time"
)

// Uses the same order date fallback and company boundary as loadOrderMonthAmounts.
// No delivery/completion requirement: pending pricing batches are a different metric.
func (h *ProductionFinanceHandler) UnpricedItems(c *gin.Context) {
	if !h.requireFinanceAccess(c) {
		return
	}
	start, err := time.Parse("2006-01", c.Query("month"))
	if err != nil {
		response.BadRequest(c, response.CodeInvalidRequest, "请选择统计月份")
		return
	}
	_, size, offset := boundedPage(c, 20)
	rows := []struct {
		ID          int64  `json:"id"`
		OrderNumber string `json:"order_number"`
		Customer    string `json:"customer"`
		PartName    string `json:"part_name"`
		PartNumber  string `json:"part_number"`
		Quantity    int    `json:"quantity"`
	}{}
	err = h.db.WithContext(c.Request.Context()).Raw(`SELECT i.id,o.order_number,COALESCE(NULLIF(o.customer_short_name,''),o.customer_name,'') AS customer,
 i.part_name,COALESCE(i.part_number,'') AS part_number,i.quantity
 FROM order_items i JOIN orders o ON o.id=i.order_id AND o.corp_id=i.corp_id
 WHERE i.corp_id=? AND COALESCE(i.unit_price,0)=0 AND COALESCE(i.start_date,o.start_date)>=? AND COALESCE(i.start_date,o.start_date)<?
 ORDER BY COALESCE(i.start_date,o.start_date) DESC,i.id DESC LIMIT ? OFFSET ?`, middleware.GetCorpID(c), start.Format("2006-01-02"), start.AddDate(0, 1, 0).Format("2006-01-02"), size+1, offset).Scan(&rows).Error
	if err != nil {
		response.InternalError(c, response.CodeInternal, "读取未定价零件失败")
		return
	}
	items, more := trimPage(rows, size)
	response.Success(c, gin.H{"items": items, "has_more": more, "can_price": hasModuleAccess(h.db, c, "orders")})
}
