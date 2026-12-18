// Command expr evaluates an argument or reads expressions interactively.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"taosu/internal/calculator"
	"taosu/internal/clipboard"
)

func printResult(expression string, output io.Writer, memory *calculator.Memory) error {
	result, err := memory.Evaluate(expression, clipboard.ReadText)
	if err != nil {
		return err
	}
	if result.Approximate {
		fmt.Fprintln(output, "≈", result.Decimal)
		if result.Fraction != "" {
			fmt.Fprintln(output, "精确值", result.Fraction)
		}
	} else {
		fmt.Fprintln(output, result.Decimal)
	}
	if result.Hex != "" {
		fmt.Fprintln(output, result.Hex)
		fmt.Fprintln(output, result.Binary)
	}
	memory.Store(expression, result)
	return nil
}

func main() {
	var memory calculator.Memory
	if len(os.Args) > 1 {
		if err := printResult(strings.Join(os.Args[1:], " "), os.Stdout, &memory); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	info, _ := os.Stdin.Stat()
	interactive := info != nil && info.Mode()&os.ModeCharDevice != 0
	scanner := bufio.NewScanner(os.Stdin)
	for {
		if interactive {
			fmt.Print("> ")
		}
		if !scanner.Scan() {
			break
		}
		expression := strings.TrimSpace(scanner.Text())
		if expression == "" {
			continue
		}
		if err := printResult(expression, os.Stdout, &memory); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
