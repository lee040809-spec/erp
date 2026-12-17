package repository

import (
	"errors"
	"gorm.io/gorm"
	"machining-erp/internal/models"
	"time"
)

// Called only after the order, its parts and active routes have been locked
// and verified. A mode-only edit never rewrites prices, delivery or drawings.
func enableWholeParts(tx *gorm.DB, order models.Order, existing map[int64]models.OrderItem, op OrderUpdateOptions) error {
	ids := op.WholeParts
	now := time.Now()
	var archive []int64
	var events []models.ProcessTimeEvent
	var steps []models.OrderProcess
	protected := errors.New("全工序外协批量设置已取消，选择中有已加工、已跟踪或已有业务记录的零件，请刷新核对")
	for _, id := range ids {
		item, ok := existing[id]
		if !ok || item.CorpID != order.CorpID || item.OrderID != order.ID {
			return ErrOrderScope
		}
		if item.Status != "pending" || item.ScrapQuantity != 0 || deliveredCount(item) != 0 || item.CompletionDate != nil {
			return protected
		}
		delivery := false
		for _, p := range item.Processes {
			if p.Status != "pending" || p.ActualStartAt != nil || p.ActualEndAt != nil || p.OutsourcingFee != 0 || p.Name == models.WholePartStep {
				return protected
			}
			if p.Name == "送货" {
				if delivery {
					return protected
				}
				delivery = true
				continue
			}
			next := p
			next.DeletedAt = gorm.DeletedAt{Time: now, Valid: true}
			archive = append(archive, p.ID)
			events = append(events, processEvent(p, next, op.ActorID, "route", "改为全工序外协，保留原工序历史"))
		}
		steps = append(steps, models.OrderProcess{CorpID: order.CorpID, OrderItemID: id, Name: models.WholePartStep, IsOutsourced: true, Status: "pending"})
		if !delivery {
			steps = append(steps, models.OrderProcess{CorpID: order.CorpID, OrderItemID: id, Name: "送货", Status: "pending", SortOrder: 1})
		}
	}
	// Check all dependencies together, instead of one network round trip per row.
	var conflict int64
	err := tx.Raw(`SELECT COUNT(*) FROM order_items i WHERE i.corp_id=? AND i.order_id=? AND i.id IN ? AND (
  EXISTS(SELECT 1 FROM process_quantity_totals t WHERE t.corp_id=i.corp_id AND t.order_item_id=i.id)
  OR EXISTS(SELECT 1 FROM process_quantity_events q WHERE q.corp_id=i.corp_id AND q.order_item_id=i.id)
  OR EXISTS(SELECT 1 FROM outsourcing_order_lines l WHERE l.corp_id=i.corp_id AND l.order_item_id=i.id)
  OR EXISTS(SELECT 1 FROM outsourcing_dispatches d WHERE d.corp_id=i.corp_id AND d.order_item_id=i.id)
  OR EXISTS(SELECT 1 FROM production_completions c WHERE c.corp_id=i.corp_id AND c.order_item_id=i.id AND c.status='confirmed')
 )`, order.CorpID, order.ID, ids).Scan(&conflict).Error
	if err != nil {
		return err
	}
	if conflict != 0 {
		return protected
	}
	if len(archive) > 0 {
		if err := tx.CreateInBatches(&events, 100).Error; err != nil {
			return err
		}
		changed := tx.Model(&models.OrderProcess{}).Where("corp_id=? AND id IN ?", order.CorpID, archive).Update("deleted_at", now)
		if changed.Error != nil {
			return changed.Error
		}
		if changed.RowsAffected != int64(len(archive)) {
			return ErrOrderConflict
		}
	}
	if err := tx.Model(&models.OrderProcess{}).Where("corp_id=? AND order_item_id IN ? AND name='送货'", order.CorpID, ids).Update("sort_order", 1).Error; err != nil {
		return err
	}
	return tx.CreateInBatches(&steps, 100).Error
}
