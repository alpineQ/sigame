package main

import "testing"

func TestWinterPack(t *testing.T) {
	for _, tc := range []struct {
		path, title string
		want        bool
	}{
		{"ng.siq", "Отобранный пак", true},
		{"packs/NG2_5.SIQ", "", true},
		{"ng2-3.siq", "", true},
		{"ng-original.siq", "", true},
		{"pack.siq", "Новогодняя игра 2", true},
		{"Новый год.siq", "", true},
		{"ngram.siq", "", false},
		{"pack.siq", "На одной волне", false},
	} {
		if got := isWinterPack(tc.path, tc.title); got != tc.want {
			t.Errorf("isWinterPack(%q, %q) = %t", tc.path, tc.title, got)
		}
	}
}
