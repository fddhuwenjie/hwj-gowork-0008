package kiln

import "time"

// Kiln 窑炉
type Kiln struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Reading 温度读数
type Reading struct {
	Time        time.Time `json:"time"`
	Temperature float64   `json:"temperature"`
}

// Interval 超温区间
type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Summary 批次统计摘要
type Summary struct {
	PeakTemperature  float64    `json:"peak_temperature"`
	OverTempIntervals []Interval `json:"over_temp_intervals"`
}

// BatchStatus 批次状态
type BatchStatus string

const (
	StatusRunning  BatchStatus = "running"
	StatusFinished BatchStatus = "finished"
)

// Batch 烧成批次
type Batch struct {
	ID            string       `json:"id"`
	KilnID        string       `json:"kiln_id"`
	StartTime     time.Time    `json:"start_time"`
	EndTime       *time.Time   `json:"end_time,omitempty"`
	Readings      []Reading    `json:"readings"`
	SetpointLimit float64      `json:"setpoint_limit"`
	Status        BatchStatus  `json:"status"`
	Summary       *Summary     `json:"summary,omitempty"`
}
