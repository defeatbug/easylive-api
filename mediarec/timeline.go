package mediarec

// rtpTimeline 将 32 位媒体时间戳扩展到从零开始的 64 位时间线。
// 相邻有效包的间隔小于半个时钟周期时，带符号差值可区分自然回绕和迟到的包。
type rtpTimeline struct {
	last    uint32
	started bool
	ticks   uint64
}

func (t *rtpTimeline) advance(ts uint32) bool {
	if t.started {
		delta := int32(ts - t.last)
		if delta <= 0 {
			return false
		}
		t.ticks += uint64(delta)
	}
	t.last, t.started = ts, true
	return true
}
