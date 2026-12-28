package protocol

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"math/bits"
)

const (
	MapDecorationTypeMarkerWhite = iota
	MapDecorationTypeMarkerGreen
	MapDecorationTypeMarkerRed
	MapDecorationTypeMarkerBlue
	MapDecorationTypeCrossWhite
	MapDecorationTypeTriangleRed
	MapDecorationTypeSquareWhite
	MapDecorationTypeMarkerSign
	MapDecorationTypeMarkerPink
	MapDecorationTypeMarkerOrange
	MapDecorationTypeMarkerYellow
	MapDecorationTypeMarkerTeal
	MapDecorationTypeTriangleGreen
	MapDecorationTypeSmallSquareWhite
	MapDecorationTypeMansion
	MapDecorationTypeMonument
	MapDecorationTypeNoDraw
	MapDecorationTypeVillageDesert
	MapDecorationTypeVillagePlains
	MapDecorationTypeVillageSavanna
	MapDecorationTypeVillageSnowy
	MapDecorationTypeVillageTaiga
	MapDecorationTypeJungleTemple
	MapDecorationTypeWitchHut
	MapDecorationTypeTrialChambers
	MapDecorationTypeAbandonedCamp
	MapDecorationTypeBuriedAncientCity
	MapDecorationTypeBuriedMineshaft
	MapDecorationTypeDesertPyramid
	MapDecorationTypeWarmOceanRuins
)

const (
	MapObjectTypeEntity = iota
	MapObjectTypeBlock
)

// MapTrackedObject is an object on a map that is 'tracked' by the client, such as an entity or a block. This
// object may move, which is handled client-side.
type MapTrackedObject struct {
	// Type is the type of the tracked object. It is either MapObjectTypeEntity or MapObjectTypeBlock.
	Type int32
	// EntityUniqueID is the optional unique ID of the tracked entity.
	EntityUniqueID Optional[int64]
	// BlockPosition is the optional position of the tracked block.
	BlockPosition Optional[BlockPos]
}

// Marshal encodes/decodes a MapTrackedObject.
func (x *MapTrackedObject) Marshal(r IO) {
	r.Int32(&x.Type)
	OptionalFunc(r, &x.EntityUniqueID, r.ActorUniqueID)
	OptionalFunc(r, &x.BlockPosition, r.BlockPos)
	if x.Type != MapObjectTypeEntity && x.Type != MapObjectTypeBlock {
		r.UnknownEnumOption(x.Type, "map tracked object type")
	}
}

// MapDecoration is a fixed decoration on a map: Its position or other properties do not change automatically
// client-side.
type MapDecoration struct {
	// Type is the type of the map decoration. The type specifies the shape (and sometimes the colour) that
	// the map decoration gets. It is one of the MapDecorationType constants above.
	Type byte
	// Rotation is the rotation of the map decoration. It is byte due to the 16 fixed directions that the
	// map decoration may face.
	Rotation byte
	// X is the offset on the X axis in pixels of the decoration.
	X byte
	// Y is the offset on the Y axis in pixels of the decoration.
	Y byte
	// Label is the name of the map decoration. This name may be of any value.
	Label string
	// Colour is the colour of the map decoration. Some map decoration types have a specific colour set
	// automatically, whereas others may be changed.
	Colour color.RGBA
}

// Marshal encodes/decodes a MapDecoration.
func (x *MapDecoration) Marshal(r IO) {
	r.Uint8(&x.Type)
	r.Uint8(&x.Rotation)
	r.Uint8(&x.X)
	r.Uint8(&x.Y)
	r.String(&x.Label)
	r.BEARGB(&x.Colour)
}

// PixelRequest is the request for the colour of a pixel in a MapInfoRequest packet.
type PixelRequest struct {
	Colour color.RGBA
	Index  uint16
}

// Marshal encodes/decodes a PixelRequest.
func (x *PixelRequest) Marshal(r IO) {
	r.RGBA(&x.Colour)
	r.Uint16(&x.Index)
}

// MapPixels reads/writes a varuint32-prefixed slice of map pixels in BEARGB wire order (BGRA).
func MapPixels(r IO, x *[]color.RGBA) {
	switch v := r.(type) {
	case *Writer:
		if b, ok := v.w.(*bytes.Buffer); ok {
			count := uint32(len(*x))
			v.Varuint32(&count)
			b.Grow(4 * int(count))
			data := b.AvailableBuffer()
			// Pack adjacent RGBA bytes as one word, then rotate AABBGGRR to BBGGRRAA.
			for _, c := range (*x)[:count] {
				abgr := uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
				data = binary.BigEndian.AppendUint32(data, bits.RotateLeft32(abgr, 8))
			}
			b.Write(data)
			return
		}
	case *Reader:
		var count uint32
		v.Varuint32(&count)
		v.SliceLength(count, maxSliceLength)
		if b, ok := v.r.(*bytes.Buffer); ok {
			if uint64(count)*4 > uint64(b.Len()) {
				// Skip complete pixels without allocating a result. Reading
				// the last, incomplete pixel preserves the usual EOF error.
				b.Next(b.Len() / 4 * 4)
				var last color.RGBA
				v.BEARGB(&last)
				return
			}
			data := b.Next(int(count) * 4)
			pixels := make([]color.RGBA, count)
			for i := range pixels {
				bgra := binary.BigEndian.Uint32(data[4*i : 4*i+4])
				abgr := bits.RotateLeft32(bgra, -8)
				pixels[i] = color.RGBA{R: byte(abgr), G: byte(abgr >> 8), B: byte(abgr >> 16), A: byte(abgr >> 24)}
			}
			*x = pixels
			return
		}

		// Read other streams one colour at a time to preserve BEARGB errors.
		// A stream without a known length must not allocate the entire declared count up front.
		capacity := min(count, maxSliceLength)
		if _, ok := v.r.(interface{ Len() int }); ok {
			capacity = count
		}
		pixels := make([]color.RGBA, 0, capacity)
		for range count {
			var c color.RGBA
			v.BEARGB(&c)
			pixels = append(pixels, c)
		}
		*x = pixels
		return
	}
	FuncSlice(r, x, r.BEARGB)
}
