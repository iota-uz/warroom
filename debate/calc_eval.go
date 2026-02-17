package debate

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// EvaluateExpression evaluates a restricted arithmetic expression used by calculate tool.
// Supported operators: + - * / % ** and functions abs, min, max, round.
func EvaluateExpression(input string) (float64, error) {
	p := newCalcParser(input)
	v, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	p.skipWS()
	if !p.eof() {
		return 0, fmt.Errorf("unexpected token at %d", p.pos)
	}
	return v, nil
}

type calcParser struct {
	src string
	pos int
}

func newCalcParser(s string) *calcParser { return &calcParser{src: s} }

func (p *calcParser) eof() bool { return p.pos >= len(p.src) }

func (p *calcParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

func (p *calcParser) skipWS() {
	for !p.eof() && unicode.IsSpace(rune(p.peek())) {
		p.pos++
	}
}

func (p *calcParser) match(s string) bool {
	p.skipWS()
	if strings.HasPrefix(p.src[p.pos:], s) {
		p.pos += len(s)
		return true
	}
	return false
}

func (p *calcParser) parseExpr() (float64, error) { return p.parseAddSub() }

func (p *calcParser) parseAddSub() (float64, error) {
	left, err := p.parseMulDiv()
	if err != nil {
		return 0, err
	}
	for {
		if p.match("+") {
			right, err := p.parseMulDiv()
			if err != nil {
				return 0, err
			}
			left += right
			continue
		}
		if p.match("-") {
			right, err := p.parseMulDiv()
			if err != nil {
				return 0, err
			}
			left -= right
			continue
		}
		return left, nil
	}
}

func (p *calcParser) parseMulDiv() (float64, error) {
	left, err := p.parsePow()
	if err != nil {
		return 0, err
	}
	for {
		if p.match("*") {
			if p.match("*") {
				// handled in parsePow; rollback one char for deterministic error.
				p.pos -= 2
				return left, nil
			}
			right, err := p.parsePow()
			if err != nil {
				return 0, err
			}
			left *= right
			continue
		}
		if p.match("/") {
			right, err := p.parsePow()
			if err != nil {
				return 0, err
			}
			if right == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			left /= right
			continue
		}
		if p.match("%") {
			right, err := p.parsePow()
			if err != nil {
				return 0, err
			}
			if right == 0 {
				return 0, fmt.Errorf("modulo by zero")
			}
			left = math.Mod(left, right)
			continue
		}
		return left, nil
	}
}

func (p *calcParser) parsePow() (float64, error) {
	left, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	if p.match("**") {
		right, err := p.parsePow()
		if err != nil {
			return 0, err
		}
		return math.Pow(left, right), nil
	}
	return left, nil
}

func (p *calcParser) parseUnary() (float64, error) {
	if p.match("+") {
		return p.parseUnary()
	}
	if p.match("-") {
		v, err := p.parseUnary()
		return -v, err
	}
	return p.parsePrimary()
}

func (p *calcParser) parsePrimary() (float64, error) {
	p.skipWS()
	if p.match("(") {
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		if !p.match(")") {
			return 0, fmt.Errorf("expected )")
		}
		return v, nil
	}
	if isIdentStart(p.peek()) {
		name := p.parseIdent()
		if !p.match("(") {
			return 0, fmt.Errorf("expected ( after %s", name)
		}
		args, err := p.parseArgs()
		if err != nil {
			return 0, err
		}
		return evalFunc(name, args)
	}
	return p.parseNumber()
}

func (p *calcParser) parseArgs() ([]float64, error) {
	var out []float64
	if p.match(")") {
		return out, nil
	}
	for {
		v, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if p.match(")") {
			return out, nil
		}
		if !p.match(",") {
			return nil, fmt.Errorf("expected , or )")
		}
	}
}

func (p *calcParser) parseNumber() (float64, error) {
	p.skipWS()
	start := p.pos
	dot := false
	for !p.eof() {
		ch := p.peek()
		if ch == '.' {
			if dot {
				break
			}
			dot = true
			p.pos++
			continue
		}
		if ch < '0' || ch > '9' {
			break
		}
		p.pos++
	}
	if start == p.pos {
		return 0, fmt.Errorf("expected number at %d", p.pos)
	}
	return strconv.ParseFloat(p.src[start:p.pos], 64)
}

func (p *calcParser) parseIdent() string {
	start := p.pos
	for !p.eof() && isIdentPart(p.peek()) {
		p.pos++
	}
	return strings.ToLower(p.src[start:p.pos])
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func evalFunc(name string, args []float64) (float64, error) {
	switch name {
	case "abs":
		if len(args) != 1 {
			return 0, fmt.Errorf("abs expects 1 arg")
		}
		return math.Abs(args[0]), nil
	case "min":
		if len(args) < 1 {
			return 0, fmt.Errorf("min expects >=1 arg")
		}
		m := args[0]
		for _, v := range args[1:] {
			if v < m {
				m = v
			}
		}
		return m, nil
	case "max":
		if len(args) < 1 {
			return 0, fmt.Errorf("max expects >=1 arg")
		}
		m := args[0]
		for _, v := range args[1:] {
			if v > m {
				m = v
			}
		}
		return m, nil
	case "round":
		if len(args) == 1 {
			return math.Round(args[0]), nil
		}
		if len(args) == 2 {
			pow := math.Pow(10, args[1])
			return math.Round(args[0]*pow) / pow, nil
		}
		return 0, fmt.Errorf("round expects 1 or 2 args")
	default:
		return 0, fmt.Errorf("unsupported function: %s", name)
	}
}
