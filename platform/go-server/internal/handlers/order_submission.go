package handlers

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"machining-erp/internal/models"
	"machining-erp/internal/productionflow"
	"machining-erp/internal/repository"
	"machining-erp/internal/services"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Serializes number allocation, create, rename and replay on this local server.
// Other servers still need the company/number database unique constraint.
var orderWriters [64]sync.Mutex

func lockWriter(corp int64) func() {
	m := &orderWriters[uint64(corp)%uint64(len(orderWriters))]
	m.Lock()
	return m.Unlock
}

var errSubmission = errors.New("上次提交结果需要核对，请先按订单号查询，勿重复建单")
var errReceipt = errors.New("本机无法保存防重记录，本次建单已取消，请检查后台数据目录")

type orderReceipt struct {
	Digest  string
	OrderID int64
}

func localReceipt(corp, actor int64, req CreateOrderRequest) (string, string, error) {
	if !productionflow.RequestID(req.RequestID) {
		return "", "", errors.New("缺少有效的提交标识，请重新打开新建订单")
	}
	data, err := json.Marshal(req)
	if err != nil {
		return "", "", err
	}
	key := fmt.Sprintf("%s/%s/%d/%d/%s", os.Getenv("MYSQL_HOST"), os.Getenv("MYSQL_DATABASE"), corp, actor, req.RequestID)
	return filepath.Join("data", "order-requests", fmt.Sprintf("%x.json", sha256.Sum256([]byte(key)))), fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// Write and fsync the assigned ID before committing. On an ambiguous commit
// only return a matching, persisted ID. Never try a second insert blindly.
func writeReceipt(path, digest string, id int64) error {
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return errReceipt
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errReceipt
	}
	e = json.NewEncoder(f).Encode(orderReceipt{digest, id})
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return errReceipt
	}
	return nil
}

func (h *OrderHandler) submitOrder(req CreateOrderRequest, o *models.Order, items []models.OrderItem, actor int64) (int64, error) {
	defer lockWriter(o.CorpID)()
	var receipt func(int64) error
	if req.RequestID != "" {
		path, hash, e := localReceipt(o.CorpID, actor, req)
		if e != nil {
			return 0, e
		}
		data, e := os.ReadFile(path)
		if e == nil {
			var saved orderReceipt
			if json.Unmarshal(data, &saved) != nil || saved.OrderID <= 0 || saved.Digest != hash {
				return 0, errSubmission
			}
			stored, err := h.repo.GetByIDForCorp(saved.OrderID, o.CorpID)
			if err != nil {
				return 0, errSubmission
			}
			o.OrderNumber = stored.OrderNumber
			return stored.ID, nil
		}
		if !os.IsNotExist(e) {
			return 0, errReceipt
		}
		receipt = func(id int64) error { return writeReceipt(path, hash, id) }
	}
	auto := strings.TrimSpace(req.OrderNumber) == ""
	for attempt := 0; attempt < 5; attempt++ {
		if auto {
			svc := h.orderNumSvc
			if svc == nil {
				svc = services.NewOrderNumberService(h.db)
			}
			number, err := svc.Generate(o.CorpID)
			if err != nil {
				return 0, err
			}
			o.OrderNumber = number
		}
		id, err := h.repo.CreateWithReceipt(o, items, actor, receipt)
		if !auto || !errors.Is(err, repository.ErrDuplicateOrderNumber) {
			return id, err
		}
	}
	return 0, repository.ErrDuplicateOrderNumber
}
