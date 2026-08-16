package kiln

import "time"

// Clock 时钟接口，用于注入当前时间
type Clock interface {
	Now() time.Time
}

// RealClock 真实时钟，返回 UTC 时间
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}
