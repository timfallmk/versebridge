package telemetry

import (
	"encoding/json"
	"math"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The game sends FLT_MAX for "no reading", for example radar altitude in space.
const noReading = 3e38

// enumName turns MASTER_MODE_SCM into "scm".
func enumName(name, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(name, prefix))
}

// View converts a message to plain JSON values. Fields the game marks as not
// set are left out, enum names are shortened, and "no reading" numbers are
// dropped. Keys in omit are removed at every level.
func View(m proto.Message, omit ...string) map[string]any {
	if m == nil || !m.ProtoReflect().IsValid() {
		return nil
	}
	b, err := protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	drop := map[string]bool{}
	for _, k := range omit {
		drop[k] = true
	}
	clean(m.ProtoReflect().Descriptor(), out, drop)
	return out
}

func clean(d protoreflect.MessageDescriptor, m map[string]any, drop map[string]bool) {
	for k, v := range m {
		fd := d.Fields().ByName(protoreflect.Name(k))
		if fd == nil || drop[k] {
			delete(m, k)
			continue
		}
		switch v := v.(type) {
		case map[string]any:
			clean(fd.Message(), v, drop)
		case []any:
			for _, e := range v {
				if e, ok := e.(map[string]any); ok && fd.Message() != nil {
					clean(fd.Message(), e, drop)
				}
			}
		case float64:
			if math.Abs(v) >= noReading {
				delete(m, k)
			} else if fd.Kind() == protoreflect.FloatKind {
				m[k] = math.Round(v*1e4) / 1e4
			}
		case string:
			if fd.Kind() == protoreflect.EnumKind {
				zero := string(fd.Enum().Values().ByNumber(0).Name())
				if v == zero {
					delete(m, k)
				} else {
					m[k] = enumName(v, strings.TrimSuffix(zero, "UNSPECIFIED"))
				}
			} else if v == "NaN" || strings.HasSuffix(v, "Infinity") {
				if fd.Kind() == protoreflect.FloatKind || fd.Kind() == protoreflect.DoubleKind {
					delete(m, k)
				}
			}
		}
	}
}
