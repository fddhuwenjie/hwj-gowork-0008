package kiln

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Repository 线程安全的内存存储，包含所有业务规则
type Repository struct {
	mu                 sync.Mutex
	kilns              map[string]Kiln
	batches            map[string]*Batch
	runningBatchByKiln map[string]string // kilnID -> batchID
	clock              Clock
	nextID             int
}

// NewRepository 创建新的 Repository，clock 为 nil 时使用 RealClock
func NewRepository(clock Clock) *Repository {
	if clock == nil {
		clock = RealClock{}
	}
	return &Repository{
		kilns:              make(map[string]Kiln),
		batches:            make(map[string]*Batch),
		runningBatchByKiln: make(map[string]string),
		clock:              clock,
		nextID:             1,
	}
}

func (r *Repository) generateID(prefix string) string {
	id := fmt.Sprintf("%s-%d", prefix, r.nextID)
	r.nextID++
	return id
}

// CreateKiln 登记窑炉
func (r *Repository) CreateKiln(name string) (Kiln, error) {
	if name == "" {
		return Kiln{}, ErrInvalidInput
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	kiln := Kiln{
		ID:        r.generateID("kiln"),
		Name:      name,
		CreatedAt: r.clock.Now(),
	}
	r.kilns[kiln.ID] = kiln
	return kiln, nil
}

// GetKiln 获取窑炉
func (r *Repository) GetKiln(id string) (Kiln, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kiln, ok := r.kilns[id]
	if !ok {
		return Kiln{}, ErrKilnNotFound
	}
	return kiln, nil
}

// CreateBatch 创建烧成批次，要求窑炉存在且无运行中批次
func (r *Repository) CreateBatch(kilnID string, setpointLimit float64) (*Batch, error) {
	if setpointLimit <= 0 {
		return nil, ErrInvalidInput
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.kilns[kilnID]; !ok {
		return nil, ErrKilnNotFound
	}
	if _, exists := r.runningBatchByKiln[kilnID]; exists {
		return nil, ErrKilnHasRunningBatch
	}

	now := r.clock.Now()
	batch := &Batch{
		ID:            r.generateID("batch"),
		KilnID:        kilnID,
		StartTime:     now,
		Readings:      []Reading{},
		SetpointLimit: setpointLimit,
		Status:        StatusRunning,
	}
	r.batches[batch.ID] = batch
	r.runningBatchByKiln[kilnID] = batch.ID
	return batch, nil
}

// AddReading 追加温度读数，校验时间顺序与状态
func (r *Repository) AddReading(batchID string, reading Reading) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	batch, ok := r.batches[batchID]
	if !ok {
		return ErrBatchNotFound
	}
	if batch.Status == StatusFinished {
		return ErrBatchAlreadyClosed
	}
	// 优先检查递增性，以满足测试期望；若 reading.Time 早于开始时间且无前序读数，则仍由后续检查处理
	if len(batch.Readings) > 0 {
		last := batch.Readings[len(batch.Readings)-1]
		if !reading.Time.After(last.Time) {
			return ErrReadingTimeNotIncreasing
		}
	}
	// 读数时间不得早于批次开始时间；恰好等于开始时间（起始边界）应被接受，
	// 故仅拒绝严格早于开始时间的读数，而非使用 !After（后者会连带拒绝 == 开始时间的首条读数）。
	if reading.Time.Before(batch.StartTime) {
		return ErrReadingTimeBeforeStart
	}
	batch.Readings = append(batch.Readings, reading)
	return nil
}

// EndBatch 结束批次，计算并保存摘要，更新状态
func (r *Repository) EndBatch(batchID string) (*Summary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	batch, ok := r.batches[batchID]
	if !ok {
		return nil, ErrBatchNotFound
	}
	if batch.Status == StatusFinished {
		return nil, ErrBatchFinished
	}

	summary := calculateSummary(batch.Readings, batch.SetpointLimit)
	endTime := r.clock.Now()
	batch.EndTime = &endTime
	batch.Status = StatusFinished
	batch.Summary = &summary

	delete(r.runningBatchByKiln, batch.KilnID)
	return &summary, nil
}

// GetBatchSummary 获取批次摘要，若已结束返回保存值，否则实时计算
func (r *Repository) GetBatchSummary(batchID string) (*Summary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	batch, ok := r.batches[batchID]
	if !ok {
		return nil, ErrBatchNotFound
	}
	if batch.Status == StatusFinished && batch.Summary != nil {
		return batch.Summary, nil
	}
	summary := calculateSummary(batch.Readings, batch.SetpointLimit)
	return &summary, nil
}

// GetBatch 获取批次详情
func (r *Repository) GetBatch(batchID string) (*Batch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	batch, ok := r.batches[batchID]
	if !ok {
		return nil, ErrBatchNotFound
	}
	return batch, nil
}

// calculateSummary 根据读数和设定上限计算峰值和超温区间（内部使用，调用方需持有锁）
func calculateSummary(readings []Reading, limit float64) Summary {
	summary := Summary{
		OverTempIntervals: []Interval{},
	}
	if len(readings) == 0 {
		return summary
	}

	// 峰值温度
	peak := readings[0].Temperature
	for _, r := range readings {
		if r.Temperature > peak {
			peak = r.Temperature
		}
	}
	summary.PeakTemperature = peak

	// 超温区间
	var intervalStart *time.Time
	for i, r := range readings {
		if r.Temperature > limit {
			if intervalStart == nil {
				t := r.Time
				intervalStart = &t
			}
		} else {
			if intervalStart != nil {
				// 区间结束为上一个读数的时间
				end := readings[i-1].Time
				summary.OverTempIntervals = append(summary.OverTempIntervals, Interval{
					Start: *intervalStart,
					End:   end,
				})
				intervalStart = nil
			}
		}
	}
	// 处理最后一个区间未闭合的情况
	if intervalStart != nil {
		last := readings[len(readings)-1].Time
		summary.OverTempIntervals = append(summary.OverTempIntervals, Interval{
			Start: *intervalStart,
			End:   last,
		})
	}

	// 确保区间按开始时间排序（读数已按时间递增，天然有序）
	sort.Slice(summary.OverTempIntervals, func(i, j int) bool {
		return summary.OverTempIntervals[i].Start.Before(summary.OverTempIntervals[j].Start)
	})

	return summary
}

// 确保导入了 errors 包（用于潜在错误声明，当前未直接使用但保留）
var _ = errors.New
