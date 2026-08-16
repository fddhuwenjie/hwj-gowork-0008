package kiln

import "errors"

var (
	ErrKilnNotFound            = errors.New("窑炉不存在")
	ErrBatchNotFound           = errors.New("批次不存在")
	ErrBatchFinished           = errors.New("批次已结束")
	ErrReadingTimeBeforeStart  = errors.New("读数时间早于批次开始时间")
	ErrReadingTimeNotIncreasing = errors.New("读数时间必须严格递增")
	ErrKilnHasRunningBatch     = errors.New("窑炉已有运行中的批次")
	ErrBatchAlreadyClosed      = errors.New("批次已结束不能写入")
	ErrInvalidInput            = errors.New("无效输入")
)
