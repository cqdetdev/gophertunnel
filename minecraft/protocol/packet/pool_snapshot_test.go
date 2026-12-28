package packet

import "testing"

func TestPacketPoolSnapshot(t *testing.T) {
	for _, tt := range []struct {
		name     string
		newPool  func() Pool
		register func(uint32, func() Packet)
		registry Pool
	}{
		{"Client", NewClientPool, RegisterPacketFromClient, packetsFromClient},
		{"Server", NewServerPool, RegisterPacketFromServer, packetsFromServer},
	} {
		t.Run(tt.name, func(t *testing.T) {
			first, second := tt.newPool(), tt.newPool()
			if len(first) != len(tt.registry) {
				t.Fatalf("got %d entries, want %d", len(first), len(tt.registry))
			}
			for id := range tt.registry {
				if f := first[id]; f == nil || f().ID() != id {
					t.Fatalf("missing or incorrect factory for packet %d", id)
				}
			}

			delete(first, IDLogin)
			if second[IDLogin] == nil || tt.newPool()[IDLogin] == nil {
				t.Fatal("deleting a packet changed another pool or the registry")
			}

			defer tt.register(IDLogin, tt.registry[IDLogin])
			login := &Login{}
			tt.register(IDLogin, func() Packet { return login })
			if second[IDLogin]() == login || tt.newPool()[IDLogin]() != login {
				t.Fatal("registration should only affect new pools")
			}
		})
	}
}

var benchmarkPacketPool Pool

func BenchmarkNewClientPool(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		benchmarkPacketPool = NewClientPool()
	}
}

func BenchmarkNewServerPool(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		benchmarkPacketPool = NewServerPool()
	}
}
