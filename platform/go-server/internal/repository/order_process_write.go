package repository

import (
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"machining-erp/internal/models"
	"machining-erp/internal/productionflow"
	"machining-erp/pkg/utils"
	"time"
)

// handleProcesses 处理已存在订单项的工序更新逻辑
func handleProcesses(tx *gorm.DB, itemID, corpID int64, processes []models.OrderProcess, actor int64, planProvided map[int64]bool, changes ...RouteChangeOptions) error {
	var change RouteChangeOptions
	if len(changes) > 0 {
		change = changes[0]
	}
	tracked, err := productionflow.Enabled(tx, corpID, itemID)
	if err != nil {
		return err
	}
	// One current read covers all existing steps, including those being archived.
	var stored []models.OrderProcess
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_item_id=? AND corp_id=?", itemID, corpID).Order("sort_order,id").Find(&stored).Error; err != nil {
		return err
	}
	oldProcessIDs := make([]int64, 0, len(stored))
	byID := make(map[int64]models.OrderProcess, len(stored))
	for _, step := range stored {
		oldProcessIDs = append(oldProcessIDs, step.ID)
		byID[step.ID] = step
	}

	// 收集前端传来的工序ID
	newProcessIDs := make(map[int64]bool)
	newProcessNames := make(map[int64]string)
	for _, p := range processes {
		if p.ID != 0 {
			if _, ok := byID[p.ID]; !ok || newProcessIDs[p.ID] {
				return ErrOrderScope
			}
			newProcessIDs[p.ID] = true
			newProcessNames[p.ID] = p.Name
		}
	}

	// Validate deletions before route changes, retaining the original actual-time error.
	for _, oldPID := range oldProcessIDs {
		if !newProcessIDs[oldPID] {
			if err := protectTimedProcess(tx, corpID, oldPID); err != nil && (!change.AllowProcessedChanges || !errors.Is(err, ErrTimedProcess)) {
				return err
			}
		}
	}
	if err := productionflow.GuardRoute(tx, corpID, itemID, processes, change.AllowProcessedChanges); err != nil {
		return err
	}
	// 删除不再存在的工序
	for _, oldPID := range oldProcessIDs {
		if !newProcessIDs[oldPID] {
			previous := byID[oldPID]
			after := previous
			for i, id := range oldProcessIDs {
				if id != oldPID {
					continue
				}
				for _, nextID := range oldProcessIDs[i+1:] {
					if newProcessIDs[nextID] && newProcessNames[nextID] != "送货" {
						anchor := nextID
						after.RetiredBeforeID = &anchor
						break
					}
				}
				break
			}
			after.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
			reason := change.Reason
			if reason == "" {
				reason = "订单编辑移除工序；保留原有工序历史"
			}
			if err := RecordProcessTimeEvent(tx, previous, after, actor, "route", reason); err != nil {
				return err
			}
			if err := tx.Model(&previous).Update("deleted_at", after.DeletedAt.Time).Error; err != nil {
				return err
			}
		}
	}

	// 更新或插入工序
	for j := range processes {
		if err := models.NormalizeCuttingSpec(&processes[j]); err != nil {
			return err
		}
		processes[j].OrderItemID = itemID
		processes[j].CorpID = corpID
		processes[j].SortOrder = j

		if processes[j].ID != 0 {
			previous := byID[processes[j].ID]
			if processes[j].CuttingSpec == nil {
				processes[j].CuttingSpec = previous.CuttingSpec
			}
			if previous.Name == processes[j].Name && previous.SortOrder == j && previous.Status == processes[j].Status && previous.IsOutsourced == processes[j].IsOutsourced && previous.OutsourcingFee == processes[j].OutsourcingFee && models.SameCuttingSpec(previous.CuttingSpec, processes[j].CuttingSpec) && (!planProvided[previous.ID] || (samePlanDate(previous.PlannedStartAt, processes[j].PlannedStartAt) && samePlanDate(previous.PlannedEndAt, processes[j].PlannedEndAt))) {
				continue
			}
			timeFields, err := ApplyProcessTimeTransition(tx, previous, processes[j].Status, actor)
			if err != nil {
				return err
			}
			fields := map[string]interface{}{"name": processes[j].Name, "is_outsourced": processes[j].IsOutsourced, "outsourcing_fee": processes[j].OutsourcingFee, "status": processes[j].Status, "sort_order": j}
			if processes[j].CuttingSpec != nil {
				fields["cutting_spec"] = *processes[j].CuttingSpec
			}
			for key, value := range timeFields {
				fields[key] = value
			}
			if planProvided[processes[j].ID] {
				beforePlan := previous
				beforePlan.Status = processes[j].Status
				if v, ok := timeFields["actual_start_at"].(time.Time); ok {
					beforePlan.ActualStartAt = &v
				}
				if v, ok := timeFields["actual_end_at"].(time.Time); ok {
					beforePlan.ActualEndAt = &v
				}
				afterPlan := beforePlan
				afterPlan.PlannedStartAt, afterPlan.PlannedEndAt = processes[j].PlannedStartAt, processes[j].PlannedEndAt
				if err := utils.ValidateProcessPlan(afterPlan.PlannedStartAt, afterPlan.PlannedEndAt); err != nil {
					return err
				}
				fields["planned_start_at"], fields["planned_end_at"] = afterPlan.PlannedStartAt, afterPlan.PlannedEndAt
				if err := RecordProcessTimeEvent(tx, beforePlan, afterPlan, actor, "order", "订单编辑调整工序计划日期"); err != nil {
					return err
				}
			}
			if !models.SameCuttingSpec(previous.CuttingSpec, processes[j].CuttingSpec) || previous.Name != processes[j].Name || previous.SortOrder != j || previous.IsOutsourced != processes[j].IsOutsourced {
				after := previous
				after.CuttingSpec = processes[j].CuttingSpec
				after.Name, after.SortOrder, after.IsOutsourced = processes[j].Name, j, processes[j].IsOutsourced
				if err := RecordProcessTimeEvent(tx, previous, after, actor, "route", routeChangeReason(change)); err != nil {
					return err
				}
			}
			// 有ID，执行更新
			if err := tx.Model(&models.OrderProcess{}).Where("id = ? AND order_item_id = ? AND corp_id=?", processes[j].ID, itemID, corpID).Updates(fields).Error; err != nil {
				return err
			}
		} else {
			// 没有ID，插入新工序
			if err := tx.Create(&processes[j]).Error; err != nil {
				return err
			}
		}
	}

	if tracked {
		return productionflow.ReconcileRoute(tx, corpID, itemID)
	}
	return nil
}

func samePlanDate(a, b *time.Time) bool { return a == b || (a != nil && b != nil && a.Equal(*b)) }
