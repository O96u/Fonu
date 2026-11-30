package iplocate

import "testing"

func TestFormatRegionChina(t *testing.T) {
	got := FormatRegion("中国|0|广东省|深圳市|电信")
	want := "中国 · 广东省 · 深圳市"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatRegionBeijingISPInCitySlot(t *testing.T) {
	got := FormatRegion("中国|0|北京市|电信|CN")
	want := "中国 · 北京市"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatRegionForeign(t *testing.T) {
	got := FormatRegion("美国|0|0|0|0")
	if got != "美国" {
		t.Fatalf("got %q", got)
	}
}

func TestFormatRegionUnitedStatesAmazon(t *testing.T) {
	got := FormatRegion("United States|0|California|San Jose|Amazon")
	want := "美国"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	got = FormatRegion("United States|0|0|San Jose|Amazon")
	if got != "美国" {
		t.Fatalf("short got %q want 美国", got)
	}
}

func TestLabelForPrivate(t *testing.T) {
	if label, ok := LabelForPrivate("192.168.1.1"); !ok || label != "内网" {
		t.Fatalf("got %q ok=%v", label, ok)
	}
}

func TestCurrentRegionFields(t *testing.T) {
 r:=regionFromRaw("中国|四川省|成都市|电信|CN")
 if r.Country!="中国"||r.Province!="四川"||r.City!="成都市"||r.Label!="中国 · 四川省 · 成都市"{t.Fatalf("%+v",r)}
 r=regionFromRaw("United States|California|San Jose|Amazon|US")
 if r.Country!="美国"||r.Province!="California"||r.City!="San Jose"||r.Label!="美国"{t.Fatalf("%+v",r)}
}
