package sfu

import (
	"testing"
	"time"

	"easylive-api/protocol"
	"github.com/pion/rtcp"
)

// TestRequestKeyframeThrottle 验证"订阅端要求关键帧"的限流。
//
// 为什么这件事必须测：关键帧体积远大于普通帧，如果每个订阅端的 PLI 都无脑转发，
// N 个订阅者（或一个坏客户端刷 PLI）就能把发布端逼成"一直在编关键帧"——
// 为了救一个人把所有人的画质都拖下去。限流是这条链路的保险丝。
func TestRequestKeyframeThrottle(t *testing.T) {
	before, beforeSuppressed := FrameRequestStats()

	tr := &PublishedTrack{}
	// 没有 pubPC/remote 时 RequestKeyframe 会安全返回（不 panic），
	// 但限流状态与计数照常推进，正好用来单测限流语义。
	if tr.RequestKeyframeThrottled() != true {
		t.Fatal("第一次请求应当放行")
	}
	for i := 0; i < 5; i++ {
		if tr.RequestKeyframeThrottled() {
			t.Fatalf("限流窗口内的第 %d 次请求应当被压掉", i+2)
		}
	}
	if got := tr.lastPLINs.Load(); got == 0 {
		t.Fatal("限流时间戳应当被写入")
	}

	// 人为把时间戳拨回窗口之前，应当重新放行
	tr.lastPLINs.Store(time.Now().Add(-2 * keyframeInterval).UnixNano())
	if !tr.RequestKeyframeThrottled() {
		t.Fatal("超出限流窗口后应当重新放行")
	}

	after, afterSuppressed := FrameRequestStats()
	if after-before != 2 {
		t.Fatalf("转发计数应为 2，实际 %d", after-before)
	}
	if afterSuppressed-beforeSuppressed != 5 {
		t.Fatalf("压掉计数应为 5，实际 %d", afterSuppressed-beforeSuppressed)
	}
}

// 反馈只影响所属 sender 的发布轨。不同连接即使使用相同 SSRC 也互不干扰。
func TestKeyframeFeedbackUsesSubscription(t *testing.T) {
	first := &subSender{track: &PublishedTrack{info: &protocol.TrackInfo{ID: "first"}}}
	second := &subSender{track: &PublishedTrack{info: &protocol.TrackInfo{ID: "second"}}}
	const outgoing = 4242424242
	pli, err := (&rtcp.PictureLossIndication{SenderSSRC: 1, MediaSSRC: outgoing}).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	first.forwardKeyframeRequest(pli)
	first.ssrc.Store(123)
	first.forwardKeyframeRequest(pli)
	first.forwardKeyframeRequest([]byte{0xff, 0, 1})
	if first.track.lastPLINs.Load() != 0 {
		t.Fatal("unbound, unrelated or malformed feedback was forwarded")
	}

	first.ssrc.Store(outgoing)
	second.ssrc.Store(outgoing)
	first.forwardKeyframeRequest(pli)
	if first.track.lastPLINs.Load() == 0 || second.track.lastPLINs.Load() != 0 {
		t.Fatal("PLI routed to wrong subscription")
	}
	fir, err := (&rtcp.FullIntraRequest{SenderSSRC: 2, FIR: []rtcp.FIREntry{{SSRC: outgoing, SequenceNumber: 1}}}).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	second.forwardKeyframeRequest(fir)
	if second.track.lastPLINs.Load() == 0 {
		t.Fatal("FIR target ignored")
	}
}
