package packet

import (
	"bytes"
	"slices"
	"testing"

	"github.com/klauspost/compress/flate"
)

func TestFlateCompressionLevels(t *testing.T) {
	registered, ok := CompressionByID(CompressionAlgorithmFlate)
	if !ok || registered != FlateCompression || DefaultCompression != FlateCompression || FlateCompression != (flateCompression{}) {
		t.Fatal("default and registered Flate must use the zero value")
	}

	input := bytes.Repeat([]byte("movement data for player 12345\n"), 128)
	for _, tc := range []struct {
		compression Compression
		level       int
	}{
		{FlateCompression, 6},
		{FastFlateCompression, flate.BestSpeed},
		{FlateCompression, 6},
	} {
		var want bytes.Buffer
		w, err := flate.NewWriter(&want, tc.level)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(input); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := tc.compression.Compress(input)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want.Bytes()) {
			t.Fatalf("unexpected compressed output for level %d", tc.level)
		}
	}
}

func TestFastFlateCompression(t *testing.T) {
	batch := [][]byte{bytes.Repeat([]byte{1, 2, 3}, 100), {4, 5}}
	var wire bytes.Buffer
	enc, dec := NewEncoder(&wire), NewDecoder(&wire)
	for _, tc := range []struct {
		name          string
		send, receive Compression
	}{
		{"fast to stock", FastFlateCompression, FlateCompression},
		{"stock to fast", FlateCompression, FastFlateCompression},
		{"fast to fast", FastFlateCompression, FastFlateCompression},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire.Reset()
			enc.EnableCompression(tc.send, 256)
			if err := enc.Encode(batch); err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(wire.Bytes(), []byte{header, CompressionAlgorithmFlate}) {
				t.Fatalf("expected Flate header, got %x", wire.Bytes())
			}
			dec.EnableCompression(tc.receive, 0)
			got, err := dec.Decode()
			if err != nil {
				t.Fatal(err)
			}
			if !slices.EqualFunc(got, batch, bytes.Equal) {
				t.Fatal("batch changed on round trip")
			}
		})
	}
}

func TestFastFlateDecoderChecks(t *testing.T) {
	var wire bytes.Buffer
	enc, dec := NewEncoder(&wire), NewDecoder(&wire)
	enc.EnableCompression(FlateCompression, 0)
	if err := enc.Encode([][]byte{{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	frame := bytes.Clone(wire.Bytes())
	dec.EnableCompression(FastFlateCompression, 3) // Four bytes including the packet length.
	if _, err := dec.Decode(); err == nil {
		t.Fatal("accepted a batch over the decompressed size limit")
	}
	wire.Write(frame)
	// A custom implementation with the same ID must still fail the decoder's identity check.
	dec.EnableCompression(struct{ Compression }{FastFlateCompression}, 0)
	if _, err := dec.Decode(); err == nil {
		t.Fatal("accepted an unregistered implementation of Flate")
	}
}
