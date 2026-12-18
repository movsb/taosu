package calculator

import (
	"math"
	"strconv"
	"testing"
)

func TestEvaluate(t *testing.T) {
	for _, test := range []struct {
		expression, decimal, fraction, hex string
		approximate                        bool
	}{
		{"sqrt(4)", "2", "2", "0x2", false},
		{"sqrt(1/4)", "0.5", "1/2", "", false},
		{"pow(2, 100)", "1267650600228229401496703205376", "1267650600228229401496703205376", "0x10000000000000000000000000", false},
		{"pow(2, -3)", "0.125", "1/8", "", false},
		{"pow(0, 0)", "1", "1", "0x1", false},
		{"pow(-2, 3)", "-8", "-8", "-0x8", false},
		{"pow(2, 1+2)+sqrt(9)", "11", "11", "0xb", false},
		{"sin(0)", "0", "0", "0x0", false},
		{"cos(0)", "1", "1", "0x1", false},
		{"1e3", "1000", "1000", "0x3e8", false},
		{"1+2*3", "7", "7", "0x7", false},
		{"(1+2)*3", "9", "9", "0x9", false},
		{"1/2", "0.5", "1/2", "", false},
		{"0.1+0.2", "0.3", "3/10", "", false},
		{"1/3", "0.3333333333333333", "1/3", "", true},
		{"-1e-20", "0", "-1/100000000000000000000", "", true},
		{"0xff & (1 << 7)", "128", "128", "0x80", false},
		{"0b1010 | 0o7", "15", "15", "0xf", false},
		{"0xffff_ffff_ffff_ffff+1", "18446744073709551616", "18446744073709551616", "0x10000000000000000", false},
		{"0x1.fp2", "7.75", "31/4", "", false},
		{"^0", "-1", "-1", "-0x1", false},
		{"-8 >> 2", "-2", "-2", "-0x2", false},
		{"7 &^ 3", "4", "4", "0x4", false},
		{"7 ^ 3", "4", "4", "0x4", false},
		{"-7 % 3", "-1", "-1", "-0x1", false},
		{"(3/2)*2 & 1", "1", "1", "0x1", false},
	} {
		t.Run(test.expression, func(t *testing.T) {
			result, err := Evaluate(test.expression)
			if err != nil {
				t.Fatal(err)
			}
			if result.Decimal != test.decimal || result.Fraction != test.fraction || result.Hex != test.hex || result.Approximate != test.approximate {
				t.Fatalf("got %+v", result)
			}
			if test.hex != "" && result.Binary == "" {
				t.Fatal("missing binary result")
			}
		})
	}
}

func TestInvalidExpressions(t *testing.T) {
	for _, expression := range []string{
		"", "1+", "x", "PI", "E", "e()", "pi()", "rad()", "deg(1,2)", "1==1", "true", "\"1\"", "1i",
		"1/0", "1%0", "0.5&1", "1<<0.5", "^0.5", "1<<-1",
		"sqrt(-1)", "sqrt()", "sin(1, 2)", "cos()", "pow(2)", "pow(1,2,3)",
		"unknown(1)", "math.Sin(1)", "sin(1...)", "pow(-1, 1+1e-100)", "pow(0, -1)", "pow(-2, 0.5)",
		"pow(2, 4096)", "pow(2, 9999999999999999999999)", "pow(2, -4096)",
		"pow(1e1000, 0.5)", "pow(1e300, 1.5)", "sin(1e-1000)",
		"pow(1e-300, 1.5)", "1<<4096", "1<<99999999999999999999999", "1e999999999", "0x1p-99999",
	} {
		t.Run(expression, func(t *testing.T) {
			if result, err := Evaluate(expression); err == nil {
				t.Fatalf("accepted %q: %+v", expression, result)
			}
		})
	}
}

func FuzzEvaluate(f *testing.F) {
	for _, expression := range []string{"1/0", "0xff & (1 << 7)", "1/3", "1e99999", "0xdeadbeef", "sqrt(2)", "pow(2,-3)", "sin(cos(1))", "pi", "sin(rad(30))", "deg(pi)"} {
		f.Add(expression)
	}
	f.Fuzz(func(t *testing.T, expression string) {
		result, err := Evaluate(expression)
		if err == nil && (result.Decimal == "" || (!result.Approximate && result.Fraction == "")) {
			t.Fatalf("empty successful result: %+v", result)
		}
	})
}

func TestApproximateFunctions(t *testing.T) {
	for _, test := range []struct {
		expression string
		want       float64
	}{
		{"e", math.E}, {"2*e", 2 * math.E}, {"pow(e,2)", math.E * math.E},
		{"pi", math.Pi}, {"2*pi", 2 * math.Pi},
		{"rad(180)", math.Pi}, {"rad(-90)", -math.Pi / 2}, {"rad(0)", 0},
		{"deg(pi)", 180}, {"deg(pi/2)", 90}, {"deg(-pi)", -180}, {"deg(0)", 0},
		{"deg(rad(30))", 30}, {"rad(deg(1))", 1},
		{"sin(rad(30))", .5}, {"cos(rad(60))", .5},
		{"sqrt(2)", math.Sqrt(2)}, {"sin(1)", math.Sin(1)}, {"cos(1)", math.Cos(1)},
		{"pow(2, 0.5)", math.Sqrt(2)}, {"sqrt(2)+1/2", math.Sqrt(2) + .5},
		{"pow(sqrt(2), 2)", 2}, {"sin(cos(1))", math.Sin(math.Cos(1))},
		{"sin(1)*0", 0}, {"sin(1e-20)", 1e-20},
	} {
		t.Run(test.expression, func(t *testing.T) {
			result, err := Evaluate(test.expression)
			if err != nil {
				t.Fatal(err)
			}
			got, err := strconv.ParseFloat(result.Decimal, 64)
			if err != nil || math.Abs(got-test.want) > 1e-14*math.Abs(test.want) || !result.Approximate || result.Fraction != "" || result.Hex != "" || result.Binary != "" {
				t.Fatalf("got %+v, want %g", result, test.want)
			}
		})
	}
}

func TestIncompleteSyntax(t *testing.T) {
	for _, test := range []struct {
		expression string
		incomplete bool
	}{
		{"sin", true}, {"sin ", true}, {"s", true}, {"si", true}, {"sqrt", true},
		{"pow", true}, {"cos", true}, {"rad", true}, {"deg", true}, {"1+sin", true},
		{"sin+1", false}, {"(sin)", false}, {"sinx", false},
		{"1+", true}, {"sqrt(4", true}, {"pow(2,", true}, {"(1+2", true},
		{"sqrt(4\n", true}, {"0x", true}, {"1e", true},
		{"1 2", false}, {"1+)", false}, {"1/0", false}, {"sqrt(-1)", false},
		{"pow(1)", false}, {"unknown", false}, {"1+2", false},
	} {
		_, err := Evaluate(test.expression)
		if IsIncomplete(err) != test.incomplete {
			t.Fatalf("%q: %v", test.expression, err)
		}
	}
}

func TestFunctionCallHints(t *testing.T) {
	for _, test := range []struct{ expression, want string }{
		{"sin*3", "sin 后需要括号，例如 sin(3)"},
		{"cos+1", "cos 后需要括号，例如 cos(3)"},
		{"pow*3", "pow 后需要括号，例如 pow(2, 3)"},
		{"s*3", "请补全函数名 s，并添加括号"},
	} {
		_, err := Evaluate(test.expression)
		if err == nil || err.Error() != test.want || IsIncomplete(err) {
			t.Fatalf("%q: got %v, want %q", test.expression, err, test.want)
		}
	}
}
