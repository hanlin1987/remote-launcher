//go:build windows

package brightness

import "testing"

func TestApplyCurveMonotonic(t *testing.T) {
	for _, v := range []int{0, 25, 50, 75, 100} {
		var r gammaRamp
		applyCurve(&r, v)
		for i := 1; i < 256; i++ {
			if r.Red[i] < r.Red[i-1] {
				t.Fatalf("v=%d: ramp 非单调在 i=%d (%d < %d)", v, i, r.Red[i], r.Red[i-1])
			}
		}
	}
}

func TestApplyCurveBrightnessOrder(t *testing.T) {
	// 同一亮度索引下，亮度越高 ramp 值应越大（画面越亮）。
	idx := 128
	var values []uint16
	for _, v := range []int{0, 25, 50, 75, 100} {
		var r gammaRamp
		applyCurve(&r, v)
		values = append(values, r.Red[idx])
	}
	for i := 1; i < len(values); i++ {
		if values[i] <= values[i-1] {
			t.Fatalf("亮度递增但 ramp 未递增: %v", values)
		}
	}
	t.Logf("i=%d 各亮度 ramp 值: %v", idx, values)
}

func TestClamp(t *testing.T) {
	cases := map[int]int{-5: 0, 0: 0, 50: 50, 100: 100, 150: 100}
	for in, want := range cases {
		if got := clamp(in); got != want {
			t.Fatalf("clamp(%d)=%d, want %d", in, got, want)
		}
	}
}

func TestGammaSetterProbe(t *testing.T) {
	g := newGammaSetter()
	if !g.probe() {
		// 无头/远程会话/无显示驱动的机器拿不到有效 DC，属正常情况。
		t.Skip("本机无可用的显示设备 DC，跳过 Gamma 探测测试")
	}
	if _, err := g.get(); err != nil {
		t.Fatalf("probe 成功后读取 ramp 却失败: %v", err)
	}
}
