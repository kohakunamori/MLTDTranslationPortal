package relay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// jsString retains lone UTF-16 surrogates when rewriting a JSON string.
// Go's ordinary decoder replaces them, while JSON.stringify preserves them.
type jsString []uint16

func stringValue(s string) jsString { return utf16.Encode([]rune(s)) }
func (s jsString) text() string     { return string(utf16.Decode(s)) }
func (s jsString) literal() string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(s); i++ {
		u := s[i]
		switch u {
		case '"', '\\':
			out.WriteByte('\\')
			out.WriteByte(byte(u))
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if u < 32 {
				fmt.Fprintf(&out, `\u%04x`, u)
			} else if u >= 0xd800 && u <= 0xdbff && i+1 < len(s) && s[i+1] >= 0xdc00 && s[i+1] <= 0xdfff {
				out.WriteRune(utf16.DecodeRune(rune(u), rune(s[i+1])))
				i++
			} else if u >= 0xd800 && u <= 0xdfff {
				fmt.Fprintf(&out, `\u%04x`, u)
			} else {
				out.WriteRune(rune(u))
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

func (s jsString) MarshalJSON() ([]byte, error) { return []byte(s.literal()), nil }
func (s jsString) String() string               { return s.text() }

type property struct {
	key   jsString
	value *jsonNode
}
type jsonNode struct {
	kind       byte
	str        jsString
	number     float64
	boolean    bool
	array      []*jsonNode
	props      []property
	rawProps   []property
	start, end int
}

func (n *jsonNode) get(key string) *jsonNode {
	return n.getJS(stringValue(key))
}

func (n *jsonNode) getJS(key jsString) *jsonNode {
	if n == nil || n.kind != '{' {
		return nil
	}
	for _, p := range n.props {
		if equalJS(p.key, key) {
			return p.value
		}
	}
	return nil
}

func (n *jsonNode) set(key string, value *jsonNode) {
	n.setJS(stringValue(key), value)
}

func equalJS(a, b jsString) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func trimJS(value jsString) jsString {
	space := func(unit uint16) bool {
		return unit >= 0x2000 && unit <= 0x200a ||
			strings.ContainsRune(" \t\r\n\v\f\u00a0\u1680\u2028\u2029\u202f\u205f\u3000\ufeff", rune(unit))
	}
	start, end := 0, len(value)
	for start < end && space(value[start]) {
		start++
	}
	for end > start && space(value[end-1]) {
		end--
	}
	return value[start:end]
}

func (n *jsonNode) setJS(key jsString, value *jsonNode) {
	for i, p := range n.props {
		if equalJS(p.key, key) {
			n.props[i].value = value
			return
		}
	}
	n.props = append(n.props, property{key, value})
}

func (n *jsonNode) jsString() jsString {
	if n == nil {
		return stringValue("undefined")
	}
	switch n.kind {
	case 's':
		return n.str
	case 'n':
		return stringValue("null")
	case 'b':
		return stringValue(strconv.FormatBool(n.boolean))
	case '#':
		return stringValue(numberString(n.number))
	case '{':
		return stringValue("[object Object]")
	case '[':
		result := jsString{}
		for i, item := range n.array {
			if i > 0 {
				result = append(result, ',')
			}
			if item.kind != 'n' {
				result = append(result, item.jsString()...)
			}
		}
		return result
	}
	return stringValue("")
}

func numberString(n float64) string {
	if n == 0 {
		return "0"
	}
	if math.IsInf(n, 1) {
		return "Infinity"
	}
	if math.IsInf(n, -1) {
		return "-Infinity"
	}
	if math.IsNaN(n) {
		return "NaN"
	}
	raw, err := json.Marshal(n)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func stringNode(s jsString) *jsonNode { return &jsonNode{kind: 's', str: s} }
func oldString(n *jsonNode) any {
	if n != nil && n.kind == 's' {
		return n.str
	}
	return nil
}

type parser struct {
	text string
	pos  int
}

func (p *parser) space() {
	for p.pos < len(p.text) && strings.ContainsRune(" \t\r\n", rune(p.text[p.pos])) {
		p.pos++
	}
}

func parseJSON(text string) (*jsonNode, error) {
	if !json.Valid([]byte(text)) {
		var value any
		err := json.Unmarshal([]byte(text), &value)
		return nil, err
	}
	p := parser{text: text}
	return p.value(), nil
}

func (p *parser) quoted() jsString {
	p.pos++
	result := jsString{}
	for p.pos < len(p.text) {
		c := p.text[p.pos]
		if c == '"' {
			p.pos++
			return result
		}
		if c == '\\' {
			p.pos++
			c = p.text[p.pos]
			p.pos++
			switch c {
			case 'u':
				value, err := strconv.ParseUint(p.text[p.pos:p.pos+4], 16, 16)
				if err != nil {
					panic(err)
				}
				result = append(result, uint16(value))
				p.pos += 4
			case 'b':
				result = append(result, '\b')
			case 'f':
				result = append(result, '\f')
			case 'n':
				result = append(result, '\n')
			case 'r':
				result = append(result, '\r')
			case 't':
				result = append(result, '\t')
			default:
				result = append(result, uint16(c))
			}
		} else {
			r, size := utf8.DecodeRuneInString(p.text[p.pos:])
			p.pos += size
			if r > 0xffff {
				a, b := utf16.EncodeRune(r)
				result = append(result, uint16(a), uint16(b))
			} else {
				result = append(result, uint16(r))
			}
		}
	}
	panic("validated JSON string did not terminate")
}

func (p *parser) value() *jsonNode {
	p.space()
	n := &jsonNode{start: p.pos}
	switch p.text[p.pos] {
	case '"':
		n.kind = 's'
		n.str = p.quoted()
	case '{':
		n.kind = '{'
		p.pos++
		p.space()
		for p.text[p.pos] != '}' {
			key := p.quoted()
			p.space()
			p.pos++
			value := p.value()
			n.rawProps = append(n.rawProps, property{key, value})
			n.setJS(key, value)
			p.space()
			if p.text[p.pos] == ',' {
				p.pos++
				p.space()
			}
		}
		p.pos++
	case '[':
		n.kind = '['
		p.pos++
		p.space()
		for p.text[p.pos] != ']' {
			n.array = append(n.array, p.value())
			p.space()
			if p.text[p.pos] == ',' {
				p.pos++
			}
		}
		p.pos++
	case 'n':
		n.kind = 'n'
		p.pos += 4
	case 't':
		n.kind = 'b'
		n.boolean = true
		p.pos += 4
	case 'f':
		n.kind = 'b'
		p.pos += 5
	default:
		n.kind = '#'
		begin := p.pos
		for p.pos < len(p.text) && !strings.ContainsRune(" \t\r\n,]}", rune(p.text[p.pos])) {
			p.pos++
		}
		var err error
		n.number, err = strconv.ParseFloat(p.text[begin:p.pos], 64)
		if err != nil && !math.IsInf(n.number, 0) {
			panic(err)
		}
	}
	n.end = p.pos
	return n
}

// JSON.stringify orders integer property names first, retaining insertion
// order for all other names. Duplicate keys keep their first position.
func orderedProps(props []property) []property {
	numeric, other := []property{}, []property{}
	for _, p := range props {
		key := p.key.text()
		v, err := strconv.ParseUint(key, 10, 32)
		if err == nil && v < math.MaxUint32 && strconv.FormatUint(v, 10) == key {
			numeric = append(numeric, p)
		} else {
			other = append(other, p)
		}
	}
	sort.SliceStable(numeric, func(i, j int) bool {
		a, _ := strconv.ParseUint(numeric[i].key.text(), 10, 32)
		b, _ := strconv.ParseUint(numeric[j].key.text(), 10, 32)
		return a < b
	})
	return append(numeric, other...)
}

func (n *jsonNode) render(out *bytes.Buffer, depth int) {
	indent := func(level int) { out.WriteString(strings.Repeat("  ", level)) }
	switch n.kind {
	case 's':
		out.WriteString(n.str.literal())
	case 'n':
		out.WriteString("null")
	case 'b':
		out.WriteString(strconv.FormatBool(n.boolean))
	case '#':
		if math.IsNaN(n.number) || math.IsInf(n.number, 0) {
			out.WriteString("null")
		} else {
			out.WriteString(numberString(n.number))
		}
	case '[':
		out.WriteByte('[')
		for i, item := range n.array {
			if i == 0 {
				out.WriteByte('\n')
			} else {
				out.WriteString(",\n")
			}
			indent(depth + 1)
			item.render(out, depth+1)
		}
		if len(n.array) > 0 {
			out.WriteByte('\n')
			indent(depth)
		}
		out.WriteByte(']')
	case '{':
		out.WriteByte('{')
		props := orderedProps(n.props)
		for i, p := range props {
			if i == 0 {
				out.WriteByte('\n')
			} else {
				out.WriteString(",\n")
			}
			indent(depth + 1)
			out.WriteString(p.key.literal())
			out.WriteString(": ")
			p.value.render(out, depth+1)
		}
		if len(props) > 0 {
			out.WriteByte('\n')
			indent(depth)
		}
		out.WriteByte('}')
	}
}

func (n *jsonNode) pretty() string {
	var out bytes.Buffer
	n.render(&out, 0)
	out.WriteByte('\n')
	return out.String()
}
