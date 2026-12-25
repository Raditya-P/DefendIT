package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxCondition bounds the recursion of the parser, which follows the brackets of its input.
const maxCondition = 2000

type article struct {
	sku, name string
	units     int
	published bool
}

var articles = []article{
	{"BX-10", "Box, small", 140, true},
	{"BX-20", "Box, large", 65, true},
	{"TP-01", "Tape, clear", 300, true},
	{"PR-77", "Smart parcel locker (not announced)", 4, false},
}

// selectArticles runs the query of the stock page over the table above. No database is behind it:
// it understands just enough of a WHERE clause that a condition smuggled in through sku works.
func selectArticles(sku string) ([]article, error) {
	condition := "published = 1 AND sku = '" + sku + "'"
	if len(condition) > maxCondition {
		return nil, errors.New("statement too long")
	}
	tokens, err := scan(condition)
	if err != nil {
		return nil, err
	}

	var found []article
	for _, row := range articles {
		q := query{tokens: tokens, row: row}
		match, err := q.or()
		if err != nil {
			return nil, err
		}
		if q.next < len(q.tokens) {
			return nil, syntaxError(q.tokens[q.next].text)
		}
		if match {
			found = append(found, row)
		}
	}
	return found, nil
}

func syntaxError(near string) error {
	return fmt.Errorf("SQL error: syntax error near %q in SELECT name, units FROM articles WHERE ...", near)
}

type token struct {
	text   string
	quoted bool
}

func scan(text string) ([]token, error) {
	var tokens []token
	for len(text) > 0 {
		switch c := text[0]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			text = text[1:]
		case c == '#' || strings.HasPrefix(text, "--"):
			_, text, _ = strings.Cut(text, "\n")
		case c == '\'':
			value, rest, err := scanString(text[1:])
			if err != nil {
				return nil, err
			}
			tokens, text = append(tokens, token{value, true}), rest
		case strings.HasPrefix(text, "<>"), strings.HasPrefix(text, "!="):
			tokens, text = append(tokens, token{text: "<>"}), text[2:]
		case wordByte(c):
			end := 1
			for end < len(text) && wordByte(text[end]) {
				end++
			}
			tokens, text = append(tokens, token{text: strings.ToUpper(text[:end])}), text[end:]
		default:
			tokens, text = append(tokens, token{text: text[:1]}), text[1:]
		}
	}
	return tokens, nil
}

func scanString(text string) (value, rest string, err error) {
	var out strings.Builder
	for {
		part, after, closed := strings.Cut(text, "'")
		if !closed {
			return "", "", errors.New("SQL error: unterminated quoted string in SELECT name, units FROM articles WHERE ...")
		}
		out.WriteString(part)
		if !strings.HasPrefix(after, "'") {
			return out.String(), after, nil
		}
		out.WriteByte('\'')
		text = after[1:]
	}
}

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

type query struct {
	tokens []token
	next   int
	row    article
}

func (q *query) take(text string) bool {
	if q.next < len(q.tokens) && !q.tokens[q.next].quoted && q.tokens[q.next].text == text {
		q.next++
		return true
	}
	return false
}

func (q *query) or() (bool, error) {
	result, err := q.and()
	for err == nil && q.take("OR") {
		var right bool
		right, err = q.and()
		result = result || right
	}
	return result, err
}

func (q *query) and() (bool, error) {
	result, err := q.not()
	for err == nil && q.take("AND") {
		var right bool
		right, err = q.not()
		result = result && right
	}
	return result, err
}

func (q *query) not() (bool, error) {
	if q.take("NOT") {
		result, err := q.not()
		return !result, err
	}
	if q.take("(") {
		result, err := q.or()
		if err == nil && !q.take(")") {
			err = syntaxError("(")
		}
		return result, err
	}
	return q.comparison()
}

func (q *query) comparison() (bool, error) {
	left, err := q.operand()
	if err != nil {
		return false, err
	}
	for _, operator := range []string{"=", "<>", "<", ">"} {
		if !q.take(operator) {
			continue
		}
		right, err := q.operand()
		if err != nil {
			return false, err
		}
		order := compare(left, right)
		switch operator {
		case "=":
			return order == 0, nil
		case "<>":
			return order != 0, nil
		case "<":
			return order < 0, nil
		default:
			return order > 0, nil
		}
	}
	number, err := strconv.Atoi(left)
	return err == nil && number != 0, nil
}

func (q *query) operand() (string, error) {
	if q.next == len(q.tokens) {
		return "", syntaxError("end of input")
	}
	t := q.tokens[q.next]
	q.next++
	if t.quoted {
		return t.text, nil
	}
	switch t.text {
	case "SKU":
		return q.row.sku, nil
	case "NAME":
		return q.row.name, nil
	case "UNITS":
		return strconv.Itoa(q.row.units), nil
	case "PUBLISHED":
		if q.row.published {
			return "1", nil
		}
		return "0", nil
	}
	if _, err := strconv.Atoi(t.text); err != nil {
		return "", syntaxError(t.text)
	}
	return t.text, nil
}

func compare(left, right string) int {
	a, errA := strconv.Atoi(left)
	b, errB := strconv.Atoi(right)
	if errA == nil && errB == nil {
		return a - b
	}
	return strings.Compare(left, right)
}
