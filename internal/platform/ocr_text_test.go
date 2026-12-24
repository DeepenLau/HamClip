package platform

import "testing"

func TestJoinCJKDropsOnlyTheSpacesBetweenCharacters(t *testing.T) {
	for in, want := range map[string]string{
		"你 好 ， 世 界":          "你好，世界",
		"用 Go 写 的 程 序":       "用 Go 写的程序",
		"hello world\n第 二 行": "hello world\n第二行",
	} {
		if got := joinCJK(in); got != want {
			t.Errorf("joinCJK(%q) = %q, want %q", in, got, want)
		}
	}
}
