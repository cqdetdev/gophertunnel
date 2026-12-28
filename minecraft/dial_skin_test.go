package minecraft

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"sync"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
)

func TestDefaultClientDataConcurrent(t *testing.T) {
	var clients [32]login.ClientData
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range clients {
		wg.Go(func() {
			<-start
			defaultClientData("127.0.0.1:19132", "Player", &clients[i])
		})
	}
	close(start)
	wg.Wait()

	first := clients[0]
	for i, d := range clients {
		if d.SkinData != first.SkinData || d.SkinResourcePatch != first.SkinResourcePatch ||
			d.SkinGeometry != first.SkinGeometry || d.SkinGeometryVersion != first.SkinGeometryVersion {
			t.Fatalf("client %d received different skin defaults", i)
		}
		if d.ClientRandomID == 0 || d.DeviceID == "" || d.PlayFabID == "" || d.SelfSignedID == "" || d.SkinID == "" {
			t.Fatalf("client %d is missing an ID", i)
		}
		for j, prev := range clients[:i] {
			if d.ClientRandomID == prev.ClientRandomID || d.DeviceID == prev.DeviceID || d.PlayFabID == prev.PlayFabID ||
				d.SelfSignedID == prev.SelfSignedID || d.SkinID == prev.SkinID {
				t.Fatalf("clients %d and %d share an ID", i, j)
			}
		}
	}
}

func TestDefaultClientDataSkin(t *testing.T) {
	encode := base64.StdEncoding.EncodeToString
	pixels := encode(bytes.Repeat([]byte{0, 0, 0, 255}, 64*32))
	patch, geometry, version := encode(skinResourcePatch), encode(skinGeometry), encode([]byte("0.0.0"))
	for _, tc := range []struct {
		name, data, patch, geometry, version string
	}{
		{"default", "", "", "", ""},
		{"custom", "pixels", "patch", "geometry", "version"},
		{"custom pixels and patch", "pixels", "patch", "", ""},
		{"custom geometry and version", "", "", "geometry", "version"},
		{"custom patch and geometry", "", "patch", "geometry", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := login.ClientData{
				SkinData: tc.data, SkinImageWidth: 128, SkinImageHeight: 128,
				SkinResourcePatch: tc.patch, SkinGeometry: tc.geometry, SkinGeometryVersion: tc.version,
				SkinID: "skin", ClientRandomID: 42, DeviceID: "device", PlayFabID: "playfab", SelfSignedID: "self",
			}
			defaultClientData("127.0.0.1:19132", "Player", &d)
			width, height := 128, 128
			if tc.data == "" {
				width, height = 64, 32
			}
			if d.SkinData != cmp.Or(tc.data, pixels) || d.SkinImageWidth != width || d.SkinImageHeight != height {
				t.Errorf("unexpected skin pixels or dimensions (%dx%d)", d.SkinImageWidth, d.SkinImageHeight)
			}
			if d.SkinResourcePatch != cmp.Or(tc.patch, patch) || d.SkinGeometry != cmp.Or(tc.geometry, geometry) ||
				d.SkinGeometryVersion != cmp.Or(tc.version, version) {
				t.Error("unexpected resource patch, geometry or geometry version")
			}
			if d.SkinID != "skin" || d.ClientRandomID != 42 || d.DeviceID != "device" || d.PlayFabID != "playfab" || d.SelfSignedID != "self" {
				t.Error("overwrote a supplied ID")
			}
		})
	}
}

func TestDefaultClientDataSkinAllocs(t *testing.T) {
	// Pre-set the IDs to isolate skin allocation after AllocsPerRun's warm-up call.
	template := login.ClientData{ClientRandomID: 1, DeviceID: "device", PlayFabID: "playfab", SelfSignedID: "self", SkinID: "skin"}
	allocs := testing.AllocsPerRun(100, func() {
		d := template
		defaultClientData("127.0.0.1:19132", "Player", &d)
	})
	if allocs != 0 {
		t.Fatalf("warm skin defaults allocated %g times per call, want 0", allocs)
	}
}

func BenchmarkDefaultClientData(b *testing.B) {
	var warmup login.ClientData
	defaultClientData("127.0.0.1:19132", "Player", &warmup)
	b.ReportAllocs()
	for b.Loop() {
		var d login.ClientData
		defaultClientData("127.0.0.1:19132", "Player", &d)
	}
}
