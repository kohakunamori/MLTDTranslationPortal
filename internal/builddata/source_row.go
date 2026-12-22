package builddata

import "encoding/hex"

// Source rows have a fixed private schema. Typed fields avoid a dictionary,
// buckets and boxed strings for every translated line. The source digest is
// stored as 32 bytes and formatted only when the current document is rendered.
// Unusual scalar values supplied by in-process callers retain their map view.
var sourceRowKeys = [...]string{
	"slot_index", "item_key", "identity_field", "version", "source", "translation",
	"status", "source_sha256", "category", "idol", "repo_path", "line", "manifest_index",
}

type sourceRow struct {
	texts                    [7]string
	numbers                  [2]float64
	sourceSHA256             [32]byte
	idol                     Object
	line, manifestIndex      int
	present, null            uint16
	slotInteger, hashIsEmpty bool
	legacy                   Object
}

func packSourceRow(object Object) sourceRow {
	var row sourceRow
	for index, key := range sourceRowKeys {
		value, exists := object[key]
		if !exists {
			continue
		}
		row.present |= 1 << index
		if value == nil {
			row.null |= 1 << index
			continue
		}
		switch key {
		case "slot_index":
			switch value := value.(type) {
			case float64:
				row.numbers[0] = value
			case int:
				if int(float64(value)) != value {
					return sourceRow{legacy: object}
				}
				row.numbers[0], row.slotInteger = float64(value), true
			default:
				return sourceRow{legacy: object}
			}
		case "version":
			value, ok := value.(float64)
			if !ok {
				return sourceRow{legacy: object}
			}
			row.numbers[1] = value
		case "source_sha256":
			value, ok := value.(string)
			if !ok {
				return sourceRow{legacy: object}
			}
			if value == "" {
				row.hashIsEmpty = true
				continue
			}
			if len(value) != 64 {
				return sourceRow{legacy: object}
			}
			for _, char := range value {
				if char >= 'A' && char <= 'F' {
					return sourceRow{legacy: object}
				}
			}
			if _, err := hex.Decode(row.sourceSHA256[:], []byte(value)); err != nil {
				return sourceRow{legacy: object}
			}
		case "idol":
			value, ok := value.(map[string]any)
			if !ok {
				return sourceRow{legacy: object}
			}
			row.idol = value
		case "line", "manifest_index":
			value, ok := value.(int)
			if !ok {
				return sourceRow{legacy: object}
			}
			if key == "line" {
				row.line = value
			} else {
				row.manifestIndex = value
			}
		default:
			value, ok := value.(string)
			if !ok {
				return sourceRow{legacy: object}
			}
			row.texts[sourceTextIndex(key)] = value
		}
	}
	return row
}

func sourceTextIndex(key string) int {
	switch key {
	case "item_key":
		return 0
	case "identity_field":
		return 1
	case "source":
		return 2
	case "translation":
		return 3
	case "status":
		return 4
	case "category":
		return 5
	case "repo_path":
		return 6
	}
	return -1
}

func (row sourceRow) get(key string) any {
	if row.legacy != nil {
		return row.legacy[key]
	}
	for index, name := range sourceRowKeys {
		if name == key {
			if row.present&(1<<index) == 0 || row.null&(1<<index) != 0 {
				return nil
			}
			switch key {
			case "slot_index":
				if row.slotInteger {
					return int(row.numbers[0])
				}
				return row.numbers[0]
			case "version":
				return row.numbers[1]
			case "source_sha256":
				if row.hashIsEmpty {
					return ""
				}
				return hex.EncodeToString(row.sourceSHA256[:])
			case "idol":
				return row.idol
			case "line":
				return row.line
			case "manifest_index":
				return row.manifestIndex
			default:
				return row.texts[sourceTextIndex(key)]
			}
		}
	}
	return nil
}

func (row sourceRow) object() Object {
	if row.legacy != nil {
		return row.legacy
	}
	object := make(Object, len(sourceRowKeys))
	for index, key := range sourceRowKeys {
		if row.present&(1<<index) != 0 {
			object[key] = row.get(key)
		}
	}
	return object
}

func (row sourceRow) hasManifestIndex() bool {
	if row.legacy != nil {
		_, exists := row.legacy["manifest_index"]
		return exists
	}
	return row.present&(1<<12) != 0
}

// Rows stays available to existing in-process callers. The production build
// keeps compact records and only expands the current output document.
func (bundle Bundle) compactRows() []sourceRow {
	if bundle.sourceRows != nil {
		return bundle.sourceRows
	}
	rows := make([]sourceRow, len(bundle.Rows))
	for index, row := range bundle.Rows {
		rows[index] = sourceRow{legacy: row}
	}
	return rows
}
