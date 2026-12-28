package packet

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

type pixelWriter struct {
	*protocol.Writer
	colours int
}

func (w *pixelWriter) BEARGB(c *color.RGBA) {
	w.colours++
	w.Writer.BEARGB(c)
}

type pixelReader struct {
	*protocol.Reader
	colours int
}

func (r *pixelReader) BEARGB(c *color.RGBA) {
	r.colours++
	r.Reader.BEARGB(c)
}

func TestMapPixels(t *testing.T) {
	colours := []color.RGBA{{R: 0x81, G: 0x42, B: 0xff, A: 0}, {R: 0, G: 0xfe, B: 0x80, A: 0x91}, {R: 1, G: 2, B: 3, A: 255}}
	for _, tc := range []struct {
		name   string
		pixels protocol.Optional[[]color.RGBA]
		wire   []byte
	}{
		{"absent", protocol.Optional[[]color.RGBA]{}, []byte{0}},
		{"empty", protocol.Option([]color.RGBA{}), []byte{1, 0}},
		{"partial", protocol.Option(colours), []byte{1, 3, 0xff, 0x42, 0x81, 0, 0x80, 0xfe, 0, 0x91, 3, 2, 1, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pk := ClientBoundMapItemData{MapID: -12, Origin: protocol.BlockPos{-12, 64, 30},
				Width: protocol.Option(int32(3)), Height: protocol.Option(int32(1)),
				XOffset: protocol.Option(int32(-4)), YOffset: protocol.Option(int32(17)), Pixels: tc.pixels}
			want, _ := pk.Pixels.Value()
			original := slices.Clone(want)
			var buf, reference bytes.Buffer
			w := &pixelWriter{Writer: protocol.NewWriter(&reference, 0)}
			pk.Marshal(w)
			buf.WriteByte(0x77)
			pk.Marshal(protocol.NewWriter(&buf, 0))
			if !bytes.Equal(buf.Bytes()[1:], reference.Bytes()) || !bytes.HasSuffix(buf.Bytes(), tc.wire) || buf.Bytes()[0] != 0x77 || w.colours != len(want) || !slices.Equal(original, want) {
				t.Fatalf("encoded %x, reference %x, %d colour calls", buf.Bytes(), reference.Bytes(), w.colours)
			}

			var wrapped, got ClientBoundMapItemData
			r := &pixelReader{Reader: protocol.NewReader(&reference, 0, true)}
			wrapped.Marshal(r)
			if r.colours != len(want) || !reflect.DeepEqual(wrapped, pk) || reference.Len() != 0 {
				t.Fatalf("custom reader decoded %#v with %d colour calls", wrapped, r.colours)
			}
			buf.WriteByte(0x55)
			buf.Next(1)
			raw := buf.Bytes()
			old := []color.RGBA{{A: 42}}
			if _, present := pk.Pixels.Value(); present {
				got.Pixels = protocol.Option(old)
			}
			got.Marshal(protocol.NewReader(&buf, 0, true))
			if !bytes.Equal(buf.Bytes(), []byte{0x55}) {
				t.Fatalf("remaining bytes %x", buf.Bytes())
			}
			clear(raw)
			if !reflect.DeepEqual(got, pk) || old[0] != (color.RGBA{A: 42}) {
				t.Fatalf("decoded %#v, want %#v", got, pk)
			}
		})
	}
}

// A stream may return fewer bytes than requested and have no Len method.
type pixelStream struct{ io.ByteReader }

func (r pixelStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	p[0] = b
	return 1, nil
}

func TestMapPixelsReaders(t *testing.T) {
	var buf bytes.Buffer
	pk := ClientBoundMapItemData{Pixels: protocol.Option(make([]color.RGBA, 1025))}
	pk.Marshal(protocol.NewWriter(&buf, 0))
	raw := buf.Bytes()
	header := raw[:len(raw)-1025*4-2]
	for _, tc := range []struct {
		name    string
		payload []byte
		limits  bool
		want    string
	}{
		{"valid", raw[len(header):], false, ""},
		{"limit", raw[len(header):], true, "slice length was too long"},
		{"prefix", []byte{0x80}, false, "EOF"},
		{"overflow", bytes.Repeat([]byte{0x80}, 5), false, "varint overflows"},
		{"huge", []byte{0xff, 0xff, 0xff, 0xff, 15}, false, "exceeds remaining packet payload"},
		{"short", []byte{2, 1, 2, 3, 4}, false, "EOF"},
		{"partial", []byte{2, 1, 2, 3, 4, 5}, false, "unexpected EOF"},
	} {
		for _, source := range []string{"buffer", "reader", "stream"} {
			t.Run(tc.name+"/"+source, func(t *testing.T) {
				data := append(bytes.Clone(header), tc.payload...)
				var src interface {
					io.Reader
					io.ByteReader
				} = bytes.NewBuffer(data)
				want := tc.want
				switch source {
				case "reader":
					src = bytes.NewReader(data)
				case "stream":
					if tc.name == "huge" {
						// Keep this safe to run against the old decoder, which allocated the entire count.
						src = bytes.NewReader(append(bytes.Clone(header), 0x80, 0x80, 4))
						want = "EOF"
					}
					src = pixelStream{src}
				}
				defer func() {
					v := recover()
					if want == "" && v == nil {
						return
					}
					if err, ok := v.(error); !ok || want == "" || !strings.Contains(err.Error(), want) || want == "EOF" && err != io.EOF {
						t.Fatalf("panic %v, want %q", v, want)
					}
				}()
				var got ClientBoundMapItemData
				got.Marshal(protocol.NewReader(src, 0, tc.limits))
				if want == "" && !reflect.DeepEqual(got, pk) {
					t.Fatal("incorrect pixels")
				}
			})
		}
	}
}

func BenchmarkMapPixels(b *testing.B) {
	for _, side := range []int{1, 16, 128} {
		pixels := make([]color.RGBA, side*side)
		for i := range pixels {
			pixels[i] = color.RGBA{R: byte(i), G: byte(i / side), B: byte(27 * i), A: byte(250 + i%6)}
		}
		pk := ClientBoundMapItemData{MapID: 1000, Scale: protocol.Option(byte(1)), Origin: protocol.BlockPos{16, 64, 0},
			Width: protocol.Option(int32(side)), Height: protocol.Option(int32(side)),
			XOffset: protocol.Option(int32(0)), YOffset: protocol.Option(int32(0)), Pixels: protocol.Option(pixels)}
		var buf bytes.Buffer
		w := protocol.NewWriter(&buf, 0)
		pk.Marshal(w)
		raw := bytes.Clone(buf.Bytes())
		b.Run(fmt.Sprintf("%d/write", side), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(raw)))
			for b.Loop() {
				buf.Reset()
				pk.Marshal(w)
			}
		})
		b.Run(fmt.Sprintf("%d/read", side), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(raw)))
			var got ClientBoundMapItemData
			for b.Loop() {
				got.Marshal(protocol.NewReader(bytes.NewBuffer(raw), 0, false))
			}
		})
	}
}
