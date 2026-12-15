package services

import "testing"

func TestOrderNumberSuffix(t *testing.T) {
	prefix := "YHS-20261215-"
	if nextOrderNumber(prefix, nil) != prefix+"001" || nextOrderNumber(prefix, []string{prefix + "002", "yhs-20261215-999", prefix + "B", "YHS-20261214-2000"}) != prefix+"1000" {
		t.Fatal("number selection")
	}
}
