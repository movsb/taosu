package calculator

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestMemoryAnswerPrecisionAndConfirmation(t *testing.T) {
	var memory Memory
	if _, err := memory.Evaluate("ans"); err == nil || IsIncomplete(err) {
		t.Fatal("uninitialized ans should explain that no result has been confirmed", err)
	}
	for _, expression := range []string{"a", "an"} {
		if _, err := memory.Evaluate(expression); !IsIncomplete(err) {
			t.Fatal(expression, err)
		}
	}
	result, err := memory.Evaluate("1/3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := memory.Evaluate("ans"); err == nil {
		t.Fatal("preview replaced ans")
	}
	memory.Store("1/3", result)
	result, err = memory.Evaluate("ans*3")
	if err != nil || result.Decimal != "1" || result.Approximate {
		t.Fatal(result, err)
	}
	// A successful preview, a failed preview and an empty store all preserve ans.
	memory.Evaluate("123")
	memory.Evaluate("1/0")
	memory.Store("", Result{})
	result, err = memory.Evaluate("ans")
	if err != nil || result.Fraction != "1/3" {
		t.Fatal(result, err)
	}
	result, err = memory.Evaluate("-ans+ans+ans")
	if err != nil || result.Fraction != "1/3" {
		t.Fatal("ans was mutated during evaluation", result, err)
	}
	result, err = memory.Evaluate("ans")
	if err != nil || result.Fraction != "1/3" {
		t.Fatal(result, err)
	}
	result, err = memory.Evaluate("0xffff_ffff_ffff_ffff")
	if err != nil {
		t.Fatal(err)
	}
	memory.Store("0xffff_ffff_ffff_ffff", result)
	result, err = memory.Evaluate("ans+1")
	if err != nil || result.Decimal != "18446744073709551616" || result.Approximate {
		t.Fatal(result, err)
	}
	result, err = memory.Evaluate("sqrt(2)")
	if err != nil {
		t.Fatal(err)
	}
	memory.Store("sqrt(2)", result)
	continued, err := memory.Evaluate("ans")
	if err != nil || continued.Decimal != result.Decimal || !continued.Approximate || continued.Fraction != "" {
		t.Fatal(continued, err)
	}
}

func TestMemoryConcurrentAnswers(t *testing.T) {
	var memory Memory
	first, err := Evaluate("1/3")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Evaluate("2/3")
	if err != nil {
		t.Fatal(err)
	}
	memory.Store("1/3", first)
	var workers sync.WaitGroup
	for i := 0; i < 6; i++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			for j := 0; j < 100; j++ {
				if index%2 == 0 {
					memory.Store("1/3", first)
				} else {
					memory.Store("2/3", second)
				}
				history := memory.History()
				if len(history) == 0 || len(history) > 10 {
					t.Error("invalid concurrent history size", len(history))
					return
				}
				result, err := memory.Evaluate("ans*3")
				if err != nil || (result.Decimal != "1" && result.Decimal != "2") || result.Approximate {
					t.Error(result, err)
					return
				}
			}
		}(i)
	}
	workers.Wait()
}

func TestMemoryHistory(t *testing.T) {
	var memory Memory
	if len(memory.History()) != 0 {
		t.Fatal(memory.History())
	}
	for i := 0; i < 15; i++ {
		expression := strconv.Itoa(i)
		result, err := memory.Evaluate(expression)
		if err != nil {
			t.Fatal(err)
		}
		memory.Store(expression, result)
	}
	history := memory.History()
	if len(history) != 10 {
		t.Fatal(history)
	}
	for i, expression := range history {
		if expression != strconv.Itoa(14-i) {
			t.Fatal(history)
		}
	}
	history[0] = "changed snapshot"
	if memory.History()[0] != "14" {
		t.Fatal("history exposed internal storage")
	}
	memory.Evaluate("999")
	memory.Evaluate("1/0")
	memory.Store("1/0", Result{})
	if memory.History()[0] != "14" || len(memory.History()) != 10 {
		t.Fatal(memory.History())
	}
}

func TestMemoryClipboard(t *testing.T) {
	var memory Memory
	for _, test := range []struct{ text, expression, want string }{
		{" 12.5\n", "clip*2", "25"},
		{"-0xff", "clip+1", "-254"},
		{"0o377", "clip", "255"},
		{"0b11", "clip", "3"},
		{"1e-3", "clip*1000", "1"},
		{".25", "clip", "0.25"},
	} {
		reads := 0
		result, err := memory.Evaluate(test.expression, func() (string, error) {
			reads++
			return test.text, nil
		})
		if err != nil || result.Decimal != test.want || reads != 1 {
			t.Fatal(test, result, err, reads)
		}
	}
	reads := 0
	result, err := memory.Evaluate("clip-clip", func() (string, error) {
		reads++
		return strconv.Itoa(reads), nil
	})
	if err != nil || result.Decimal != "0" || reads != 1 {
		t.Fatal(result, err, reads)
	}
	memory.Evaluate("1+2", func() (string, error) {
		t.Fatal("read clipboard without clip")
		return "", nil
	})
	for _, text := range []string{"", "hello", "1+2", "ans", "clip", "sqrt(4)", "1/3", "'a'", strings.Repeat("9", MaxInput+1)} {
		if _, err := memory.Evaluate("clip", func() (string, error) { return text, nil }); err == nil {
			t.Fatal("accepted clipboard content", text)
		}
	}
	for _, prefix := range []string{"c", "cl", "cli"} {
		if _, err := memory.Evaluate(prefix); !IsIncomplete(err) {
			t.Fatal(prefix, err)
		}
	}
	if _, err := memory.Evaluate("clip"); err == nil {
		t.Fatal("missing clipboard reader accepted")
	}
	if _, err := memory.Evaluate("clip", func() (string, error) { return "", fmt.Errorf("denied") }); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatal(err)
	}
	result, err = memory.Evaluate("clip", func() (string, error) { return "0.1", nil })
	if err != nil {
		t.Fatal(err)
	}
	memory.Store("clip", result)
	result, err = memory.Evaluate("ans*10")
	if err != nil || result.Decimal != "1" || result.Approximate {
		t.Fatal(result, err)
	}
}
