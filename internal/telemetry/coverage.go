package telemetry

import (
	"sort"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/timfallmk/versebridge/internal/scpb"
)

// FieldState says how much is known about a field without revealing its value.
type FieldState string

const (
	HasData FieldState = "has data"
	// Default covers 0 and "", which the format can't tell from "not sent".
	Default FieldState = "zero or empty"
	Absent  FieldState = "not sent"
)

// Coverage records which telemetry fields carry data. It never stores a value.
type Coverage struct {
	Frames int
	fields map[string]FieldState
}

// NewCoverage starts with every known field marked as not sent.
func NewCoverage() *Coverage {
	c := &Coverage{fields: map[string]FieldState{}}
	c.declare("", (&scpb.TelemetryStreamResponse{}).ProtoReflect().Descriptor())
	return c
}

func (c *Coverage) declare(prefix string, d protoreflect.MessageDescriptor) {
	for i := range d.Fields().Len() {
		fd := d.Fields().Get(i)
		if p := path(prefix, fd); fd.Message() != nil {
			c.declare(p+".", fd.Message())
		} else {
			c.fields[p] = Absent
		}
	}
}

func path(prefix string, fd protoreflect.FieldDescriptor) string {
	p := prefix + string(fd.Name())
	if fd.IsList() {
		p += "[]"
	}
	return p
}

// Add merges one frame.
func (c *Coverage) Add(f *scpb.TelemetryStreamResponse) {
	c.Frames++
	c.walk("", f.ProtoReflect())
}

func (c *Coverage) mark(p string, s FieldState) {
	if c.fields[p] == HasData || (c.fields[p] == Default && s == Absent) {
		return
	}
	c.fields[p] = s
}

func (c *Coverage) walk(prefix string, m protoreflect.Message) {
	fs := m.Descriptor().Fields()
	for i := range fs.Len() {
		fd := fs.Get(i)
		p := path(prefix, fd)
		switch {
		case fd.IsList():
			l := m.Get(fd).List()
			for j := range l.Len() {
				if fd.Message() != nil {
					c.walk(p+".", l.Get(j).Message())
				} else {
					c.mark(p, HasData)
				}
			}
		case fd.Message() != nil:
			if m.Has(fd) {
				c.walk(p+".", m.Get(fd).Message())
			}
		case m.Has(fd), fd.Kind() == protoreflect.BoolKind && !fd.HasPresence():
			// Telling true from false would reveal the value itself.
			c.mark(p, HasData)
		case !fd.HasPresence():
			c.mark(p, Default)
		}
	}
}

// ByState groups the field paths by state, sorted.
func (c *Coverage) ByState() map[FieldState][]string {
	out := map[FieldState][]string{}
	for p, s := range c.fields {
		out[s] = append(out[s], p)
	}
	for _, l := range out {
		sort.Strings(l)
	}
	return out
}
