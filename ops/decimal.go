package ops

import (
	"math/big"
	"strings"
)

// dec is a number of contract/openapi.yaml's lexical form, exactly: (-1)^neg × digits × 10^exp, digits without
// leading or trailing zeros ("" for zero).
type dec struct {
	neg    bool
	digits string
	exp    int
}

func parseDec(s string) dec {
	var d dec
	i := 0
	if s[0] == '+' || s[0] == '-' {
		d.neg = s[0] == '-'
		i++
	}
	n := digits(s, i)
	intPart := s[i : i+n]
	i += n
	frac := ""
	if i < len(s) && s[i] == '.' {
		n = digits(s, i+1)
		frac = s[i+1 : i+1+n]
		i += 1 + n
	}
	e := 0
	if i < len(s) {
		i++
		sign := 1
		if s[i] == '+' || s[i] == '-' {
			if s[i] == '-' {
				sign = -1
			}
			i++
		}
		for ; i < len(s); i++ {
			e = e*10 + int(s[i]-'0')
		}
		e *= sign
	}
	var all string
	if frac == "" {
		all = intPart
	} else if intPart == "" {
		all = frac
	} else {
		all = intPart + frac
	}
	e -= len(frac)
	all = strings.TrimLeft(all, "0")
	t := strings.TrimRight(all, "0")
	e += len(all) - len(t)
	d.digits = t
	d.exp = e
	if t == "" {
		d.neg = false
		d.exp = 0
	}
	return d
}

func (d dec) sign() int {
	switch {
	case d.digits == "":
		return 0
	case d.neg:
		return -1
	}
	return 1
}

func cmpDec(a, b dec) int {
	sa, sb := a.sign(), b.sign()
	if sa != sb {
		if sa < sb {
			return -1
		}
		return 1
	}
	if sa == 0 {
		return 0
	}
	m := cmpMag(a, b)
	if sa < 0 {
		return -m
	}
	return m
}

func cmpMag(a, b dec) int {
	ea, eb := len(a.digits)+a.exp, len(b.digits)+b.exp
	if ea != eb {
		if ea < eb {
			return -1
		}
		return 1
	}
	n := max(len(a.digits), len(b.digits))
	for i := range n {
		ca, cb := byte('0'), byte('0')
		if i < len(a.digits) {
			ca = a.digits[i]
		}
		if i < len(b.digits) {
			cb = b.digits[i]
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
	}
	return 0
}

func (d dec) canonical() string {
	if d.digits == "" {
		return "0"
	}
	return d.String()
}

// num is an exact decimal for arithmetic: c × 10^e.
type num struct {
	c big.Int
	e int
}

var ten = big.NewInt(10)

func (d dec) num() *num {
	n := &num{e: d.exp}
	if d.digits != "" {
		n.c.SetString(d.digits, 10)
		if d.neg {
			n.c.Neg(&n.c)
		}
	}
	return n
}

func (n *num) at(e int, z *big.Int) *big.Int {
	z.Set(&n.c)
	if n.e > e {
		var p big.Int
		p.Exp(ten, big.NewInt(int64(n.e-e)), nil)
		z.Mul(z, &p)
	}
	return z
}

func addNum(a, b *num) *num {
	e := min(a.e, b.e)
	var x, y big.Int
	out := &num{e: e}
	out.c.Add(a.at(e, &x), b.at(e, &y))
	return out
}

func subNum(a, b *num) *num {
	var neg num
	neg.c.Neg(&b.c)
	neg.e = b.e
	return addNum(a, &neg)
}

func mulNum(a, b *num) *num {
	out := &num{e: a.e + b.e}
	out.c.Mul(&a.c, &b.c)
	return out
}

// String writes n plainly: no exponent, no trailing zeros after the point, 0 for zero (contract/openapi.yaml).
func (n *num) String() string {
	return decOf(n).String()
}

func decOf(n *num) dec {
	if n.c.Sign() == 0 {
		return dec{}
	}
	s := n.c.String()
	d := dec{}
	if s[0] == '-' {
		d.neg = true
		s = s[1:]
	}
	t := strings.TrimRight(s, "0")
	d.digits = t
	d.exp = n.e + len(s) - len(t)
	return d
}

func (d dec) String() string {
	if d.digits == "" {
		return "0"
	}
	var b strings.Builder
	if d.neg {
		b.WriteByte('-')
	}
	switch {
	case d.exp >= 0:
		b.WriteString(d.digits)
		for range d.exp {
			b.WriteByte('0')
		}
	case -d.exp >= len(d.digits):
		b.WriteString("0.")
		for range -d.exp - len(d.digits) {
			b.WriteByte('0')
		}
		b.WriteString(d.digits)
	default:
		p := len(d.digits) + d.exp
		b.WriteString(d.digits[:p])
		b.WriteByte('.')
		b.WriteString(d.digits[p:])
	}
	return b.String()
}

type summer struct {
	total *num
}

func (s *summer) add(d dec) { s.addNum(d.num()) }

func (s *summer) addNum(x *num) {
	if s.total == nil {
		s.total = x
		return
	}
	s.total = addNum(s.total, x)
}

func (n *num) rat() *big.Rat {
	r := new(big.Rat).SetInt(&n.c)
	p := new(big.Int).Exp(ten, big.NewInt(int64(abs(n.e))), nil)
	if n.e >= 0 {
		return r.Mul(r, new(big.Rat).SetInt(p))
	}
	return r.Quo(r, new(big.Rat).SetInt(p))
}

func (s *summer) result() *num {
	if s.total == nil {
		return &num{}
	}
	return s.total
}
