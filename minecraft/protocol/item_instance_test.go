package protocol_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Hide the concrete buffer type to exercise the field-by-field writer.
type itemWriter struct{ *bytes.Buffer }

func TestItemInstanceWire(t *testing.T) {
	const shield = 358
	var want, got bytes.Buffer
	generic := protocol.NewWriter(itemWriter{&want}, shield)
	fast := protocol.NewWriter(&got, shield)
	edges := []int32{math.MinInt32, -32769, -32768, -8193, -65, -64, -1, 0, 1, 63, 64, 127, 128, 8191, 8192, 16383, 16384, 32767, 65536, math.MaxInt32}
	for _, id := range edges {
		for _, n := range edges {
			item := protocol.ItemInstance{StackNetworkID: n, Stack: protocol.ItemStack{
				ItemType: protocol.ItemType{NetworkID: id, MetadataValue: uint32(n)},
				Count:    uint16(n), BlockRuntimeID: n,
			}}
			want.Reset()
			got.Reset()
			generic.ItemInstance(&item)
			fast.ItemInstance(&item)
			if !bytes.Equal(want.Bytes(), got.Bytes()) {
				t.Fatalf("network ID %d, value %d: got %x, want %x", id, n, got.Bytes(), want.Bytes())
			}
		}
	}
}

func TestInventoryContentWire(t *testing.T) {
	const shield = 358
	plain := protocol.ItemInstance{StackNetworkID: 10000, Stack: protocol.ItemStack{
		ItemType: protocol.ItemType{NetworkID: -32}, Count: 64, BlockRuntimeID: 32000,
	}}
	for _, size := range []int{0, 36, 65536} {
		pk := packet.InventoryContent{
			WindowID: 128, Content: make([]protocol.ItemInstance, size), StorageItem: plain,
			Container: protocol.FullContainerName{ContainerID: 1, DynamicContainerID: protocol.Option(uint32(42))},
		}
		for j := range pk.Content {
			it := plain
			it.StackNetworkID += int32(j)
			switch j % 36 {
			case 0:
				it = protocol.ItemInstance{}
			case 1:
				it.Stack.NetworkID, it.Stack.BlockingTick = shield, math.MinInt64
			case 2:
				// One key keeps the encoding deterministic across map iterations.
				it.Stack.NBTData = map[string]any{"Damage": int32(17)}
			case 3:
				it.Stack.CanBePlacedOn = []string{"minecraft:stone"}
			case 4:
				it.Stack.CanBreak = []string{"minecraft:dirt", "minecraft:grass"}
			}
			pk.Content[j] = it
		}
		var want bytes.Buffer
		want.WriteByte(0xab)
		pk.Marshal(protocol.NewWriter(itemWriter{&want}, shield))
		// Start with little spare space, then reuse a buffer full of non-zero bytes.
		for _, capacity := range []int{8, want.Len() + 32} {
			got := bytes.NewBuffer(bytes.Repeat([]byte{0xff}, capacity))
			got.Reset()
			got.WriteByte(0xab)
			pk.Marshal(protocol.NewWriter(got, shield))
			if !bytes.Equal(got.Bytes(), want.Bytes()) {
				t.Fatalf("%d slots, capacity %d: inventory wire differs", size, capacity)
			}
		}
	}
}

func BenchmarkInventoryContentWrite(b *testing.B) {
	pk := packet.InventoryContent{Content: make([]protocol.ItemInstance, 36)}
	for j := range pk.Content {
		pk.Content[j] = protocol.ItemInstance{StackNetworkID: int32(j + 1), Stack: protocol.ItemStack{
			ItemType: protocol.ItemType{NetworkID: int32(j + 1)}, Count: 64,
		}}
	}
	var dst bytes.Buffer
	pk.Marshal(protocol.NewWriter(&dst, 358))
	b.SetBytes(int64(dst.Len()))
	b.ReportAllocs()
	for b.Loop() {
		dst.Reset()
		pk.Marshal(protocol.NewWriter(&dst, 358))
	}
}
