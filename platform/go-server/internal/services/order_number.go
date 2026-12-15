package services

import (
	"fmt"
	"machining-erp/internal/productionflow"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"machining-erp/internal/models"
)

type OrderNumberService struct {
	db *gorm.DB
}

func NewOrderNumberService(db *gorm.DB) *OrderNumberService {
	return &OrderNumberService{db: db}
}

// Generate 生成订单号，格式: YHS-YYYYMMDD-XXX
func (s *OrderNumberService) Generate(corpID int64) (string, error) {
	today := strings.ReplaceAll(productionflow.Today(), "-", "")
	prefix := fmt.Sprintf("YHS-%s-", today)

	var orderNumbers []string
	err := s.db.Model(&models.Order{}).
		Where("corp_id = ? AND order_number LIKE ?", corpID, prefix+"%").
		Pluck("order_number", &orderNumbers).Error
	if err != nil {
		return "", err
	}

	return nextOrderNumber(prefix, orderNumbers), nil
}

func nextOrderNumber(prefix string, orderNumbers []string) string {
	maxSuffix := 0
	for _, orderNumber := range orderNumbers {
		number := strings.ToUpper(strings.TrimSpace(orderNumber))
		if !strings.HasPrefix(number, prefix) {
			continue
		}
		suffix, err := strconv.Atoi(strings.TrimPrefix(number, prefix))
		if err == nil && suffix > maxSuffix {
			maxSuffix = suffix
		}
	}

	return fmt.Sprintf("%s%03d", prefix, maxSuffix+1)
}
