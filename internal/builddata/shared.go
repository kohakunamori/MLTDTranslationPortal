package builddata

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"sync"

	"mltd-portal/shared"
)

type Object = map[string]any

type Settings struct {
	Out, AssetsRepo, ClientRepo, Ref, ImageBase           string
	AssetsRoot, ClientRoot, ImageTasks, GeneratedAt       string
	MaxRowsPerPage, PortalCommit, CompleteOriginalsRoot   string
	Check, Strict, HydrateOriginals, AllowIncompleteSongs bool
	SongDetails                                           Object
}

func DefaultSettings() Settings {
	return Settings{Out: "public/data", AssetsRepo: "kohakunamori/MLTDTranslationAssets",
		ClientRepo: "kohakunamori/MLTDTranslationClient", Ref: "main", AllowIncompleteSongs: true}
}

type Bundle struct {
	Record     Object
	Rows       []Object
	SlotBased  bool
	sourceRows []sourceRow
}

type Output struct {
	Files           map[string][]byte
	Portal          Object
	Warnings, Notes []string
}

type ImageOptions struct {
	AssetsRoot, CompleteOriginalsRoot, ImageBase string
	Warnings, Notes                              *[]string
	Metadata                                     *Metadata
}

type Metadata struct {
	Data                                                               Object
	CategoryRules, DomainMeta, ImageCategoryRules, DirectoryByCategory Object
	CategoryOrder, DomainOrder, ImageCategoryOrder                     []string
	Idols                                                              []Object
	Speakers                                                           Object
	IdolMap                                                            map[string]Object
}

type SongResolver func(string) Object

func Decode(raw []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value any
	if err := d.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple JSON values")
		}
		return nil, err
	}
	return value, nil
}

func ReadJSON(path string) (any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(raw)
}

func RenderDocument(value any) ([]byte, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("document must be an object")
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	compact := func(value any) ([]byte, error) {
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			return nil, err
		}
		return bytes.TrimSuffix(encoded.Bytes(), []byte{'\n'}), nil
	}
	var out bytes.Buffer
	out.WriteString("{\n")
	for i, key := range keys {
		if i > 0 {
			out.WriteString(",\n")
		}
		name, err := compact(key)
		if err != nil {
			return nil, err
		}
		out.WriteString("  ")
		out.Write(name)
		out.WriteString(": ")
		item := object[key]
		rows := Arr(item)
		multiline := false
		if len(rows) > 0 && rows[0] != nil {
			switch rows[0].(type) {
			case map[string]any, []any, []Object, []string:
				multiline = true
			}
		}
		if multiline {
			out.WriteString("[\n")
			for j, row := range rows {
				if j > 0 {
					out.WriteString(",\n")
				}
				raw, err := compact(row)
				if err != nil {
					return nil, err
				}
				out.WriteString("    ")
				out.Write(raw)
			}
			out.WriteString("\n  ]")
		} else {
			raw, err := compact(item)
			if err != nil {
				return nil, err
			}
			out.Write(raw)
		}
	}
	out.WriteString("\n}\n")
	return out.Bytes(), nil
}

func PutDocument(files map[string][]byte, path string, value any) error {
	if _, exists := files[path]; exists {
		return fmt.Errorf("duplicate output %s", path)
	}
	raw, err := RenderDocument(value)
	if err != nil {
		return err
	}
	files[path] = raw
	return nil
}

func Obj(value any) Object {
	if object, ok := value.(map[string]any); ok && object != nil {
		return object
	}
	return Object{}
}

func Arr(value any) []any {
	if values, ok := value.([]any); ok && values != nil {
		return values
	}
	if rows, ok := value.([]Object); ok {
		values := make([]any, len(rows))
		for i, row := range rows {
			values[i] = row
		}
		return values
	}
	if strings, ok := value.([]string); ok {
		values := make([]any, len(strings))
		for i, s := range strings {
			values[i] = s
		}
		return values
	}
	return []any{}
}

func Rows(value any) []Object {
	rows := make([]Object, 0, len(Arr(value)))
	for _, raw := range Arr(value) {
		rows = append(rows, Obj(raw))
	}
	return rows
}

func Str(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	if n, ok := value.(json.Number); ok {
		return string(n)
	}
	if _, ok := value.(map[string]any); ok {
		return "[object Object]"
	}
	if values, ok := value.([]any); ok {
		var out bytes.Buffer
		for i, item := range values {
			if i > 0 {
				out.WriteByte(',')
			}
			out.WriteString(Str(item))
		}
		return out.String()
	}
	return fmt.Sprint(value)
}

func Num(value any) float64 {
	switch n := value.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case bool:
		if n {
			return 1
		}
		return 0
	case nil:
		return 0
	}
	s := Str(value)
	if s == "" {
		return 0
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return n
}

func Int(value any) int {
	n := Num(value)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return int(n)
}

func Truth(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int, int64, float64, json.Number:
		n := Num(v)
		return n != 0 && !math.IsNaN(n)
	default:
		return true
	}
}

func Clone(value any) any {
	switch v := value.(type) {
	case map[string]any:
		copy := make(Object, len(v))
		for k, item := range v {
			copy[k] = Clone(item)
		}
		return copy
	case []any:
		copy := make([]any, len(v))
		for i, item := range v {
			copy[i] = Clone(item)
		}
		return copy
	case []Object:
		copy := make([]Object, len(v))
		for i, item := range v {
			copy[i] = Obj(Clone(item))
		}
		return copy
	default:
		return value
	}
}

func SHA256(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

var factsOnce sync.Once
var facts Object
var factsError error

// Facts is immutable. Clone a field before constructing mutable records.
func Facts() (Object, error) {
	factsOnce.Do(func() {
		raw, err := shared.Bytes("facts.json")
		if err != nil {
			factsError = err
			return
		}
		value, err := Decode(raw)
		facts, factsError = Obj(value), err
	})
	return facts, factsError
}

func SharedJSON(name string) (any, error) {
	raw, err := shared.Bytes(name)
	if err != nil {
		return nil, err
	}
	return Decode(raw)
}
