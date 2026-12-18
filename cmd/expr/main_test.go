package main

import (
	"bytes"
	"strings"
	"testing"

	"taosu/internal/calculator"
)

func TestFunctionOutput(t *testing.T) {
	for _, test := range []struct {
		expression, want string
	}{
		{"e", "≈ 2.718281828459045\n"},
		{"pi", "≈ 3.141592653589793\n"},
		{"rad(180)", "≈ 3.141592653589793\n"},
		{"deg(pi)", "≈ 180\n"},
		{"deg(rad(30))", "≈ 30\n"},
		{"sqrt(4)", "2\n0x2\n0b10\n"},
		{"pow(2,-3)", "0.125\n"},
		{"sqrt(2)", "≈ 1.4142135623730951\n"},
		{"sin(1)", "≈ 0.8414709848078965\n"},
		{"cos(0)", "1\n0x1\n0b1\n"},
		{"1/3", "≈ 0.3333333333333333\n精确值 1/3\n"},
	} {
		t.Run(test.expression, func(t *testing.T) {
			var output bytes.Buffer
			if err := printResult(test.expression, &output, &calculator.Memory{}); err != nil {
				t.Fatal(err)
			}
			if output.String() != test.want {
				t.Fatalf("got %q, want %q", output.String(), test.want)
			}
		})
	}
	var output bytes.Buffer
	if err := printResult("sqrt(-1)", &output, &calculator.Memory{}); err == nil || strings.TrimSpace(output.String()) != "" {
		t.Fatalf("invalid function output: %q, %v", output.String(), err)
	}
}

func TestAnswerContinuation(t *testing.T) {
	var output bytes.Buffer
	var memory calculator.Memory
	if err := printResult("ans", &output, &memory); err == nil {
		t.Fatal("ans was initialized without a previous result")
	}
	for _, expression := range []string{"1/3", "ans*3"} {
		output.Reset()
		if err := printResult(expression, &output, &memory); err != nil {
			t.Fatal(err)
		}
	}
	if output.String() != "1\n0x1\n0b1\n" {
		t.Fatal(output.String())
	}
	if err := printResult("1/0", &output, &memory); err == nil {
		t.Fatal("division by zero succeeded")
	}
	output.Reset()
	if err := printResult("ans+2", &output, &memory); err != nil {
		t.Fatal(err)
	}
	if output.String() != "3\n0x3\n0b11\n" {
		t.Fatal(output.String())
	}
}
