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

func TestReadingAtSetpointIsNotOverTemperature(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kiln.ID, 1000)
	if err := repo.AddReading(batch.ID, Reading{Time: clock.Now(), Temperature: 1000}); err != nil {
		t.Fatalf("添加读数失败: %v", err)
	}
	summary, err := repo.GetBatchSummary(batch.ID)
	if err != nil {
		t.Fatalf("查询摘要失败: %v", err)
	}
	if len(summary.OverTempIntervals) != 0 {
		t.Fatalf("等于设定上限不应形成超温区间: %+v", summary.OverTempIntervals)
	}
}

// TestOverTempClassificationBoundary 确认超温分类的三类边界：
//   - 严格低于上限：不超温
//   - 恰好等于上限：不超温（等值边界，曾因 >= 被误判）
//   - 严格高于上限：超温
//
// 读数序列（上限 1000）：低于 980、等于 1000、高于 1050、等于 1000、低于 970。
// 期望仅 1050 形成单个超温区间，两侧的等值读数不并入区间。
func TestOverTempClassificationBoundary(t *testing.T) {
	clock := newFakeClock(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := NewRepository(clock)
	kiln, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kiln.ID, 1000.0)

	base := clock.Now()
	readings := []Reading{
		{Time: base.Add(0 * time.Minute), Temperature: 980},  // 低于上限
		{Time: base.Add(1 * time.Minute), Temperature: 1000}, // 等于上限
		{Time: base.Add(2 * time.Minute), Temperature: 1050}, // 高于上限
		{Time: base.Add(3 * time.Minute), Temperature: 1000}, // 等于上限
		{Time: base.Add(4 * time.Minute), Temperature: 970},  // 低于上限
	}
	for _, r := range readings {
		if err := repo.AddReading(batch.ID, r); err != nil {
			t.Fatalf("添加读数失败: %v", err)
		}
	}

	summary, err := repo.GetBatchSummary(batch.ID)
	if err != nil {
		t.Fatalf("查询摘要失败: %v", err)
	}

	// 峰值取最高读数
	if summary.PeakTemperature != 1050.0 {
		t.Fatalf("期望峰值 1050，实际 %f", summary.PeakTemperature)
	}

	// 仅 1050 形成单一超温区间 [2min, 2min]
	if len(summary.OverTempIntervals) != 1 {
		t.Fatalf("期望 1 个超温区间（仅 1050），实际 %d: %+v", len(summary.OverTempIntervals), summary.OverTempIntervals)
	}
	interval := summary.OverTempIntervals[0]
	if !interval.Start.Equal(base.Add(2*time.Minute)) || !interval.End.Equal(base.Add(2*time.Minute)) {
		t.Fatalf("超温区间应为 [2min, 2min]，实际 [%v, %v]", interval.Start, interval.End)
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
