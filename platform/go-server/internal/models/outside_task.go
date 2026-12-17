package models

type OutsideTask struct {
	ItemID   int64  `json:"-"`
	Supplier string `json:"supplier"`
	Expected string `json:"expected"`
	Stage    string `json:"stage"`
	Qty      int    `json:"qty"`
	Accepted int    `json:"accepted"`
	Waiting  int    `json:"waiting"`
}
