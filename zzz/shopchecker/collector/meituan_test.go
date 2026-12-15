package collector

import "testing"

func TestExtractMeituanURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://www.meituan.com/deal/123456.html", "https://www.meituan.com/deal/123456.html"},
		{"【美团团购】https://i.meituan.com/deal/9988.html 超值双人餐", "https://i.meituan.com/deal/9988.html"},
		{"https://hotel.meituan.com/123456/", "https://hotel.meituan.com/123456/"},
		{"https://www.jd.com/item/1.html", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := extractMeituanURL(c.in); got != c.want {
			t.Errorf("extractMeituanURL(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestParseMeituanTarget(t *testing.T) {
	cases := []struct {
		url        string
		defaultK   string
		wantKind   string
		wantID     string
		wantCanon  string
	}{
		{"https://www.meituan.com/deal/123456.html", meituanKindGroupBuy, meituanKindGroupBuy, "123456", "https://www.meituan.com/deal/123456.html"},
		{"https://i.meituan.com/meishi/8899/", "meituan", meituanKindGroupBuy, "8899", "https://www.meituan.com/deal/8899.html"},
		{"https://www.meituan.com/deal/123.html?dealId=123", "meituan_groupbuy", meituanKindGroupBuy, "123", "https://www.meituan.com/deal/123.html"},
		{"https://hotel.meituan.com/654321/", meituanKindHotel, meituanKindHotel, "654321", "https://hotel.meituan.com/654321/"},
		{"https://i.meituan.com/hotel/7788", meituanKindGroupBuy, meituanKindHotel, "7788", "https://hotel.meituan.com/7788/"},
		{"https://www.meituan.com/deal/111.html", meituanKindHotel, meituanKindGroupBuy, "111", "https://www.meituan.com/deal/111.html"},
	}
	for _, c := range cases {
		kind, id, canonical := parseMeituanTarget(c.url, c.defaultK)
		if kind != c.wantKind || id != c.wantID || canonical != c.wantCanon {
			t.Errorf("parseMeituanTarget(%q,%q)=(%q,%q,%q) want (%q,%q,%q)",
				c.url, c.defaultK, kind, id, canonical, c.wantKind, c.wantID, c.wantCanon)
		}
	}
}

func TestExtractMeituanPriceGroupBuy(t *testing.T) {
	cases := []struct {
		name      string
		html      string
		wantPrice float64
		wantOrig  float64
	}{
		{"dealPrice JSON", `{"dealTitle":"双人餐","dealPrice":"88.5","marketPrice":"128"}`, 88.5, 128},
		{"price JSON number", `"price":39.9,"originalPrice":59.0`, 39.9, 59},
		{"priceInCents", `"priceInCents":9900,"originalPrice":129`, 99, 129},
		{"meta itemprop", `<meta itemprop="price" content="66.60">`, 66.6, 0},
		{"label text", `<div>团购价 <span>¥</span>45.8</div><div>门市价 68</div>`, 45.8, 0},
		{"no price", `<html>暂无报价</html>`, 0, 0},
		{"original lower ignored", `"dealPrice":"100","originalPrice":"50"`, 100, 0},
	}
	for _, c := range cases {
		price, orig := extractMeituanPrice(c.html, meituanKindGroupBuy)
		if price != c.wantPrice || orig != c.wantOrig {
			t.Errorf("%s: got (%v,%v) want (%v,%v)", c.name, price, orig, c.wantPrice, c.wantOrig)
		}
	}
}

func TestExtractMeituanPriceHotel(t *testing.T) {
	html := `{"hotelName":"测试酒店","lowestPrice":"299","marketPrice":"499","roomPrice":"350"}`
	price, orig := extractMeituanPrice(html, meituanKindHotel)
	if price != 299 || orig != 499 {
		t.Fatalf("hotel price=(%v,%v) want (299,499)", price, orig)
	}
	htmlLabel := `<div>起价 ¥<b>268</b> 起</div><div>原价 ¥368</div>`
	price, _ = extractMeituanPrice(htmlLabel, meituanKindHotel)
	if price != 268 {
		t.Fatalf("hotel label price=%v want 268", price)
	}
}

func TestExtractMeituanTitle(t *testing.T) {
	cases := []struct {
		html string
		want string
	}{
		{`<meta property="og:title" content="双人烤肉套餐-美团">`, "双人烤肉套餐"},
		{`<title>商务大床房-美团</title>`, "商务大床房"},
		{`{"dealTitle":"四人火锅套餐"}`, "四人火锅套餐"},
		{`<title>登录-美团</title>`, ""},
	}
	for _, c := range cases {
		if got := extractMeituanTitle(c.html); got != c.want {
			t.Errorf("extractMeituanTitle(%q)=%q want %q", c.html, got, c.want)
		}
	}
}

func TestExtractMeituanStock(t *testing.T) {
	if got := extractMeituanStock(`<div>已售罄</div>`, meituanKindGroupBuy); got != "out_of_stock" {
		t.Errorf("group stock=%q", got)
	}
	if got := extractMeituanStock(`<div>立即抢购</div>`, meituanKindGroupBuy); got != "in_stock" {
		t.Errorf("group stock=%q", got)
	}
	if got := extractMeituanStock(`<div>满房</div>`, meituanKindHotel); got != "out_of_stock" {
		t.Errorf("hotel stock=%q", got)
	}
	if got := extractMeituanStock(`<div>立即预订</div>`, meituanKindHotel); got != "in_stock" {
		t.Errorf("hotel stock=%q", got)
	}
}

func TestIsMeituanLoginRedirect(t *testing.T) {
	cases := []struct {
		url   string
		title string
		want  bool
	}{
		{"https://passport.meituan.com/account/unitivelogin", "", true},
		{"https://www.meituan.com/deal/1.html", "登录", true},
		{"https://www.meituan.com/deal/1.html", "双人餐", false},
	}
	for _, c := range cases {
		if got := isMeituanLoginRedirect(c.url, c.title); got != c.want {
			t.Errorf("isMeituanLoginRedirect(%q,%q)=%v want %v", c.url, c.title, got, c.want)
		}
	}
}

func TestMeituanBrowserProfileShared(t *testing.T) {
	if got := browserProfileName("meituan_hotel"); got != "meituan" {
		t.Errorf("hotel profile=%q want meituan", got)
	}
	if got := browserProfileName("meituan_groupbuy"); got != "meituan" {
		t.Errorf("groupbuy profile=%q want meituan", got)
	}
}
