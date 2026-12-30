package slog

import (
	"encoding"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/valyala/bytebufferpool"
)

var (
	// DefaultFields default log export fields for json formatter.
	DefaultFields = []string{
		FieldKeyDatetime,
		FieldKeyChannel,
		FieldKeyLevel,
		FieldKeyCaller,
		FieldKeyMessage,
		FieldKeyData,
		FieldKeyExtra,
	}

	// NoTimeFields log export fields without time
	NoTimeFields = []string{
		FieldKeyChannel,
		FieldKeyLevel,
		FieldKeyMessage,
		FieldKeyData,
		FieldKeyExtra,
	}
)

// JSONFormatter definition
type JSONFormatter struct {
	// Fields set exported common log fields. default is DefaultFields
	Fields []string
	// Aliases for output fields. you can change the export field name.
	//
	// - item: `"field" : "output name"`
	//
	// eg: {"message": "msg"} export field will display "msg"
	Aliases StringMap

	// PrettyPrint will indent all JSON logs
	PrettyPrint bool
	// TimeFormat the time format layout. default is DefaultTimeFormat
	TimeFormat string
	// CallerFormatFunc the caller format layout. default is defined by CallerFlag
	CallerFormatFunc CallerFormatFn
}

// NewJSONFormatter create new JSONFormatter
func NewJSONFormatter(fn ...func(f *JSONFormatter)) *JSONFormatter {
	f := &JSONFormatter{
		// Aliases: make(StringMap, 0),
		Fields:     append([]string(nil), DefaultFields...),
		TimeFormat: DefaultTimeFormat,
	}

	for _, configure := range fn {
		configure(f)
	}
	return f
}

// Configure current formatter
func (f *JSONFormatter) Configure(fn func(*JSONFormatter)) *JSONFormatter {
	fn(f)
	return f
}

// AddField for export
func (f *JSONFormatter) AddField(name string) *JSONFormatter {
	f.Fields = append(f.Fields, name)
	return f
}

// jsonValue returns the text of an error, because encoding/json only writes the
// exported fields of its type, which is "{}" for most errors.
func jsonValue(value any) any {
	switch value.(type) {
	case json.Marshaler, encoding.TextMarshaler:
		// Preserve the custom representation.
	case error:
		return fmt.Sprint(value)
	}
	return value
}

// jsonMap applies jsonValue to the values of a map. The given map is not modified.
func jsonMap(mp M) M {
	var out M
	for key, value := range mp {
		if _, ok := value.(error); !ok {
			continue
		}

		if out == nil {
			out = make(M, len(mp))
			for k, v := range mp {
				out[k] = v
			}
		}
		out[key] = jsonValue(value)
	}

	if out == nil {
		return mp
	}
	return out
}

// replaceInvalid returns a copy of the map where the values that can't be written as JSON
// are replaced by the reason. With nested=true, maps in the map are handled the same way.
func replaceInvalid(mp M, nested bool) M {
	out := make(M, len(mp))
	for key, value := range mp {
		_, err := json.Marshal(value)
		sub, isMap := value.(M)

		switch {
		case err == nil:
			out[key] = value
		case isMap && nested:
			out[key] = replaceInvalid(sub, false)
		default:
			out[key] = "!ERROR: " + err.Error()
		}
	}
	return out
}

var jsonPool bytebufferpool.Pool

// Format a log record to JSON bytes
func (f *JSONFormatter) Format(r *Record) ([]byte, error) {
	logData := make(M, len(f.Fields))

	// TODO perf: use buf write build JSON string.
	for _, field := range f.Fields {
		outName, ok := f.Aliases[field]
		if !ok {
			outName = field
		}

		switch {
		case field == FieldKeyDatetime:
			logData[outName] = r.Time.Format(f.TimeFormat)
		case field == FieldKeyTimestamp:
			logData[outName] = r.timestamp()
		case field == FieldKeyCaller && r.Caller != nil:
			logData[outName] = formatCaller(r.Caller, r.CallerFlag, f.CallerFormatFunc)
		case field == FieldKeyLevel:
			logData[outName] = r.LevelName()
		case field == FieldKeyChannel:
			logData[outName] = r.Channel
		case field == FieldKeyMessage:
			logData[outName] = r.Message
		case field == FieldKeyData:
			logData[outName] = jsonMap(r.Data)
		case field == FieldKeyExtra:
			logData[outName] = jsonMap(r.Extra)
			// default:
			// 	logData[outName] = r.Fields[field]
		}
	}

	// Reserve literal custom field names before moving collisions.
	var collisions []string
	for field, value := range r.Fields {
		if _, has := logData[field]; has {
			collisions = append(collisions, field)
			continue
		}
		logData[field] = jsonValue(value)
	}
	sort.Strings(collisions)
	for _, field := range collisions {
		fieldKey := "fields." + field
		for {
			if _, has := logData[fieldKey]; !has {
				break
			}
			fieldKey = "fields." + fieldKey
		}
		logData[fieldKey] = jsonValue(r.Fields[field])
	}

	// sort.Interface()
	buf := jsonPool.Get()
	// buf.Reset()
	defer jsonPool.Put(buf)
	// buf := r.NewBuffer()
	// buf.Reset()
	// buf.Grow(256)

	encoder := json.NewEncoder(buf)
	if f.PrettyPrint {
		encoder.SetIndent("", "  ")
	}

	// has been added newline in Encode().
	err := encoder.Encode(logData)
	if err != nil {
		// One value can't be written as JSON, e.g. a func or NaN. Don't lose the whole record.
		buf.Reset()
		err = encoder.Encode(replaceInvalid(logData, true))
	}
	// NOTE: return an independent copy. buf is returned to the shared pool on
	// defer, so returning buf.Bytes() directly would race with a concurrent
	// Format() that reuses the same buffer. See TextFormatter.Format for detail.
	return append([]byte(nil), buf.Bytes()...), err
}
