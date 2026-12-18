package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"strings"
)

// Money 金额固定精度：1 单位 = 0.0001（与 PostgreSQL NUMERIC(20,4) 对齐）。
// 核心金额运算不使用 float64；收益率/波动率在边界转换为 1e-9 固定因子。
type Money int64

const (
	MoneyScale  int64 = 10000
	MoneyMax    Money = 9_000_000_000_000_000 // 9e11 元
	factorScale int64 = 1_000_000_000
)

var ErrInvalidMoney = errors.New("retirement: invalid money")

// ParseMoney 解析十进制金额字符串，支持任意小数位并按 half-up 舍入到 4 位。
func ParseMoney(s string) (Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: empty", ErrInvalidMoney)
	}
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" || strings.ContainsAny(s, "eE") {
		return 0, fmt.Errorf("%w: %s", ErrInvalidMoney, s)
	}
	parts := strings.SplitN(s, ".", 2)
	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	fracStr := ""
	if len(parts) == 2 {
		fracStr = parts[1]
	}
	for _, c := range wholeStr + fracStr {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%w: %s", ErrInvalidMoney, s)
		}
	}
	whole, err := parseInt64(wholeStr)
	if err != nil {
		return 0, fmt.Errorf("%w: overflow", ErrInvalidMoney)
	}
	var frac int64
	digits := make([]byte, 4)
	for i := range digits {
		digits[i] = '0'
	}
	for i := 0; i < len(fracStr) && i < 4; i++ {
		digits[i] = fracStr[i]
	}
	frac, _ = parseInt64(string(digits))
	// 第 5 位 half-up
	if len(fracStr) > 4 && fracStr[4] >= '5' {
		frac++
		if frac >= MoneyScale {
			frac -= MoneyScale
			whole++
		}
	}
	if whole > math.MaxInt64/MoneyScale {
		return 0, fmt.Errorf("%w: overflow", ErrInvalidMoney)
	}
	v := whole*MoneyScale + frac
	if neg {
		v = -v
	}
	if v > int64(MoneyMax) || v < -int64(MoneyMax) {
		return 0, fmt.Errorf("%w: out of range", ErrInvalidMoney)
	}
	return Money(v), nil
}

func parseInt64(s string) (int64, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, ErrInvalidMoney
		}
		d := int64(c - '0')
		if n > (math.MaxInt64-d)/10 {
			return 0, ErrInvalidMoney
		}
		n = n*10 + d
	}
	return n, nil
}

func MustMoney(s string) Money {
	v, err := ParseMoney(s)
	if err != nil {
		panic(err)
	}
	return v
}

// MoneyFromFloat 仅用于从外部来源/测试构造金额，统一按 half-up 舍入到 4 位。
func MoneyFromFloat(v float64) Money {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := new(big.Rat).SetFloat64(v)
	if r == nil {
		return 0
	}
	scaled := new(big.Rat).Mul(r, big.NewRat(MoneyScale, 1))
	num := new(big.Int).Set(scaled.Num())
	den := new(big.Int).Set(scaled.Denom())
	neg := num.Sign() < 0
	if neg {
		num.Neg(num)
	}
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	if !q.IsInt64() {
		return 0
	}
	return Money(q.Int64())
}

func (m Money) String() string {
	v := int64(m)
	neg := v < 0
	if neg {
		v = -v
	}
	whole := v / MoneyScale
	frac := v % MoneyScale
	if neg {
		return fmt.Sprintf("-%d.%04d", whole, frac)
	}
	return fmt.Sprintf("%d.%04d", whole, frac)
}

func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

func (m *Money) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == "" {
		*m = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	v, err := ParseMoney(s)
	if err != nil {
		return err
	}
	*m = v
	return nil
}

func (m Money) Float64() float64 { return float64(m) / float64(MoneyScale) }

func (m Money) Add(o Money) Money { return m + o }
func (m Money) Sub(o Money) Money { return m - o }
func (m Money) Neg() Money        { return -m }
func (m Money) Abs() Money {
	if m < 0 {
		return -m
	}
	return m
}
func (m Money) IsZero() bool { return m == 0 }
func (m Money) IsNeg() bool  { return m < 0 }

func MinMoney(a, b Money) Money {
	if a < b {
		return a
	}
	return b
}
func MaxMoney(a, b Money) Money {
	if a > b {
		return a
	}
	return b
}

// RateFactor 把收益率/乘数转换为 1e-9 固定因子（边界允许 float64）。
func RateFactor(rate float64) int64 {
	if math.IsNaN(rate) || math.IsInf(rate, 0) {
		return factorScale
	}
	return int64(math.Round(rate * float64(factorScale)))
}

// MonthlyFactor 年化利率/收益率转换为月复利因子。
func MonthlyFactor(annual float64) int64 {
	if math.IsNaN(annual) || math.IsInf(annual, 0) {
		return factorScale
	}
	m := math.Pow(1+annual, 1.0/12.0)
	return RateFactor(m)
}

func MonthlyGrowthFactor(annual float64) int64 {
	if annual <= -1 {
		return 0
	}
	return MonthlyFactor(annual)
}

// MulFactor 金额 × 固定因子，使用 128 位中间结果并 half-up 舍入到 0.0001。
func (m Money) MulFactor(f int64) Money {
	if m == 0 || f == 0 {
		return 0
	}
	neg := (m < 0) != (f < 0)
	a := absUint64(int64(m))
	b := absUint64(f)
	hi, lo := bits.Mul64(a, b)
	// 因子最大约 1e10，金额 uint64 最大约 9e18 => hi 约 5e8 < 1e10，保证 quotient 可放入 uint64
	q, r := bits.Div64(hi, lo, uint64(factorScale))
	if r >= uint64(factorScale)/2 {
		q++
	}
	if q > math.MaxInt64 {
		q = math.MaxInt64
	}
	res := Money(q) // #nosec G115 -- clamped to MaxInt64 above
	if neg {
		res = -res
	}
	return res
}

// MulRate 按比例乘法（用于份额 0..1 的百分比小数）。
func (m Money) MulRate(rate float64) Money { return m.MulFactor(RateFactor(rate)) }

// MulPercent 按百分比（0..100）乘法。
func (m Money) MulPercent(percent float64) Money { return m.MulRate(percent / 100) }

// MulDiv 金额 × 分子 / 分母。
func (m Money) MulDiv(num, den int64) Money {
	if den == 0 || num == 0 || m == 0 {
		return 0
	}
	neg := (m < 0) != (num < 0) != (den < 0)
	a := absUint64(int64(m))
	b := absUint64(num)
	d := absUint64(den)
	hi, lo := bits.Mul64(a, b)
	if hi >= d {
		if neg {
			return -MoneyMax
		}
		return MoneyMax
	}
	q, r := bits.Div64(hi, lo, d)
	if r >= (d+1)/2 {
		q++
	}
	if q > math.MaxInt64 {
		if neg {
			return -MoneyMax
		}
		return MoneyMax
	}
	res := Money(q) // #nosec G115 -- clamped to MaxInt64 above
	if neg {
		res = -res
	}
	return res
}

// RealValue 把名义金额按累计通胀因子折算为基准日不变价。
func (m Money) RealValue(inflationFactor int64) Money {
	if inflationFactor <= 0 {
		return m
	}
	// m / (inflationFactor / factorScale)
	return m.mulDivUint(uint64(factorScale), uint64(inflationFactor))
}

func (m Money) mulDivUint(num, den uint64) Money {
	if den == 0 || m == 0 {
		return 0
	}
	neg := m < 0
	a := absUint64(int64(m))
	// 先乘再除，128 位
	hi, lo := bits.Mul64(a, num)
	// 保证 hi < den；如果 hi >= den 则溢出饱和处理
	if hi >= den {
		if neg {
			return -MoneyMax
		}
		return MoneyMax
	}
	q, r := bits.Div64(hi, lo, den)
	if r >= (den+1)/2 {
		q++
	}
	if q > math.MaxInt64 {
		if neg {
			return -MoneyMax
		}
		return MoneyMax
	}
	res := Money(q) // #nosec G115 -- clamped to MaxInt64 above
	if neg {
		res = -res
	}
	return res
}

// absUint64 返回 int64 的绝对值的无符号表示，MinInt64 也不会溢出。
func absUint64(v int64) uint64 {
	if v >= 0 {
		return uint64(v) // #nosec G115 -- non-negative checked above
	}
	return uint64(-(v + 1)) + 1 // #nosec G115 -- -(v+1)+1 represents |MinInt64| exactly
}

// CompoundFactor 累计增长因子（1e-9 尺度）。
func CompoundFactor(monthly int64, months int) int64 {
	if months <= 0 || monthly == factorScale {
		return factorScale
	}
	res := int64(factorScale)
	for i := 0; i < months; i++ {
		res = int64(math.Round(float64(res) * float64(monthly) / float64(factorScale)))
	}
	return res
}
