package models

import "errors"

// WholePartStep is a single supplier handoff for a finished part. It keeps
// existing dispatch/return foreign keys without scheduling supplier operations.
const WholePartStep = "全工序外协（成品）"

func WholePartRoute(steps []OrderProcess) bool {
	for _, p := range steps {
		if p.Name == WholePartStep && p.IsOutsourced {
			return true
		}
	}
	return false
}

func ValidateWholePart(steps []OrderProcess) error {
	count, whole := 0, false
	for _, p := range steps {
		if p.Name == "送货" {
			continue
		}
		count++
		if p.Name != WholePartStep {
			continue
		}
		whole = true
		if !p.IsOutsourced || p.PlannedStartAt != nil || p.PlannedEndAt != nil || p.ActualStartAt != nil || p.ActualEndAt != nil || p.ID == 0 && p.Status != ProcessStatusPending {
			return errors.New("全工序外协不填写工序日期或手工进度，请通过外协发出与回厂登记")
		}
	}
	if whole && count != 1 {
		return errors.New("全工序外协不能同时设置其他加工工序")
	}
	return nil
}
