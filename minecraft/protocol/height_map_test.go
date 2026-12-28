package protocol_test

import (
	"bytes"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestHeightMapWrite(t *testing.T) {
	var m protocol.HeightMap
	var want []byte
	for z := range m {
		want = append(want, 16)
		for x := range m[z] {
			v := z*16 + x - 128
			m[z][x] = int8(v)
			want = append(want, byte(v))
		}
	}
	original := m
	var buf bytes.Buffer
	w := protocol.NewWriter(&buf, 0)
	// Exercise both a growing buffer and a reused one, with adjacent fields.
	for range 2 {
		buf.Reset()
		buf.WriteByte(0xaa)
		m.Marshal(w)
		buf.WriteByte(0xbb)
		if !bytes.Equal(buf.Bytes(), append(append([]byte{0xaa}, want...), 0xbb)) {
			t.Fatalf("unexpected height map encoding: %x", buf.Bytes())
		}
		if m != original {
			t.Fatal("writing changed the height map")
		}
	}

	buf.Reset()
	custom := &heightMapWriter{Writer: w}
	m.Marshal(custom)
	if custom.rows != 16 || custom.heights != 256 || !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("custom IO got %d row lengths, %d heights and bytes %x", custom.rows, custom.heights, buf.Bytes())
	}
}

type heightMapWriter struct {
	*protocol.Writer
	rows, heights int
}

func (w *heightMapWriter) Varuint32(n *uint32) {
	w.rows++
	w.Writer.Varuint32(n)
}

func (w *heightMapWriter) Int8(v *int8) {
	w.heights++
	w.Writer.Int8(v)
}

func TestHeightMapWriteAllocs(t *testing.T) {
	var m protocol.HeightMap
	var buf bytes.Buffer
	w := protocol.NewWriter(&buf, 0)
	if allocs := testing.AllocsPerRun(100, func() {
		buf.Reset()
		m.Marshal(w)
	}); allocs != 0 {
		t.Fatalf("writing a height map to a reused buffer allocated %v times", allocs)
	}
}

func BenchmarkHeightMapWrite(b *testing.B) {
	var m protocol.HeightMap
	var buf bytes.Buffer
	w := protocol.NewWriter(&buf, 0)
	m.Marshal(w)
	b.SetBytes(int64(buf.Len()))
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		m.Marshal(w)
	}
}
