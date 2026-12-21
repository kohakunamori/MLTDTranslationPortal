package builddata

import (
	"strings"
	"time"
)

// The submission contract is Number.isFinite(Date.parse(value)). Keep the
// ECMAScript ISO path and V8's documented legacy token/composition semantics;
// stricter RFC-only parsing would reject previously accepted persisted records.
// Reference: https://github.com/v8/v8/tree/main/src/date (see V8-LICENSE).
type javascriptDateToken struct {
	kind   byte
	text   string
	number int
}
type javascriptDateParser struct {
	tokens     []javascriptDateToken
	pos        int
	date       []int
	clock      []int
	month      int
	ampm       int
	zoneSign   int
	zoneHour   int
	zoneMinute int
	iso        bool
}

func validJavascriptDate(value string) bool {
	p := javascriptDateParser{
		tokens: tokenizeJavascriptDate(value), ampm: -1,
		zoneHour: -1, zoneMinute: -1,
	}
	token, valid := p.parseISO()
	if !valid {
		return false
	}
	readNumber := len(p.date) > 0
	for token.kind != 'e' {
		switch token.kind {
		case 'n':
			readNumber = true
			n := token.number
			if p.skip(':') {
				if p.skip(':') {
					if len(p.clock) != 0 {
						return false
					}
					p.clock = append(p.clock, n, 0)
				} else {
					if !p.addClock(n) {
						return false
					}
					p.skip('.')
				}
			} else if p.skip('.') && p.expectClock(n) {
				if !p.addClock(n) || p.peek().kind != 'n' {
					return false
				}
				if !p.finishClock(javascriptMilliseconds(p.next())) {
					return false
				}
			} else if p.zoneHour >= 0 && p.zoneMinute < 0 && n <= 59 {
				p.zoneMinute = n
			} else if p.expectClock(n) {
				if !p.finishClock(n) {
					return false
				}
				next := p.peek()
				if next.kind != 'e' && next.kind != 'w' && next.kind != '+' &&
					next.kind != '-' && !(next.kind == 'z' && next.text == "z") {
					return false
				}
			} else {
				if len(p.date) >= 3 {
					return false
				}
				p.date = append(p.date, n)
				p.skip('-')
			}
		case 'm':
			p.month = token.number
			p.skip('-')
		case 'a':
			if len(p.clock) != 0 {
				p.ampm = token.number
			} else if readNumber || p.peek().kind == 'n' {
				return false
			}
		case 'z':
			if readNumber {
				p.setZone(token.number)
			} else if p.peek().kind == 'n' {
				return false
			}
		case 'k', 't':
			if readNumber || p.peek().kind == 'n' {
				return false
			}
		case '+', '-':
			if (p.zoneHour == 0 && p.zoneMinute == 0) || len(p.clock) > 0 {
				p.zoneSign = 1
				if token.kind == '-' {
					p.zoneSign = -1
				}
				number := javascriptDateToken{}
				if p.peek().kind == 'n' {
					number = p.next()
				}
				readNumber = true
				if p.peek().kind == ':' {
					p.zoneHour, p.zoneMinute = number.number, -1
				} else if len(number.text) == 1 || len(number.text) == 2 {
					p.zoneHour, p.zoneMinute = number.number, 0
				} else if len(number.text) == 3 || len(number.text) == 4 {
					p.zoneHour, p.zoneMinute = number.number/100, number.number%100
				} else {
					return false
				}
			} else if readNumber {
				return false
			}
		case ')':
			if readNumber {
				return false
			}
		}
		token = p.next()
	}
	return p.finite()
}

func (p *javascriptDateParser) peek() javascriptDateToken {
	if p.pos >= len(p.tokens) {
		return javascriptDateToken{kind: 'e'}
	}
	return p.tokens[p.pos]
}
func (p *javascriptDateParser) next() javascriptDateToken {
	token := p.peek()
	if token.kind != 'e' {
		p.pos++
	}
	return token
}
func (p *javascriptDateParser) skip(kind byte) bool {
	if p.peek().kind != kind {
		return false
	}
	p.next()
	return true
}
func (p *javascriptDateParser) fixed(digits, minimum, maximum int) bool {
	token := p.peek()
	return token.kind == 'n' && len(token.text) == digits &&
		token.number >= minimum && token.number <= maximum
}
func (p *javascriptDateParser) parseISO() (javascriptDateToken, bool) {
	token := p.peek()
	if token.kind == '+' || token.kind == '-' {
		sign := p.next()
		if !p.fixed(6, 0, 999999) {
			return sign, true
		}
		year := p.next().number
		if sign.kind == '-' {
			if year == 0 {
				return sign, true
			}
			year = -year
		}
		p.date = append(p.date, year)
	} else if p.fixed(4, 0, 9999) {
		p.date = append(p.date, p.next().number)
	} else {
		return p.next(), true
	}
	if p.skip('-') {
		if !p.fixed(2, 1, 12) {
			return p.next(), true
		}
		p.date = append(p.date, p.next().number)
		if p.skip('-') {
			if !p.fixed(2, 1, 31) {
				return p.next(), true
			}
			p.date = append(p.date, p.next().number)
		}
	}
	if p.peek().kind != 't' {
		if p.peek().kind != 'e' {
			return p.next(), true
		}
		p.setZone(0)
		p.iso = true
		return p.next(), true
	}
	p.next()
	if !p.fixed(2, 0, 24) {
		return token, false
	}
	hour := p.next().number
	p.clock = append(p.clock, hour)
	if !p.skip(':') || !p.fixed(2, 0, 59) {
		return token, false
	}
	minute := p.next().number
	if hour == 24 && minute != 0 {
		return token, false
	}
	p.clock = append(p.clock, minute)
	if p.skip(':') {
		if !p.fixed(2, 0, 59) {
			return token, false
		}
		second := p.next().number
		if hour == 24 && second != 0 {
			return token, false
		}
		p.clock = append(p.clock, second)
		if p.skip('.') {
			if p.peek().kind != 'n' {
				return token, false
			}
			fraction := p.next()
			if hour == 24 && fraction.number != 0 {
				return token, false
			}
			p.clock = append(p.clock, javascriptMilliseconds(fraction))
		}
	}
	if next := p.peek(); next.kind == 'z' && next.text == "z" {
		p.next()
		p.setZone(0)
	} else if next.kind == '+' || next.kind == '-' {
		p.zoneSign = 1
		if p.next().kind == '-' {
			p.zoneSign = -1
		}
		if p.fixed(4, 0, 2359) {
			n := p.next().number
			if n%100 > 59 {
				return token, false
			}
			p.zoneHour, p.zoneMinute = n/100, n%100
		} else {
			if !p.fixed(2, 0, 23) {
				return token, false
			}
			p.zoneHour = p.next().number
			if !p.skip(':') || !p.fixed(2, 0, 59) {
				return token, false
			}
			p.zoneMinute = p.next().number
		}
	}
	if p.peek().kind != 'e' {
		return token, false
	}
	p.iso = true
	return p.next(), true
}
func (p *javascriptDateParser) addClock(number int) bool {
	if len(p.clock) >= 4 {
		return false
	}
	p.clock = append(p.clock, number)
	return true
}
func (p *javascriptDateParser) finishClock(number int) bool {
	if !p.addClock(number) {
		return false
	}
	for len(p.clock) < 4 {
		p.clock = append(p.clock, 0)
	}
	return true
}
func (p *javascriptDateParser) expectClock(number int) bool {
	return (len(p.clock) == 1 || len(p.clock) == 2) && number <= 59 ||
		len(p.clock) == 3 && number <= 999
}
func (p *javascriptDateParser) setZone(offset int) {
	p.zoneSign = 1
	if offset < 0 {
		p.zoneSign, offset = -1, -offset
	}
	p.zoneHour, p.zoneMinute = offset, 0
}
func (p *javascriptDateParser) finite() bool {
	if len(p.date) == 0 {
		return false
	}
	for len(p.date) < 3 {
		p.date = append(p.date, 1)
	}
	year, month, day := p.date[0], p.date[1], p.date[2]
	if p.month != 0 {
		month = p.month
		if p.date[0] < 1 || p.date[0] > 31 {
			year, day = p.date[0], p.date[1]
		} else {
			year, day = p.date[1], p.date[0]
		}
	} else if !p.iso && p.date[0] >= 1 && p.date[0] <= 31 {
		year, month, day = p.date[2], p.date[0], p.date[1]
	}
	if !p.iso {
		if year >= 0 && year <= 49 {
			year += 2000
		} else if year >= 50 && year <= 99 {
			year += 1900
		}
	}
	if year < -300000 || year > 300000 || month < 1 || month > 12 || day < 1 || day > 31 {
		return false
	}
	for len(p.clock) < 4 {
		p.clock = append(p.clock, 0)
	}
	hour, minute, second, millis := p.clock[0], p.clock[1], p.clock[2], p.clock[3]
	if p.ampm >= 0 {
		if hour > 12 {
			return false
		}
		hour = hour%12 + p.ampm
	}
	if hour > 23 || minute > 59 || second > 59 || millis > 999 {
		if hour != 24 || minute != 0 || second != 0 || millis != 0 {
			return false
		}
	}
	location := time.Local
	if p.zoneSign != 0 {
		location = time.UTC
	}
	timestamp := time.Date(year, time.Month(month), day, hour, minute, second, millis*1000000, location)
	ms := float64(timestamp.Unix())*1000 + float64(timestamp.Nanosecond()/1000000)
	if p.zoneSign != 0 {
		zoneHour, zoneMinute := p.zoneHour, p.zoneMinute
		if zoneHour < 0 {
			zoneHour = 0
		}
		if zoneMinute < 0 {
			zoneMinute = 0
		}
		offset := int64(zoneHour)*3600 + int64(zoneMinute)*60
		if offset > 2147483647 {
			return false
		}
		ms -= float64(int64(p.zoneSign)*offset) * 1000
	}
	return ms >= -8640000000000000 && ms <= 8640000000000000
}
func javascriptMilliseconds(token javascriptDateToken) int {
	// Match V8's bounded numeral reader, including very long fractions.
	length, number := len(token.text), token.number
	if length > 9 {
		length = 9
	}
	for length < 3 {
		number *= 10
		length++
	}
	for length > 3 {
		number /= 10
		length--
	}
	return number
}
func tokenizeJavascriptDate(value string) []javascriptDateToken {
	runes := []rune(value)
	tokens := make([]javascriptDateToken, 0, len(runes)/2)
	for i := 0; i < len(runes) && runes[i] != 0; {
		start, current := i, runes[i]
		if current >= '0' && current <= '9' {
			number := 0
			for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
				if i-start < 9 {
					number = number*10 + int(runes[i]-'0')
				}
				i++
			}
			tokens = append(tokens, javascriptDateToken{kind: 'n', text: string(runes[start:i]), number: number})
		} else if javascriptDateSpace(current) {
			i++
			tokens = append(tokens, javascriptDateToken{kind: 'w'})
		} else if current >= 'A' {
			i++
			for i < len(runes) && runes[i] >= 'A' && !javascriptDateSpace(runes[i]) {
				i++
			}
			word := strings.ToLower(string(runes[start:i]))
			token := javascriptDateToken{kind: 'k', text: word}
			if len(word) >= 3 {
				for month, name := range []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"} {
					if strings.HasPrefix(word, name) {
						token.kind, token.number = 'm', month+1
						break
					}
				}
			}
			if token.kind == 'k' {
				switch word {
				case "am":
					token.kind, token.number = 'a', 0
				case "pm":
					token.kind, token.number = 'a', 12
				case "t":
					token.kind = 't'
				case "z", "ut", "utc", "gmt":
					token.kind = 'z'
				case "cdt", "est":
					token.kind, token.number = 'z', -5
				case "cst", "mdt":
					token.kind, token.number = 'z', -6
				case "edt":
					token.kind, token.number = 'z', -4
				case "mst", "pdt":
					token.kind, token.number = 'z', -7
				case "pst":
					token.kind, token.number = 'z', -8
				}
			}
			tokens = append(tokens, token)
		} else if current == '(' {
			depth := 1
			i++
			for i < len(runes) && runes[i] != 0 && depth > 0 {
				if runes[i] == '(' {
					depth++
				} else if runes[i] == ')' {
					depth--
				}
				i++
			}
			tokens = append(tokens, javascriptDateToken{kind: '?'})
		} else {
			i++
			kind := byte('?')
			if strings.ContainsRune(":+-.)", current) {
				kind = byte(current)
			}
			tokens = append(tokens, javascriptDateToken{kind: kind})
		}
	}
	return tokens
}
func javascriptDateSpace(value rune) bool {
	return value >= 0x2000 && value <= 0x200A ||
		strings.ContainsRune(" \t\r\n\v\f\u00A0\u1680\u2028\u2029\u202F\u205F\u3000\uFEFF", value)
}
