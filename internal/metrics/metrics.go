package metrics

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	windowSeconds = 15 * 60
	trendMinutes  = 15
)

type Collector struct {
	started time.Time
	total   atomic.Int64
	active  atomic.Int64
	mu      sync.Mutex
	slots   map[int64]int64
}

type Snapshot struct {
	TotalQueries   int64        `json:"total_queries"`
	ActiveRequests int64        `json:"active_requests"`
	Load1          float64      `json:"load_1"`
	Load5          float64      `json:"load_5"`
	Load15         float64      `json:"load_15"`
	UptimeSeconds  int64        `json:"uptime_seconds"`
	RequestSeries  []TrendPoint `json:"request_series"`
}

type TrendPoint struct {
	Timestamp int64 `json:"timestamp"`
	Requests  int64 `json:"requests"`
}

func New() *Collector {
	return &Collector{started: time.Now(), slots: make(map[int64]int64)}
}

func (c *Collector) Begin() func() {
	c.total.Add(1)
	c.active.Add(1)
	now := time.Now().Unix()
	c.mu.Lock()
	c.slots[now]++
	if len(c.slots) > (windowSeconds+60)*2 {
		c.prune(now)
	}
	c.mu.Unlock()
	return func() { c.active.Add(-1) }
}

func (c *Collector) Snapshot() Snapshot {
	now := time.Now().Unix()
	c.mu.Lock()
	var one, five, fifteen int64
	for sec, count := range c.slots {
		if sec > now-60 {
			one += count
		}
		if sec > now-5*60 {
			five += count
		}
		if sec > now-windowSeconds {
			fifteen += count
		}
	}
	series := make([]TrendPoint, 0, trendMinutes)
	currentMinute := now - now%60
	for offset := trendMinutes - 1; offset >= 0; offset-- {
		start := currentMinute - int64(offset*60)
		var requests int64
		for sec, count := range c.slots {
			if sec >= start && sec < start+60 {
				requests += count
			}
		}
		series = append(series, TrendPoint{Timestamp: start, Requests: requests})
	}
	c.prune(now)
	c.mu.Unlock()
	return Snapshot{
		TotalQueries:   c.total.Load(),
		ActiveRequests: c.active.Load(),
		Load1:          float64(one),
		Load5:          float64(five) / 5,
		Load15:         float64(fifteen) / 15,
		UptimeSeconds:  int64(time.Since(c.started).Seconds()),
		RequestSeries:  series,
	}
}

func (c *Collector) prune(now int64) {
	cutoff := now - windowSeconds - 60
	for sec := range c.slots {
		if sec < cutoff {
			delete(c.slots, sec)
		}
	}
}
