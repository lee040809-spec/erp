package models

import (
	"testing"
	"time"
)

func TestWholePartRoute(t *testing.T) {
	now := time.Now()
	whole := OrderProcess{Name: WholePartStep, IsOutsourced: true, Status: ProcessStatusPending}
	delivery := OrderProcess{Name: "送货"}
	outside := OrderProcess{Name: "车削", IsOutsourced: true}
	if WholePartRoute([]OrderProcess{outside, delivery}) || !WholePartRoute([]OrderProcess{whole, delivery}) {
		t.Fatal("ordinary outsourced steps must stay scheduled")
	}
	for _, steps := range [][]OrderProcess{{whole, delivery}, {outside, delivery}, {whole}} {
		if err := ValidateWholePart(steps); err != nil {
			t.Fatal(err)
		}
	}
	for _, steps := range [][]OrderProcess{{whole, whole}, {outside, whole}, {{Name: WholePartStep}}, {{Name: WholePartStep, IsOutsourced: true, Status: ProcessStatusCompleted}}, {{Name: WholePartStep, IsOutsourced: true, Status: ProcessStatusPending, PlannedEndAt: &now}}} {
		if ValidateWholePart(steps) == nil {
			t.Fatal("mixed or manually scheduled supplier route accepted")
		}
	}
}
