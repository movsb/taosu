// Package calculator evaluates numeric Go expressions with exact arithmetic and floating-point math functions.
package calculator

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"math"
	"math/big"
	"strconv"
	"strings"
)

const (
	MaxInput = 256
	maxBits  = 4096
	maxDepth = 64
)

// Result contains plain text suitable for display or insertion.
// Exact rational values are displayed with up to 16 fractional digits.
// Floating-point results use the shortest float64 decimal representation.
// Approximate marks display rounding or floating-point function evaluation.
// Fraction preserves the exact value when available, even if Decimal is rounded.
// Floating-point function results have no exact Fraction, Hex, Octal, or Binary.
// Hex, Octal and Binary are set for exact integers.
type Result struct {
	Decimal     string
	Fraction    string
	Hex         string
	Octal       string
	Binary      string
	Approximate bool
	answer      *answer
}

type syntaxError struct {
	cause      error
	incomplete bool
}

func (e *syntaxError) Error() string {
	return e.cause.Error()
}
func (e *syntaxError) Unwrap() error { return e.cause }

// IsIncomplete reports a syntax error caused only by missing input at the end.
// Evaluate still returns an error; editors may hide it while the user is typing.
func IsIncomplete(err error) bool {
	var syntax *syntaxError
	return errors.As(err, &syntax) && syntax.incomplete
}

func Evaluate(expression string) (Result, error) {
	return evaluate(expression, nil)
}

func evaluate(expression string, previous *answer, clipboard ...func() (string, error)) (Result, error) {
	if len(expression) > MaxInput {
		return Result{}, fmt.Errorf("表达式最多 %d 字节", MaxInput)
	}
	node, err := parser.ParseExpr(expression)
	if err != nil {
		incomplete := false
		var diagnostics scanner.ErrorList
		if errors.As(err, &diagnostics) && len(diagnostics) > 0 {
			incomplete = true
			end := len(strings.TrimRight(expression, " \t\r\n"))
			for _, diagnostic := range diagnostics {
				if diagnostic.Pos.Offset < end {
					incomplete = false
					break
				}
			}
		}
		return Result{}, &syntaxError{cause: fmt.Errorf("错误：%w", err), incomplete: incomplete}
	}
	e := evaluator{end: token.Pos(len(strings.TrimRight(expression, " \t\r\n")) + 1), answer: previous}
	if len(clipboard) > 0 {
		e.clipboard = clipboard[0]
	}
	value, err := e.evaluate(node, 0)
	if err != nil {
		return Result{}, err
	}
	stored := &answer{value: value, approximate: e.approximate}
	if e.approximate {
		number, _ := value.Float64()
		if math.IsInf(number, 0) || (number == 0 && value.Sign() != 0) {
			return Result{}, fmt.Errorf("近似结果超出 float64 可表示范围")
		}
		return Result{Decimal: strconv.FormatFloat(number, 'g', -1, 64), Approximate: true, answer: stored}, nil
	}
	result := Result{Fraction: value.RatString(), answer: stored}
	if value.IsInt() {
		integer := value.Num()
		result.Decimal = integer.String()
		result.Hex = baseString(integer, 16, "0x")
		result.Binary = baseString(integer, 2, "0b")
		result.Octal = baseString(integer, 8, "0o")
		return result, nil
	}
	result.Decimal = strings.TrimRight(strings.TrimRight(value.FloatString(16), "0"), ".")
	if result.Decimal == "-0" {
		result.Decimal = "0"
	}
	rounded, _ := new(big.Rat).SetString(result.Decimal)
	result.Approximate = rounded.Cmp(value) != 0
	return result, nil
}

func baseString(value *big.Int, base int, prefix string) string {
	text := value.Text(base)
	if strings.HasPrefix(text, "-") {
		return "-" + prefix + text[1:]
	}
	return prefix + text
}

type evaluator struct {
	clipboard   func() (string, error)
	clip        *big.Rat
	answer      *answer
	end         token.Pos
	approximate bool
}

func (e *evaluator) evaluate(node ast.Expr, depth int) (*big.Rat, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("表达式嵌套过深")
	}
	var value *big.Rat
	switch n := node.(type) {
	case *ast.Ident:
		var constant float64
		switch n.Name {
		case "clip":
			if e.clip != nil {
				return new(big.Rat).Set(e.clip), nil
			}
			if e.clipboard == nil {
				return nil, fmt.Errorf("当前环境无法读取剪贴板")
			}
			text, err := e.clipboard()
			if err != nil {
				return nil, fmt.Errorf("读取剪贴板失败：%w", err)
			}
			text = strings.TrimSpace(text)
			if text == "" {
				return nil, fmt.Errorf("剪贴板中没有文本数值")
			}
			if len(text) > MaxInput {
				return nil, fmt.Errorf("剪贴板数值过长")
			}
			node, err := parser.ParseExpr(text)
			if err != nil || !clipboardNumber(node) {
				return nil, fmt.Errorf("剪贴板内容不是数值")
			}
			value, err := (&evaluator{}).evaluate(node, 0)
			if err != nil {
				return nil, fmt.Errorf("剪贴板数值无效：%w", err)
			}
			e.clip = value
			return new(big.Rat).Set(value), nil
		case "ans":
			if e.answer == nil {
				return nil, fmt.Errorf("还没有上一次确认的计算结果")
			}
			e.approximate = e.approximate || e.answer.approximate
			return new(big.Rat).Set(e.answer.value), nil
		case "pi":
			constant = math.Pi
		case "e":
			constant = math.E
		default:
			if strings.HasPrefix("clip", n.Name) {
				return nil, &syntaxError{cause: fmt.Errorf("请补全 clip"), incomplete: n.End() == e.end}
			}
			if strings.HasPrefix("ans", n.Name) {
				return nil, &syntaxError{cause: fmt.Errorf("请补全 ans"), incomplete: n.End() == e.end}
			}
			for name, count := range builtinFunctions {
				if strings.HasPrefix(name, n.Name) {
					cause := fmt.Errorf("请补全函数名 %s，并添加括号", n.Name)
					if name == n.Name {
						example := name + "(3)"
						if count == 2 {
							example = name + "(2, 3)"
						}
						cause = fmt.Errorf("%s 后需要括号，例如 %s", name, example)
					}
					return nil, &syntaxError{cause: cause, incomplete: n.End() == e.end}
				}
			}
			return nil, fmt.Errorf("未知常量：%s", n.Name)
		}
		e.approximate = true
		value = new(big.Rat).SetFloat64(constant)
	case *ast.BasicLit:
		if n.Kind != token.INT && n.Kind != token.FLOAT {
			return nil, fmt.Errorf("只支持实数")
		}
		// Bound exponents before SetString allocates their powers of ten or two.
		literal := strings.ToLower(strings.ReplaceAll(n.Value, "_", ""))
		exponentMarkers := "e"
		if strings.HasPrefix(literal, "0x") {
			exponentMarkers = "p"
		}
		if index := strings.IndexAny(literal, exponentMarkers); index >= 0 {
			exponent, err := strconv.ParseInt(literal[index+1:], 10, 32)
			if err != nil || exponent > 1024 || exponent < -1024 {
				return nil, fmt.Errorf("指数绝对值不能超过 1024")
			}
		}
		var ok bool
		value, ok = new(big.Rat).SetString(n.Value)
		if !ok {
			return nil, fmt.Errorf("无效数字：%s", n.Value)
		}
	case *ast.ParenExpr:
		return e.evaluate(n.X, depth+1)
	case *ast.UnaryExpr:
		x, err := e.evaluate(n.X, depth+1)
		if err != nil {
			return nil, err
		}
		switch n.Op {
		case token.ADD:
			value = x
		case token.SUB:
			value = new(big.Rat).Neg(x)
		case token.XOR:
			if !x.IsInt() {
				return nil, fmt.Errorf("按位取反要求整数")
			}
			value = new(big.Rat).SetInt(new(big.Int).Not(x.Num()))
		default:
			return nil, fmt.Errorf("不支持运算符 %s", n.Op)
		}
	case *ast.CallExpr:
		var err error
		value, err = e.call(n, depth)
		if err != nil {
			return nil, err
		}
	case *ast.BinaryExpr:
		x, err := e.evaluate(n.X, depth+1)
		if err != nil {
			return nil, err
		}
		y, err := e.evaluate(n.Y, depth+1)
		if err != nil {
			return nil, err
		}
		value, err = binary(n.Op, x, y)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("只支持数字、括号和算术或位运算")
	}
	if value.Num().BitLen() > maxBits || value.Denom().BitLen() > maxBits {
		return nil, fmt.Errorf("计算结果超过 %d 位二进制精度限制", maxBits)
	}
	return value, nil
}

func binary(op token.Token, x, y *big.Rat) (*big.Rat, error) {
	value := new(big.Rat)
	switch op {
	case token.ADD:
		return value.Add(x, y), nil
	case token.SUB:
		return value.Sub(x, y), nil
	case token.MUL:
		return value.Mul(x, y), nil
	case token.QUO:
		if y.Sign() == 0 {
			return nil, fmt.Errorf("不能除以零")
		}
		return value.Quo(x, y), nil
	case token.REM, token.AND, token.OR, token.XOR, token.AND_NOT, token.SHL, token.SHR:
		if !x.IsInt() || !y.IsInt() {
			return nil, fmt.Errorf("运算符 %s 要求整数", op)
		}
	default:
		return nil, fmt.Errorf("不支持运算符 %s", op)
	}
	a, b, integer := x.Num(), y.Num(), new(big.Int)
	switch op {
	case token.REM:
		if b.Sign() == 0 {
			return nil, fmt.Errorf("取模的除数不能为零")
		}
		integer.Rem(a, b)
	case token.AND:
		integer.And(a, b)
	case token.OR:
		integer.Or(a, b)
	case token.XOR:
		integer.Xor(a, b)
	case token.AND_NOT:
		integer.AndNot(a, b)
	case token.SHL, token.SHR:
		if b.Sign() < 0 || !b.IsUint64() || b.Uint64() > maxBits {
			return nil, fmt.Errorf("移位量必须在 0 到 %d 之间", maxBits)
		}
		shift := uint(b.Uint64())
		if op == token.SHL {
			integer.Lsh(a, shift)
		} else {
			integer.Rsh(a, shift)
		}
	}
	return value.SetInt(integer), nil
}

var builtinFunctions = map[string]int{
	"sqrt": 1,
	"pow":  2,
	"sin":  1,
	"cos":  1,
	"deg":  1,
	"rad":  1,
}

func (e *evaluator) call(call *ast.CallExpr, depth int) (*big.Rat, error) {
	name, ok := call.Fun.(*ast.Ident)
	if !ok || call.Ellipsis.IsValid() {
		return nil, fmt.Errorf("只支持直接调用 sqrt、pow、sin、cos、deg、rad")
	}
	count, known := builtinFunctions[name.Name]
	if !known {
		return nil, fmt.Errorf("未知函数：%s", name.Name)
	}
	if len(call.Args) != count {
		return nil, fmt.Errorf("%s 需要 %d 个参数", name.Name, count)
	}
	args := make([]*big.Rat, count)
	for i, arg := range call.Args {
		value, err := e.evaluate(arg, depth+1)
		if err != nil {
			return nil, err
		}
		args[i] = value
	}
	x := args[0]
	// Use the same approximation of pi for constants and angle conversions.
	// sin/cos take radians; rad takes degrees and deg takes radians.
	if name.Name == "rad" || name.Name == "deg" {
		factor := new(big.Rat).SetFloat64(math.Pi)
		factor.Quo(factor, big.NewRat(180, 1))
		e.approximate = true
		if name.Name == "rad" {
			return new(big.Rat).Mul(x, factor), nil
		}
		return new(big.Rat).Quo(x, factor), nil
	}
	if name.Name == "pow" && args[1].IsInt() {
		return power(x, args[1].Num())
	}
	if name.Name == "pow" && x.Sign() < 0 {
		return nil, fmt.Errorf("负数底数的 pow 只支持整数指数")
	}
	if name.Name == "sqrt" {
		if x.Sign() < 0 {
			return nil, fmt.Errorf("sqrt 的参数不能为负数")
		}
		numerator := new(big.Int).Sqrt(x.Num())
		denominator := new(big.Int).Sqrt(x.Denom())
		if new(big.Int).Mul(numerator, numerator).Cmp(x.Num()) == 0 && new(big.Int).Mul(denominator, denominator).Cmp(x.Denom()) == 0 {
			return new(big.Rat).SetFrac(numerator, denominator), nil
		}
	}
	if x.Sign() == 0 {
		switch name.Name {
		case "sin":
			return new(big.Rat), nil
		case "cos":
			return big.NewRat(1, 1), nil
		}
	}
	floats := make([]float64, count)
	for i, arg := range args {
		floats[i], _ = arg.Float64()
		if math.IsInf(floats[i], 0) || (floats[i] == 0 && arg.Sign() != 0) {
			return nil, fmt.Errorf("%s 的参数超出 float64 可表示范围", name.Name)
		}
	}
	var result float64
	switch name.Name {
	case "sqrt":
		result = math.Sqrt(floats[0])
	case "sin":
		result = math.Sin(floats[0])
	case "cos":
		result = math.Cos(floats[0])
	case "pow":
		result = math.Pow(floats[0], floats[1])
		if result == 0 && x.Sign() != 0 {
			return nil, fmt.Errorf("pow 的结果超出 float64 可表示范围")
		}
	}
	if math.IsNaN(result) {
		return nil, fmt.Errorf("%s 的参数无法得到实数结果", name.Name)
	}
	if math.IsInf(result, 0) {
		return nil, fmt.Errorf("%s 的结果超出 float64 可表示范围", name.Name)
	}
	e.approximate = true
	return new(big.Rat).SetFloat64(result), nil
}

// power bounds intermediate values so large exponents cannot cause huge allocations.
func power(base *big.Rat, exponent *big.Int) (*big.Rat, error) {
	magnitude := new(big.Int).Abs(exponent)
	if !magnitude.IsUint64() || magnitude.Uint64() > maxBits {
		return nil, fmt.Errorf("pow 的整数指数绝对值不能超过 %d", maxBits)
	}
	if base.Sign() == 0 && exponent.Sign() < 0 {
		return nil, fmt.Errorf("零不能取负整数次幂")
	}
	factor := new(big.Rat).Set(base)
	if exponent.Sign() < 0 {
		factor.Inv(factor)
	}
	result := big.NewRat(1, 1)
	for remaining := magnitude.Uint64(); remaining > 0; remaining >>= 1 {
		if remaining&1 != 0 {
			result.Mul(result, factor)
			if result.Num().BitLen() > maxBits || result.Denom().BitLen() > maxBits {
				return nil, fmt.Errorf("计算结果超过 %d 位二进制精度限制", maxBits)
			}
		}
		if remaining > 1 {
			factor.Mul(factor, factor)
			if factor.Num().BitLen() > maxBits || factor.Denom().BitLen() > maxBits {
				return nil, fmt.Errorf("计算结果超过 %d 位二进制精度限制", maxBits)
			}
		}
	}
	return result, nil
}

// Clipboard content is data: accept a signed numeric literal, never an expression.
func clipboardNumber(node ast.Expr) bool {
	if unary, ok := node.(*ast.UnaryExpr); ok {
		if unary.Op != token.ADD && unary.Op != token.SUB {
			return false
		}
		node = unary.X
	}
	literal, ok := node.(*ast.BasicLit)
	return ok && (literal.Kind == token.INT || literal.Kind == token.FLOAT)
}
