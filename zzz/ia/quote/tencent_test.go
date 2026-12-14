package quote

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestParseTencentQuote(t *testing.T) {
	fields := make([]string, 31)
	fields[0] = "1"
	fields[1] = "浦发银行"
	fields[2] = "600000"
	fields[3] = "10.18"
	fields[4] = "10.38"
	fields[30] = "20261214161457"
	body := []byte(`v_sh600000="` + strings.Join(fields, "~") + `";`)

	q, err := parseTencentQuote(body, "sh600000")
	require.NoError(t, err)
	require.Equal(t, "浦发银行", q.Name)
	require.InDelta(t, 10.18, q.Price, 1e-9)
	require.InDelta(t, 10.38, q.PrevClose, 1e-9)
	require.Equal(t, "2026-12-14", q.NavDate)
	require.Equal(t, "official", q.Source)
}

func TestParseTencentQuoteGBK(t *testing.T) {
	fields := make([]string, 31)
	fields[0] = "1"
	fields[1] = "平安银行"
	fields[2] = "000001"
	fields[3] = "11.96"
	fields[4] = "12.10"
	fields[30] = "2026/12/14 16:15:00"
	raw := []byte(`v_sz000001="` + strings.Join(fields, "~") + `";`)
	body, err := simplifiedchinese.GBK.NewEncoder().Bytes(raw)
	require.NoError(t, err)

	q, err := parseTencentQuote(body, "sz000001")
	require.NoError(t, err)
	require.Equal(t, "平安银行", q.Name)
	require.InDelta(t, 11.96, q.Price, 1e-9)
	require.Equal(t, "2026-12-14", q.NavDate)
}

func TestParseTencentKline(t *testing.T) {
	body := []byte(`{"code":0,"msg":"","data":{"sh600519":{"qfqday":[
		["2026-06-26","1199.000","1168.630","1199.000","1168.100","50066.000",{"nd":"2025","fh_sh":"280.242"}],
		["2026-12-11","10.420","10.380","10.430","10.240","666009.000"],
		["2026-12-14","10.180","10.200","10.250","10.100","123456.000"]
	],"day":[["2026-12-10","10.340","10.270","10.350","10.190","561570.000"]]}}}`)

	points, err := parseTencentKline(body, "sh600519", "2026-12-10")
	require.NoError(t, err)
	require.Len(t, points, 2)
	require.Equal(t, "2026-12-11", points[0].Date)
	require.InDelta(t, 10.38, points[0].Close, 1e-9)
	require.Equal(t, "2026-12-14", points[1].Date)
}

func TestParseTencentKlineDayKey(t *testing.T) {
	body := []byte(`{"code":0,"data":{"hk00700":{"day":[
		["2026-12-11","345.800","347.200","347.600","339.200","18779440.000"],
		["2026-12-14","354.000","351.200","356.600","349.600","18426037.000"]
	]}}}`)

	points, err := parseTencentKline(body, "hk00700", "2026-12-01")
	require.NoError(t, err)
	require.Len(t, points, 2)
	require.InDelta(t, 351.2, points[1].Close, 1e-9)
}

func TestTencentCode(t *testing.T) {
	cases := []struct {
		market, code, want string
		ok                 bool
	}{
		{"CN-SH", "600000", "sh600000", true},
		{"CN-SZ", "000001", "sz000001", true},
		{"HK", "700", "hk00700", true},
		{"US", "aapl", "usAAPL", true},
	}
	for _, c := range cases {
		got, ok := tencentCode(c.market, c.code)
		require.Equal(t, c.ok, ok, c.market)
		require.Equal(t, c.want, got, c.market)
	}

	require.Equal(t, "sh000300", mustTencentSecid(t, "1.000300"))
	require.Equal(t, "sz399001", mustTencentSecid(t, "0.399001"))
	require.Equal(t, "hk00700", mustTencentSecid(t, "116.00700"))
	require.Equal(t, "usAAPL", mustTencentSecid(t, "105.AAPL"))
}

func mustTencentSecid(t *testing.T, secid string) string {
	t.Helper()
	code, ok := tencentCodeFromSecid(secid)
	require.True(t, ok, secid)
	return code
}
