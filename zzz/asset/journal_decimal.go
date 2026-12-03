package asset

import (
	"math/big"
	"strings"
)

const moneyScale = 4

var moneyUnit = new(big.Int).Exp(big.NewInt(10), big.NewInt(moneyScale), nil)

// parseMoney 解析十进制金额字符串，返回精确有理数。
func parseMoney(value string) (*big.Rat, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, newErr(ErrInvalidAmount)
	}
	r := new(big.Rat)
	if _, ok := r.SetString(value); !ok {
		return nil, newErrDetail(ErrInvalidAmount, "金额格式非法: "+value)
	}
	return r, nil
}

// normalizeMoney 把金额四舍五入到 4 位小数，返回定点字符串。
func normalizeMoney(r *big.Rat) string {
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(moneyUnit))
	num := new(big.Int).Set(scaled.Num())
	den := new(big.Int).Set(scaled.Denom())
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// 四舍五入：绝对值余数 >= 0.5 时远离 0。
	twice := new(big.Int).Abs(rem)
	twice.Lsh(twice, 1)
	if twice.Cmp(den) >= 0 {
		if num.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	neg := q.Sign() < 0
	if neg {
		q.Abs(q)
	}
	digits := q.String()
	for len(digits) <= moneyScale {
		digits = "0" + digits
	}
	out := digits[:len(digits)-moneyScale] + "." + digits[len(digits)-moneyScale:]
	if neg {
		out = "-" + out
	}
	return out
}

// moneyIsZero 判断金额字符串是否为 0。
func moneyIsZero(value string) bool {
	r, err := parseMoney(value)
	return err == nil && r.Sign() == 0
}

// moneyEqual 比较两个金额字符串（按 4 位小数规范化后比较）。
func moneyEqual(a, b string) bool {
	ra, errA := parseMoney(a)
	rb, errB := parseMoney(b)
	if errA != nil || errB != nil {
		return false
	}
	return normalizeMoney(ra) == normalizeMoney(rb)
}

// moneyNeg 返回相反数。
func moneyNeg(value string) string {
	r, err := parseMoney(value)
	if err != nil {
		return value
	}
	return normalizeMoney(new(big.Rat).Neg(r))
}
