package intmath

import "math"

// Log, Log2 and Pow answer the same bits on every platform, which two machines
// of one network game need. The functions of package math do not: amd64 and
// arm64 run different assembly, and the compiler joins a product and a sum
// into one rounding on arm64. An explicit float64 conversion round a product
// forbids that; math.FMA is one rounding everywhere.
//
// Ported from the Go standard library (math/pow.go, math/log_amd64.s,
// math/exp_amd64.s and math/log10.go; Copyright 2009 The Go Authors,
// BSD-3-Clause): the bits are those package math gives on an amd64 processor
// with FMA. See THIRD_PARTY_NOTICES.md.

// Log is the natural logarithm of x. A subnormal x is outside its domain.
func Log(x float64) float64 {
	const (
		halfSqrt2 = 7.07106781186547524401e-01
		ln2Hi     = 6.93147180369123816490e-01
		ln2Lo     = 1.90821492927058770002e-10
		l1        = 6.666666666666735130e-01
		l2        = 3.999999999940941908e-01
		l3        = 2.857142874366239149e-01
		l4        = 2.222219843214978396e-01
		l5        = 1.818357216161805012e-01
		l6        = 1.531383769920937332e-01
		l7        = 1.479819860511658591e-01
	)
	switch {
	case math.IsNaN(x) || math.IsInf(x, 1):
		return x
	case x < 0:
		return math.NaN()
	case x == 0:
		return math.Inf(-1)
	}
	f1, ki := math.Frexp(x)
	if f1 <= halfSqrt2 {
		f1 *= 2
		ki--
	}
	f := float64(f1) - 1
	k := float64(ki)
	s := f / (2 + f)
	s2 := float64(s * s)
	s4 := float64(s2 * s2)
	t1 := float64(s2 * (l1 + float64(s4*(l3+float64(s4*(l5+float64(s4*l7)))))))
	t2 := float64(s4 * (l2 + float64(s4*(l4+float64(s4*l6)))))
	r := t1 + t2
	half := float64(float64(0.5*f) * f)
	return float64(k*ln2Hi) - ((half - (float64(s*(half+r)) + float64(k*ln2Lo))) - f)
}

// Log2 is the binary logarithm of x, exact at a power of two.
func Log2(x float64) float64 {
	frac, exp := math.Frexp(x)
	if frac == 0.5 {
		return float64(exp - 1)
	}
	return float64(Log(frac)*(1/math.Ln2)) + float64(exp)
}

// exp is e to the x for |x| below 700, where no result leaves the normal
// range. Pow asks no larger one.
func exp(x float64) float64 {
	const (
		log2E = 1.4426950408889634073599246810018920
		ln2U  = 0.69314718055966295651160180568695068359375
		ln2L  = 0.28235290563031577122588448175013436025525412068e-12
	)
	k := math.RoundToEven(float64(x * log2E))
	x = math.FMA(-k, ln2U, x)
	x = math.FMA(-k, ln2L, x)
	x = float64(x * 0.0625)
	p := 2.4801587301587301587e-5
	for _, c := range [...]float64{1.9841269841269841270e-4, 1.3888888888888888889e-3, 8.3333333333333333333e-3,
		4.1666666666666666667e-2, 1.6666666666666666667e-1, 0.5, 1} {
		p = math.FMA(p, x, c)
	}
	x = float64(x * p)
	for range 3 {
		x = float64(x * (x + 2))
	}
	return float64(math.Ldexp(math.FMA(x+2, x, 1), int(k)))
}

// Pow is x to the y. math.Pow answers a base that is not positive and an
// exponent past an int64: 0, 1, an infinity or NaN, but for a negative base
// with a whole exponent, which no caller has.
func Pow(x, y float64) float64 {
	switch {
	case y == 0 || x == 1:
		return 1
	case y == 1:
		return x
	case !(x > 0) || math.IsInf(x, 1) || !(math.Abs(y) < 1<<63):
		return math.Pow(x, y)
	case y == 0.5:
		return math.Sqrt(x)
	case y == -0.5:
		return 1 / math.Sqrt(x)
	}
	yi, yf := math.Modf(math.Abs(y))
	a, ae := 1.0, 0
	if yf != 0 {
		if yf > 0.5 {
			yf--
			yi++
		}
		a = exp(float64(yf * Log(x)))
	}
	// The whole part by squarings, the powers of two apart in ae.
	m, me := math.Frexp(x)
	for i := int64(yi); i != 0; i >>= 1 {
		if me < -1<<12 || 1<<12 < me {
			ae += me
			break
		}
		if i&1 == 1 {
			a = float64(a * m)
			ae += me
		}
		m = float64(m * m)
		me <<= 1
		if m < 0.5 {
			m = float64(m * 2)
			me--
		}
	}
	if y < 0 {
		a, ae = 1/a, -ae
	}
	return float64(math.Ldexp(a, ae))
}

// Truncate32 is v without its fraction as an amd64 processor stores it in 32
// bits: a value outside them, an infinity and NaN are the smallest number.
// The conversion of Go answers such a value by the processor.
func Truncate32(v float64) int32 {
	if v = math.Trunc(v); v >= math.MinInt32 && v <= math.MaxInt32 {
		return int32(v)
	}
	return math.MinInt32
}
