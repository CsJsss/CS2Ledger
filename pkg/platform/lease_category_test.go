package platform

import "testing"

func TestLeaseCategory(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"蝴蝶刀（★） | 虎牙", "knife"},
		{"爪子刀（★） | 渐变之色", "knife"},
		{"M9 刺刀（★） | 多普勒", "knife"},
		{"运动手套（★） | 交运", "gloves"},
		{"驾驶手套（★） | 王蛇", "gloves"},
		{"高级探员 | 克利夫指挥官", "agent"},
		{"特级探员 | 一号·米拉", "agent"},
		{"AK-47 | 红线", "rifle"},
		{"AK-47（StatTrak™） | 红线", "rifle"},
		{"M4A4 | 咆哮", "rifle"},
		{"M4A1-S | 印花集", "rifle"},
		{"AWP | 二西莫夫", "rifle"},
		{"沙漠之鹰 | 印花集", "unknown"},
		{"格洛克 18 型 | 水灵", "unknown"},
		{"探员徽章（探员徽章不是饰品）", "unknown"},
		// 皮肤名或自由后缀不得通过子串命中
		{"AK-47 | 蝴蝶刀涂装", "rifle"},
		{"蝴蝶刀 | AK-47 纪念款", "knife"},
	}
	for _, tc := range cases {
		if got := LeaseCategory(tc.name); got != tc.want {
			t.Errorf("LeaseCategory(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}
