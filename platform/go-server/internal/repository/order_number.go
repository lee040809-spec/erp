package repository

import (
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"machining-erp/internal/models"
)

var ErrDuplicateOrderNumber = errors.New("该订单号已存在，请核对已有订单或更换编号")
var ErrEmptyOrderNumber = errors.New("订单号不能为空")

func checkOrderNumber(tx *gorm.DB, corpID, excludedID int64, number string) error {
	if number == "" {
		return ErrEmptyOrderNumber
	}
	var count int64
	if err := tx.Model(&models.Order{}).Where("corp_id=? AND order_number=? AND id<>?", corpID, number, excludedID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ErrDuplicateOrderNumber
	}
	return nil
}

// Map only the order-number unique constraint, not other integrity errors.
func orderNumberWriteError(err error) error {
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 && strings.Contains(duplicate.Message, "uq_orders_corp_number") {
		return ErrDuplicateOrderNumber
	}
	return err
}
