package kiln

import (
	"sync"
	"testing"
	"time"
)

// fakeClock 可控时钟
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newFakeClock(start time.Time) *fakeClock {
	return &fakeClock{now: start}
}

func TestCreateBatchConcurrent(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, err := repo.CreateKiln("测试窑炉")
	if err != nil {
		t.Fatalf("创建窑炉失败: %v", err)
	}

	var wg sync.WaitGroup
	results := make([]*Batch, 0)
	var resultsMu sync.Mutex
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			batch, err := repo.CreateBatch(kiln.ID, 1200.0)
			if err == nil {
				resultsMu.Lock()
				results = append(results, batch)
				resultsMu.Unlock()
			}
		}()
	}
	wg.Wait()

	if len(results) != 1 {
		t.Fatalf("期望只有 1 个批次创建成功，实际 %d", len(results))
	}
}

func TestAddReadingTimeValidation(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kiln.ID, 1000.0)

	// 首次读数时间早于批次开始时间（批次开始时间为 fake now，即 2024-01-01 00:00:00）
	earlier := clock.Now().Add(-time.Minute)
	err := repo.AddReading(batch.ID, Reading{Time: earlier, Temperature: 900})
	if err != ErrReadingTimeBeforeStart {
		t.Fatalf("期望 ErrReadingTimeBeforeStart，实际 %v", err)
	}

	// 添加合法读数
	err = repo.AddReading(batch.ID, Reading{Time: clock.Now(), Temperature: 950})
	if err != nil {
		t.Fatalf("添加合法读数失败: %v", err)
	}

	// 相同时间不得递增
	err = repo.AddReading(batch.ID, Reading{Time: clock.Now(), Temperature: 960})
	if err != ErrReadingTimeNotIncreasing {
		t.Fatalf("期望 ErrReadingTimeNotIncreasing，实际 %v", err)
	}

	// 时间倒退
	backward := clock.Now().Add(-time.Second)
	err = repo.AddReading(batch.ID, Reading{Time: backward, Temperature: 970})
	if err != ErrReadingTimeNotIncreasing {
		t.Fatalf("期望 ErrReadingTimeNotIncreasing，实际 %v", err)
	}
}

// TestAddReadingStartBoundary 复现并固化起始边界：批次刚启动时，时间戳恰好等于
// 批次开始时间的首条读数应被接受；开始前的读数与后续非递增读数仍被拒绝。
func TestAddReadingStartBoundary(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kiln.ID, 1000.0)

	// 批次开始时间即 fake now（2024-01-01T00:00:00Z）
	start := batch.StartTime

	// 开始前的读数（首条）仍被拒绝
	if err := repo.AddReading(batch.ID, Reading{Time: start.Add(-time.Minute), Temperature: 900}); err != ErrReadingTimeBeforeStart {
		t.Fatalf("开始前读数应被拒绝（ErrReadingTimeBeforeStart），实际 %v", err)
	}

	// 起始边界：时间戳恰好等于批次开始时间的首条读数应被接受
	if err := repo.AddReading(batch.ID, Reading{Time: start, Temperature: 950}); err != nil {
		t.Fatalf("等于开始时间的首条读数应被接受，实际 %v", err)
	}

	// 稍晚的读数可写入
	if err := repo.AddReading(batch.ID, Reading{Time: start.Add(time.Minute), Temperature: 960}); err != nil {
		t.Fatalf("稍晚读数应可写入，实际 %v", err)
	}

	// 后续非递增（相同时间）仍被拒绝
	if err := repo.AddReading(batch.ID, Reading{Time: start.Add(time.Minute), Temperature: 970}); err != ErrReadingTimeNotIncreasing {
		t.Fatalf("相同时间非递增应被拒绝（ErrReadingTimeNotIncreasing），实际 %v", err)
	}

	// 后续时间倒退仍被拒绝
	if err := repo.AddReading(batch.ID, Reading{Time: start, Temperature: 980}); err != ErrReadingTimeNotIncreasing {
		t.Fatalf("时间倒退应被拒绝（ErrReadingTimeNotIncreasing），实际 %v", err)
	}
}

func TestOverTempSummaryAndEndBoundary(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kiln.ID, 1000.0)

	// 添加读数序列：低于上限、超温、超温、低于、超温、低于
	readings := []Reading{
		{Time: clock.Now(), Temperature: 900},
		{Time: clock.Now().Add(1 * time.Minute), Temperature: 1050},
		{Time: clock.Now().Add(2 * time.Minute), Temperature: 1100},
		{Time: clock.Now().Add(3 * time.Minute), Temperature: 950},
		{Time: clock.Now().Add(4 * time.Minute), Temperature: 1200},
		{Time: clock.Now().Add(5 * time.Minute), Temperature: 980},
	}
	for _, r := range readings {
		if err := repo.AddReading(batch.ID, r); err != nil {
			t.Fatalf("添加读数失败: %v", err)
		}
	}

	// 结束前查询摘要（运行中，实时计算）
	summaryRunning, err := repo.GetBatchSummary(batch.ID)
	if err != nil {
		t.Fatalf("运行中查询摘要失败: %v", err)
	}
	if summaryRunning.PeakTemperature != 1200.0 {
		t.Fatalf("期望峰值 1200，实际 %f", summaryRunning.PeakTemperature)
	}
	if len(summaryRunning.OverTempIntervals) != 2 {
		t.Fatalf("期望 2 个超温区间，实际 %d", len(summaryRunning.OverTempIntervals))
	}

	// 结束批次
	endTime := clock.Now().Add(6 * time.Minute)
	clock.Advance(6 * time.Minute)
	summary, err := repo.EndBatch(batch.ID)
	if err != nil {
		t.Fatalf("结束批次失败: %v", err)
	}
	if summary.PeakTemperature != 1200.0 {
		t.Fatalf("期望峰值 1200，实际 %f", summary.PeakTemperature)
	}
	if len(summary.OverTempIntervals) != 2 {
		t.Fatalf("期望 2 个超温区间，实际 %d", len(summary.OverTempIntervals))
	}

	// 检查批次状态和结束时间
	b, _ := repo.GetBatch(batch.ID)
	if b.Status != StatusFinished {
		t.Fatalf("期望批次状态 finished，实际 %v", b.Status)
	}
	if b.EndTime == nil || !b.EndTime.Equal(endTime) {
		t.Fatalf("结束时间不正确")
	}

	// 结束后尝试添加读数应报错
	err = repo.AddReading(batch.ID, Reading{Time: clock.Now().Add(7 * time.Minute), Temperature: 1000})
	if err != ErrBatchAlreadyClosed {
		t.Fatalf("期望 ErrBatchAlreadyClosed，实际 %v", err)
	}

	// 再次结束应报错
	_, err = repo.EndBatch(batch.ID)
	if err != ErrBatchFinished {
		t.Fatalf("期望 ErrBatchFinished，实际 %v", err)
	}
}

func TestEndBatchEmptyReadings(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kiln.ID, 1000.0)

	summary, err := repo.EndBatch(batch.ID)
	if err != nil {
		t.Fatalf("结束空读数批次失败: %v", err)
	}
	if summary.PeakTemperature != 0.0 {
		t.Fatalf("空读数峰值应为 0，实际 %f", summary.PeakTemperature)
	}
	if len(summary.OverTempIntervals) != 0 {
		t.Fatalf("空读数超温区间应为空，实际 %d", len(summary.OverTempIntervals))
	}
}

func TestRunningBatchPerKiln(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln1, _ := repo.CreateKiln("窑炉1")
	kiln2, _ := repo.CreateKiln("窑炉2")

	_, err := repo.CreateBatch(kiln1.ID, 1000)
	if err != nil {
		t.Fatalf("创建批次失败: %v", err)
	}
	// 同一窑炉再次创建应失败
	_, err = repo.CreateBatch(kiln1.ID, 1100)
	if err != ErrKilnHasRunningBatch {
		t.Fatalf("期望 ErrKilnHasRunningBatch，实际 %v", err)
	}
	// 不同窑炉可以创建
	_, err = repo.CreateBatch(kiln2.ID, 1000)
	if err != nil {
		t.Fatalf("不同窑炉创建批次失败: %v", err)
	}
}
