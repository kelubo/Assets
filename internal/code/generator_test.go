package code

import (
	"fmt"
	"testing"
)

func TestFormatSeq(t *testing.T) {
	cases := []struct {
		seq  int
		want string
	}{
		{1, "01"}, {9, "09"}, {10, "10"}, {99, "99"}, {100, "100"},
	}
	for _, c := range cases {
		if got := fmt.Sprintf("%02d", c.seq); got != c.want {
			t.Errorf("seq %d: got %s, want %s", c.seq, got, c.want)
		}
	}
}

func TestNeedSecretLevel(t *testing.T) {
	if !NeedSecretLevel("03") {
		t.Fatal("03 档须填 secret_level")
	}
	for _, g := range []string{"00", "01", "02"} {
		if NeedSecretLevel(g) {
			t.Errorf("%s 档不应要求 secret_level", g)
		}
	}
}

func TestValidSecretLevel(t *testing.T) {
	for _, v := range []string{"绝密", "机密", "秘密"} {
		if !ValidSecretLevel(v) {
			t.Errorf("%s 应为合法密级", v)
		}
	}
	for _, v := range []string{"", "涉密", "internal"} {
		if ValidSecretLevel(v) {
			t.Errorf("%q 不应为合法密级", v)
		}
	}
}
