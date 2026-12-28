package nbt

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestEncodeByteList(t *testing.T) {
	type octet uint8
	type octets []octet

	for _, tt := range []struct {
		enc  Encoding
		want []byte
	}{
		{NetworkLittleEndian, []byte{9, 0, 1, 6, 0, 128, 255}},
		{LittleEndian, []byte{9, 0, 0, 1, 3, 0, 0, 0, 0, 128, 255}},
		{BigEndian, []byte{9, 0, 0, 1, 0, 0, 0, 3, 0, 128, 255}},
		{NetworkBigEndian, []byte{9, 0, 0, 1, 0, 0, 0, 3, 0, 128, 255}},
	} {
		for _, v := range []any{[]byte{0, 128, 255}, octets{0, 128, 255}, []any{byte(0), byte(128), byte(255)}} {
			got, err := MarshalEncoding(v, tt.enc)
			if err != nil || !bytes.Equal(got, tt.want) {
				t.Errorf("%T %T: got %x, %v, want %x", tt.enc, v, got, err, tt.want)
			}
		}
	}
}

func TestEncodeByteListTypes(t *testing.T) {
	for _, tt := range []struct {
		v    any
		want []byte
	}{
		{[]byte(nil), []byte{9, 0, 1, 0}},
		{[]byte{}, []byte{9, 0, 1, 0}},
		{[]any{}, []byte{9, 0, 0, 0}},
		{[]bool{false, true}, []byte{9, 0, 1, 4, 0, 1}},
		{[]int16{-1}, []byte{9, 0, 2, 2, 255, 255}},
		{[2]byte{1, 2}, []byte{7, 0, 4, 1, 2}},
	} {
		got, err := Marshal(tt.v)
		if err != nil || !bytes.Equal(got, tt.want) {
			t.Errorf("%#v: got %x, %v, want %x", tt.v, got, err, tt.want)
		}
	}
	_, err := Marshal([]int8{-1})
	if _, ok := err.(IncompatibleTypeError); !ok {
		t.Fatalf("signed byte list: got %v, want IncompatibleTypeError", err)
	}
}

type byteListWriter func([]byte) (int, error)

func (w byteListWriter) Write(p []byte) (int, error) { return w(p) }

func TestEncodeByteListWriteError(t *testing.T) {
	for _, err := range []error{io.ErrClosedPipe, nil} {
		w := byteListWriter(func(p []byte) (int, error) {
			// Only the payload spans multiple bytes in this network encoding.
			if len(p) > 1 {
				return 1, err
			}
			return len(p), nil
		})
		want := err
		if want == nil {
			want = io.ErrShortWrite
		}
		if got := NewEncoder(w).Encode([]byte{1, 2, 3}); got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}

func TestEncodeByteListErrorOffset(t *testing.T) {
	offset := func(list any) int64 {
		t.Helper()
		_, err := Marshal(struct {
			List any
			Next string
		}{list, strings.Repeat("x", maxStringSize+1)})
		e, ok := err.(InvalidStringError)
		if !ok {
			t.Fatalf("got %v, want InvalidStringError", err)
		}
		return e.Off
	}
	if got, want := offset([]byte{1, 2}), offset([]any{byte(1), byte(2)}); got != want {
		t.Errorf("byte list offset %d, want %d", got, want)
	}
}

func BenchmarkEncodeByteList(b *testing.B) {
	for _, size := range []int{16, 1591, 1 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			var buf bytes.Buffer
			buf.Grow(size + 8)
			enc := NewEncoder(&buf)
			var value any = make([]byte, size)
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				buf.Reset()
				if err := enc.Encode(value); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
