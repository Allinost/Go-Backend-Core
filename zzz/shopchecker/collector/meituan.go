package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/zzz/login3rd"
	"github.com/Allinost/go-backend-core/zzz/login3rd/provider"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

const (
	meituanMobileUA        = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1"
	meituanDesktopUA       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
	meituanRequestInterval = 8 * time.Second

	meituanKindGroupBuy = "groupbuy"
	meituanKindHotel    = "hotel"
)

// MeituanCollector 美团价格采集器：支持团购套餐与酒店房型。
// 采集路径：URL/ID 解析 → HTTP 页面解析 → 浏览器渲染（注入 login3rd 美团会话）。
type MeituanCollector struct {
	client      *http.Client
	browserPath string
	remoteURL   string
	platformID  string
	mu          sync.Mutex
	lastRequest time.Time
}

func NewMeituanCollector() *MeituanCollector {
	return newMeituanCollector("meituan")
}

func NewMeituanHotelCollector() *MeituanCollector {
	return newMeituanCollector("meituan_hotel")
}

func NewMeituanGroupBuyCollector() *MeituanCollector {
	return newMeituanCollector("meituan_groupbuy")
}

func newMeituanCollector(platformID string) *MeituanCollector {
	return &MeituanCollector{
		client: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
		browserPath: findBrowser(),
		remoteURL:   os.Getenv("CHROME_REMOTE_URL"),
		platformID:  platformID,
	}
}

func (c *MeituanCollector) Platform() string { return c.platformID }

func (c *MeituanCollector) defaultKind() string {
	if c.platformID == "meituan_hotel" {
		return meituanKindHotel
	}
	return meituanKindGroupBuy
}

func (c *MeituanCollector) FetchPrice(ctx context.Context, rawInput string) (*PriceResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.lastRequest.IsZero() {
		if wait := meituanRequestInterval - time.Since(c.lastRequest); wait > 0 {
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	c.lastRequest = time.Now()

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	rawURL := extractMeituanURL(rawInput)
	if rawURL == "" {
		return nil, fmt.Errorf("meituan: 无法从输入中识别美团 URL")
	}
	kind, itemID, canonicalURL := c.resolveTarget(ctx, rawURL)
	if canonicalURL == "" {
		return nil, fmt.Errorf("meituan: 无法解析美团商品或酒店 URL")
	}
	_ = itemID

	sessionCookie := sessionCookieHeader(c.getSessionCookies(ctx))
	httpResult := c.fetchPageHTTP(ctx, canonicalURL, kind, sessionCookie)
	if httpResult != nil && httpResult.CurrentPrice > 0 && httpResult.Title != "" {
		httpResult.ProductURL = canonicalURL
		return httpResult, nil
	}

	result, err := c.fetchPriceBrowser(ctx, canonicalURL, kind)
	if err != nil {
		loginErr := strings.Contains(err.Error(), "需要登录") || strings.Contains(err.Error(), "登录/风险")
		if httpResult != nil && httpResult.CurrentPrice > 0 && !(sessionCookie != "" && loginErr) {
			httpResult.ProductURL = canonicalURL
			return httpResult, nil
		}
		return nil, fmt.Errorf("meituan: %v (%s)", err, canonicalURL)
	}
	if result.ProductURL == "" {
		result.ProductURL = canonicalURL
	}
	return result, nil
}

// ---------- URL / 类型解析 ----------

var (
	meituanURLInTextRe = regexp.MustCompile(`https?://[^\s"'<>「」【】，。；）)]+`)
	meituanDealIDRe    = regexp.MustCompile(`(?i)/(?:deal|meishi|group)/(\d+)(?:\.html|/|$)`)
	meituanDealQueryRe = regexp.MustCompile(`(?i)[?&](?:dealId|deal_id|groupId|group_id)=(\d+)`)
	meituanHotelIDRe   = regexp.MustCompile(`(?i)/(?:hotel|jiudian)/(\d+)(?:/|\.html|$)`)
	meituanHotelQuery  = regexp.MustCompile(`(?i)[?&](?:hotelId|hotel_id|poiId|poi_id)=(\d+)`)
)

// extractMeituanURL 从分享文本中提取首个美团 URL。
func extractMeituanURL(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	for _, candidate := range meituanURLInTextRe.FindAllString(input, -1) {
		candidate = strings.TrimRight(candidate, ",.;）)")
		lower := strings.ToLower(candidate)
		if strings.Contains(lower, "meituan.com") || strings.Contains(lower, "meituan.net") || strings.Contains(lower, "mt.cn") {
			return candidate
		}
	}
	if !strings.Contains(input, " ") && (strings.Contains(input, "meituan.com") || strings.Contains(input, "mt.cn")) {
		return input
	}
	return ""
}

// detectMeituanKind 根据 URL 与平台默认类型判断是团购还是酒店。
func detectMeituanKind(rawURL, defaultKind string) string {
	lower := strings.ToLower(rawURL)
	if strings.Contains(lower, "hotel.meituan.com") || strings.Contains(lower, "/hotel/") ||
		strings.Contains(lower, "/jiudian/") || strings.Contains(lower, "hotelid=") || strings.Contains(lower, "hotel_id=") {
		return meituanKindHotel
	}
	if defaultKind == meituanKindHotel && (strings.Contains(lower, "meituan.com") && !strings.Contains(lower, "/deal/") &&
		!strings.Contains(lower, "/meishi/") && !strings.Contains(lower, "dealid=")) {
		return meituanKindHotel
	}
	if defaultKind == meituanKindHotel && strings.Contains(lower, "hotel") {
		return meituanKindHotel
	}
	if defaultKind == meituanKindGroupBuy || strings.Contains(lower, "/deal/") || strings.Contains(lower, "/meishi/") {
		return meituanKindGroupBuy
	}
	if defaultKind != "" {
		return defaultKind
	}
	return meituanKindGroupBuy
}

func parseMeituanTarget(rawURL, defaultKind string) (kind, id, canonical string) {
	kind = detectMeituanKind(rawURL, defaultKind)
	u, err := url.Parse(rawURL)
	if err == nil {
		host := strings.ToLower(u.Hostname())
		path := u.Path
		if host == "hotel.meituan.com" || strings.HasPrefix(host, "hotel.") {
			kind = meituanKindHotel
		}
		if kind == meituanKindHotel {
			if m := meituanHotelIDRe.FindStringSubmatch(path); len(m) >= 2 {
				id = m[1]
			} else if m := meituanHotelQuery.FindStringSubmatch(u.RawQuery); len(m) >= 2 {
				id = m[1]
			} else if m := regexp.MustCompile(`(?i)^/(\d+)(?:/|$)`).FindStringSubmatch(path); len(m) >= 2 {
				id = m[1]
			}
			if id != "" {
				canonical = "https://hotel.meituan.com/" + id + "/"
			}
		} else {
			if m := meituanDealIDRe.FindStringSubmatch(path); len(m) >= 2 {
				id = m[1]
			} else if m := meituanDealQueryRe.FindStringSubmatch(u.RawQuery); len(m) >= 2 {
				id = m[1]
			}
			if id != "" {
				canonical = "https://www.meituan.com/deal/" + id + ".html"
			}
		}
	}
	if canonical == "" {
		canonical = rawURL
	}
	return kind, id, canonical
}

// resolveTarget 解析 ID；短链或未知地址会跟随一次跳转。
func (c *MeituanCollector) resolveTarget(ctx context.Context, rawURL string) (string, string, string) {
	kind, id, canonical := parseMeituanTarget(rawURL, c.defaultKind())
	if id != "" {
		return kind, id, canonical
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return kind, "", ""
	}
	host := strings.ToLower(u.Hostname())
	// 只有短链/无 ID 的美团页面才请求跳转，避免为普通页面多发一次无效请求。
	if strings.HasSuffix(host, "mt.cn") || strings.Contains(host, "meituan") || strings.Contains(host, "meituan.net") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return kind, "", canonical
		}
		req.Header.Set("User-Agent", meituanMobileUA)
		resp, err := c.client.Do(req)
		if err != nil {
			return kind, "", canonical
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		if resp.Request != nil && resp.Request.URL != nil {
			finalURL := resp.Request.URL.String()
			if k, i, can := parseMeituanTarget(finalURL, c.defaultKind()); i != "" {
				return k, i, can
			}
			return detectMeituanKind(finalURL, c.defaultKind()), "", finalURL
		}
	}
	return kind, "", canonical
}

// ---------- HTTP 快路径 ----------

func (c *MeituanCollector) fetchPageHTTP(ctx context.Context, pageURL, kind, sessionCookie string) *PriceResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil
	}
	ua := meituanMobileUA
	if kind == meituanKindHotel {
		ua = meituanDesktopUA
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if sessionCookie != "" {
		req.Header.Set("Cookie", sessionCookie)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	htmlText := string(body)
	finalURL := pageURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	title := extractMeituanTitle(htmlText)
	if isMeituanLoginRedirect(finalURL, title) {
		return nil
	}
	price, origPrice := extractMeituanPrice(htmlText, kind)
	if price <= 0 {
		return nil
	}
	return &PriceResult{
		CurrentPrice:  price,
		OriginalPrice: origPrice,
		BasePrice:     firstPositive(origPrice, price),
		PriceSource:   "http",
		Title:         title,
		StockStatus:   extractMeituanStock(htmlText, kind),
		FetchedAt:     time.Now(),
		RawData:       map[string]any{"category": kind},
	}
}

func extractMeituanTitle(htmlText string) string {
	patterns := []string{
		`(?is)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']`,
		`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+property=["']og:title["']`,
		`"dealTitle"\s*:\s*"([^"]{2,})"`,
		`"hotelName"\s*:\s*"([^"]{2,})"`,
		`"poiName"\s*:\s*"([^"]{2,})"`,
		`"shopName"\s*:\s*"([^"]{2,})"`,
		`"name"\s*:\s*"([^"]{2,})"`,
		`(?is)<title>([^<]+)</title>`,
	}
	for _, pat := range patterns {
		re := regexp.MustCompile(pat)
		if m := re.FindStringSubmatch(htmlText); len(m) >= 2 {
			if title := cleanMeituanTitle(m[1]); title != "" {
				return title
			}
		}
	}
	return ""
}

func cleanMeituanTitle(raw string) string {
	title := html.UnescapeString(strings.TrimSpace(raw))
	title = strings.ReplaceAll(title, "\u00a0", " ")
	title = strings.TrimSpace(title)
	for _, suffix := range []string{"-美团", "_美团", "- 美团", " - 美团", "【美团】", "-大众点评", "-美团网"} {
		title = strings.TrimSuffix(title, suffix)
	}
	title = strings.TrimSpace(title)
	for _, bad := range []string{"登录", "验证码", "安全验证", "页面不存在", "美团网"} {
		if title == bad {
			return ""
		}
	}
	if len(title) > 120 {
		title = title[:120]
	}
	return title
}

func meituanPriceKeys(kind string) (current, original []string, cents []string) {
	if kind == meituanKindHotel {
		return []string{"lowestPrice", "startPrice", "minPrice", "avgPrice", "hotelPrice", "roomPrice", "salePrice", "currentPrice", "price"},
			[]string{"originalPrice", "marketPrice", "linePrice", "oldPrice", "originPrice"},
			[]string{"priceInCents", "lowestPriceInCents", "startPriceInCents"}
	}
	return []string{"dealPrice", "sellPrice", "groupBuyPrice", "grouponPrice", "currentPrice", "salePrice", "price"},
		[]string{"originalPrice", "marketPrice", "oldPrice", "linePrice", "originPrice"},
		[]string{"priceInCents", "sellPriceInCents", "dealPriceInCents"}
}

func extractMeituanJSONPrice(htmlText string, keys []string) float64 {
	quoted := make([]string, 0, len(keys))
	for _, k := range keys {
		quoted = append(quoted, regexp.QuoteMeta(k))
	}
	pat := `(?i)"(?:` + strings.Join(quoted, "|") + `)"\s*:\s*"?\s*[¥￥]?\s*(\d+(?:\.\d+)?)`
	re := regexp.MustCompile(pat)
	for _, m := range re.FindAllStringSubmatch(htmlText, -1) {
		if len(m) < 2 {
			continue
		}
		if v := parseFloatStr(m[1]); v > 0 && v < 1000000 {
			return round2(v)
		}
	}
	return 0
}

func extractMeituanPrice(htmlText, kind string) (float64, float64) {
	currentKeys, originalKeys, centsKeys := meituanPriceKeys(kind)
	price := extractMeituanJSONPrice(htmlText, currentKeys)
	for _, key := range centsKeys {
		re := regexp.MustCompile(`(?i)"` + regexp.QuoteMeta(key) + `"\s*:\s*"?(\d+)"?`)
		if m := re.FindStringSubmatch(htmlText); len(m) >= 2 {
			if v := parseFloatStr(m[1]) / 100; v > 0 {
				price = round2(v)
				break
			}
		}
	}
	if price <= 0 {
		// HTML meta / data 属性
		metaRes := []*regexp.Regexp{
			regexp.MustCompile(`(?is)<meta[^>]+(?:itemprop|property)=["'](?:price|product:price:amount)["'][^>]+content=["']([\d.]+)["']`),
			regexp.MustCompile(`(?is)<meta[^>]+content=["']([\d.]+)["'][^>]+(?:itemprop|property)=["'](?:price|product:price:amount)["']`),
			regexp.MustCompile(`(?i)data-price=["']([\d.]+)["']`),
		}
		for _, re := range metaRes {
			if m := re.FindStringSubmatch(htmlText); len(m) >= 2 {
				if v := parseFloatStr(m[1]); v > 0 {
					price = round2(v)
					break
				}
			}
		}
	}
	if price <= 0 {
		labels := []string{"团购价", "到手价", "券后价", "抢购价", "现价", "售价"}
		if kind == meituanKindHotel {
			labels = []string{"起价", "最低价", "每晚", "均价", "房价", "酒店价"}
		}
		plain := stripHTMLTags(htmlText)
		for _, label := range labels {
			re := regexp.MustCompile(regexp.QuoteMeta(label) + `[^0-9¥￥]{0,30}[¥￥]?\s*(\d+(?:\.\d+)?)`)
			if m := re.FindStringSubmatch(plain); len(m) >= 2 {
				if v := parseFloatStr(m[1]); v > 0 && v < 1000000 {
					price = round2(v)
					break
				}
			}
		}
	}
	if price <= 0 {
		return 0, 0
	}
	orig := extractMeituanJSONPrice(htmlText, originalKeys)
	if orig <= price {
		orig = 0
	}
	return price, round2(orig)
}

func stripHTMLTags(s string) string {
	re := regexp.MustCompile(`(?s)<[^>]+>`)
	return html.UnescapeString(re.ReplaceAllString(s, " "))
}

func extractMeituanStock(htmlText, kind string) string {
	lower := strings.ToLower(htmlText)
	if kind == meituanKindHotel {
		switch {
		case strings.Contains(lower, "已订完"), strings.Contains(lower, "满房"), strings.Contains(lower, "暂不可订"), strings.Contains(lower, "无房"):
			return "out_of_stock"
		case strings.Contains(lower, "立即预订"), strings.Contains(lower, "预订"), strings.Contains(lower, "有房"):
			return "in_stock"
		default:
			return "unknown"
		}
	}
	switch {
	case strings.Contains(lower, "已售罄"), strings.Contains(lower, "已下架"), strings.Contains(lower, "已结束"), strings.Contains(lower, "暂停售卖"):
		return "out_of_stock"
	case strings.Contains(lower, "立即抢购"), strings.Contains(lower, "马上抢"), strings.Contains(lower, "立即购买"), strings.Contains(lower, "可购买"):
		return "in_stock"
	default:
		return "unknown"
	}
}

func isMeituanLoginRedirect(pageURL, pageTitle string) bool {
	lower := strings.ToLower(pageURL)
	for _, kw := range []string{"passport.meituan.com", "login", "verify", "risk", "captcha"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	for _, kw := range []string{"登录", "验证", "安全验证", "访问受限"} {
		if strings.Contains(pageTitle, kw) {
			return true
		}
	}
	return false
}

// ---------- 浏览器降级 ----------

func (c *MeituanCollector) fetchPriceBrowser(ctx context.Context, pageURL, kind string) (*PriceResult, error) {
	tabCtx, cancelTab, err := c.createTempBrowser(ctx)
	if err != nil {
		return nil, err
	}
	defer cancelTab()

	width, height := int64(1440), int64(900)
	if kind != meituanKindHotel {
		width, height = 390, 844
	}
	if err := chromedp.Run(tabCtx, emulation.SetDeviceMetricsOverride(width, height, 1, false)); err != nil {
		return nil, fmt.Errorf("设置浏览器身份失败: %w", err)
	}
	ua := meituanDesktopUA
	if kind != meituanKindHotel {
		ua = meituanMobileUA
	}
	_ = chromedp.Run(tabCtx, emulation.SetUserAgentOverride(ua))
	for _, sc := range c.getSessionCookies(ctx) {
		domain := sc.Domain
		if domain == "" {
			domain = ".meituan.com"
		}
		_ = chromedp.Run(tabCtx, network.SetCookie(sc.Name, sc.Value).WithDomain(domain).WithPath("/"))
	}

	navCtx, navCancel := context.WithTimeout(tabCtx, 45*time.Second)
	if err := chromedp.Run(navCtx, chromedp.Navigate(pageURL)); err != nil {
		fmt.Fprintf(os.Stderr, "[meituan] Navigate 未在预期内完成（%v），继续轮询 body\n", err)
	}
	bodyOK := false
	deadline := time.Now().Add(45 * time.Second)
	for !bodyOK {
		if time.Now().After(deadline) {
			navCancel()
			return nil, fmt.Errorf("浏览器加载页面失败: body 未就绪（%s）", pageURL)
		}
		if err := chromedp.Run(tabCtx, chromedp.Evaluate(`!!document.body && document.readyState !== 'loading'`, &bodyOK)); err != nil {
			bodyOK = false
		}
		if !bodyOK {
			time.Sleep(500 * time.Millisecond)
		}
	}
	readyDeadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(readyDeadline) {
		var ready bool
		if err := chromedp.Run(tabCtx, chromedp.Evaluate(`(function(){
			var body = document.body ? document.body.innerText : '';
			return /团购价|到手价|券后价|抢购价|¥|￥|起价|最低价|每晚|立即预订|立即抢购/.test(body);
		})()`, &ready)); err == nil && ready {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	navCancel()

	var currentURL, pageTitle string
	_ = chromedp.Run(tabCtx, chromedp.Location(&currentURL))
	_ = chromedp.Run(tabCtx, chromedp.Title(&pageTitle))
	if isMeituanLoginRedirect(currentURL, pageTitle) {
		return nil, fmt.Errorf("需要登录（session 已过期或缺失），currentURL=%s", currentURL)
	}

	var scrapeJSON, pageHTML string
	scrapeCtx, scrapeCancel := context.WithTimeout(tabCtx, 20*time.Second)
	defer scrapeCancel()
	labelsJSON, _ := json.Marshal(meituanBrowserLabels(kind))
	err = chromedp.Run(scrapeCtx,
		chromedp.Evaluate(`(function() {
			var labels = `+string(labelsJSON)+`;
			var body = document.body ? document.body.innerText : '';
			function firstPrice(text) {
				var m = (text || '').match(/[¥￥]\s*(\d+(?:\.\d{1,2})?)/);
				return m ? m[1] : '';
			}
			var found = {};
			for (var i = 0; i < labels.length; i++) {
				var label = labels[i];
				var idx = body.indexOf(label);
				if (idx < 0) continue;
				var after = body.slice(idx, idx + 80);
				var before = body.slice(Math.max(0, idx - 40), idx);
				found[label] = firstPrice(after) || firstPrice(before);
			}
			var meta = document.querySelector('meta[itemprop="price"]');
			var ogTitle = document.querySelector('meta[property="og:title"]');
			var h1 = document.querySelector('h1');
			var soldOut = /已售罄|已下架|已结束|暂停售卖|已订完|满房|无房|暂不可订/.test(body);
			return JSON.stringify({
				title: ogTitle ? ogTitle.content : (document.title || ''),
				h1: h1 ? h1.innerText : '',
				metaPrice: meta ? meta.content : '',
				found: found,
				soldOut: soldOut,
				bodyPrice: firstPrice(body)
			});
		})()`, &scrapeJSON),
		chromedp.OuterHTML("html", &pageHTML),
	)
	if err != nil {
		return nil, fmt.Errorf("页面采集失败: %w", err)
	}

	var scrape struct {
		Title     string            `json:"title"`
		H1        string            `json:"h1"`
		MetaPrice string            `json:"metaPrice"`
		Found     map[string]string `json:"found"`
		SoldOut   bool              `json:"soldOut"`
		BodyPrice string            `json:"bodyPrice"`
	}
	_ = json.Unmarshal([]byte(scrapeJSON), &scrape)

	price := 0.0
	source := "browser"
	for _, label := range meituanBrowserLabels(kind) {
		if v := parseFloatStr(scrape.Found[label]); v > 0 {
			price = v
			source = "browser_dom_label"
			break
		}
	}
	if price <= 0 {
		if v := parseFloatStr(scrape.MetaPrice); v > 0 {
			price = v
			source = "browser_meta"
		}
	}
	var origPrice float64
	if price <= 0 {
		htmlPrice, htmlOrig := extractMeituanPrice(pageHTML, kind)
		price, origPrice = htmlPrice, htmlOrig
		source = "browser_html"
	}
	if price <= 0 {
		if v := parseFloatStr(scrape.BodyPrice); v > 0 {
			price = v
			source = "browser_text"
		}
	}
	if price <= 0 {
		return nil, fmt.Errorf("未在页面中解析到有效价格")
	}

	title := cleanMeituanTitle(scrape.Title)
	if title == "" {
		title = cleanMeituanTitle(scrape.H1)
	}
	if title == "" {
		title = extractMeituanTitle(pageHTML)
	}
	stock := extractMeituanStock(pageHTML, kind)
	if scrape.SoldOut {
		stock = "out_of_stock"
	}
	return &PriceResult{
		CurrentPrice:  round2(price),
		OriginalPrice: round2(origPrice),
		BasePrice:     round2(firstPositive(origPrice, price)),
		PriceSource:   source,
		Title:         title,
		StockStatus:   stock,
		ProductURL:    currentURL,
		FetchedAt:     time.Now(),
		RawData:       map[string]any{"category": kind},
	}, nil
}

func meituanBrowserLabels(kind string) []string {
	if kind == meituanKindHotel {
		return []string{"起价", "最低价", "每晚", "均价", "房价", "酒店价", "原价"}
	}
	return []string{"团购价", "到手价", "券后价", "抢购价", "现价", "售价", "原价", "门市价"}
}

// ---------- login3rd 会话 ----------

func (c *MeituanCollector) getLogin3rdSvc() *login3rd.Service {
	mod := modules.Get("login3rd")
	if mod == nil {
		return nil
	}
	m, ok := mod.(interface{ GetService() *login3rd.Service })
	if !ok {
		return nil
	}
	return m.GetService()
}

func (c *MeituanCollector) getSessionCookies(ctx context.Context) []*provider.Cookie {
	svc := c.getLogin3rdSvc()
	if svc == nil {
		return nil
	}
	return svc.GetSessionCookies(ctx, c.platformID)
}

func (c *MeituanCollector) createTempBrowser(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if c.remoteURL != "" {
		allocCtx, aCancel := chromedp.NewRemoteAllocator(ctx, c.remoteURL)
		tabCtx, cancel := chromedp.NewContext(allocCtx)
		_ = aCancel
		select {
		case <-tabCtx.Done():
			return nil, nil, fmt.Errorf("远程浏览器连接失败（%s）: %w", c.remoteURL, tabCtx.Err())
		default:
		}
		return tabCtx, cancel, nil
	}
	if c.browserPath != "" {
		return newBrowserWithProfile(ctx, c.browserPath, c.platformID,
			chromedp.Flag("disable-blink-features", "AutomationControlled"),
			chromedp.Flag("disable-dev-shm-usage", true),
		)
	}
	return nil, nil, fmt.Errorf("未找到浏览器（Chrome 或远程连接）")
}

func (c *MeituanCollector) Close() {}

var _ Collector = (*MeituanCollector)(nil)
