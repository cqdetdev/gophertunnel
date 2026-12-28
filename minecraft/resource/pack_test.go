package resource

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type packEntry struct{ name, body string }

// Use stored entries so corruption tests can change one byte of a known payload.
func testPackArchive(t testing.TB, entries ...packEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range append([]packEntry{{"manifest.json", "{}"}}, entries...) {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func loadTestPack(t testing.TB, data []byte) *Pack {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.mcpack")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ReadPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPackReadFile(t *testing.T) {
	p := loadTestPack(t, testPackArchive(t,
		packEntry{"dir/ſtone", "first"},
		packEntry{"dir/Stone", "second"},
		packEntry{"dir/Stone", "third"},
		packEntry{"same", "original"},
		packEntry{"same", "duplicate"},
	))
	keyed := p.WithContentKey("secret")
	for _, name := range []string{"stone", "./dir/Stone", "missing"} {
		got, err := keyed.ReadFile(name)
		if got != nil || err == nil || err.Error() != "file "+name+" not found in the resource pack" {
			t.Fatalf("ReadFile(%q) = %q, %v", name, got, err)
		}
	}
	// The long s folds to S but does not lower-case to s. An exact match later
	// in the archive must not take priority over the first folded match.
	for _, tc := range []packEntry{{"dir/Stone", "first"}, {"DIR/STONE", "first"}, {"same", "original"}} {
		got, err := p.ReadFile(tc.name)
		if err != nil || string(got) != tc.body {
			t.Fatalf("ReadFile(%q) = %q, %v", tc.name, got, err)
		}
		got[0] ^= 1
		again, err := keyed.ReadFile(tc.name)
		if err != nil || string(again) != tc.body {
			t.Fatalf("keyed copy ReadFile(%q) = %q, %v", tc.name, again, err)
		}
	}
	if p.Encrypted() || keyed.ContentKey() != "secret" || *p != *keyed.WithContentKey("") {
		t.Fatal("WithContentKey changed more than the key")
	}
}

func TestPackReadFileConcurrent(t *testing.T) {
	data := testPackArchive(t, packEntry{"a", "alpha"}, packEntry{"b", "beta"})
	p := loadTestPack(t, data)
	copy := *p
	packs := []*Pack{p, p.WithContentKey("key"), &copy}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			<-start
			pack := packs[i%len(packs)]
			for j := range 20 {
				if j%2 == 0 {
					pack = pack.WithContentKey("new")
				}
				entry := []packEntry{{"A", "alpha"}, {"b", "beta"}}[(i+j)%2]
				got, err := pack.ReadFile(entry.name)
				if err != nil || string(got) != entry.body {
					t.Errorf("ReadFile(%q) = %q, %v", entry.name, got, err)
					return
				}
				var buf [4]byte
				if _, err := pack.ReadAt(buf[:], 0); err != nil || !bytes.Equal(buf[:], data[:4]) {
					t.Errorf("ReadAt = %x, %v", buf, err)
					return
				}
			}
		})
	}
	close(start)
	wg.Wait()
}

func TestPackReadFileCorrupt(t *testing.T) {
	for _, tc := range []struct {
		name, prefix string
		want         error
	}{
		{"header", "failed to open file BAD: ", zip.ErrFormat},
		{"payload", "failed to read file content: ", zip.ErrChecksum},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := testPackArchive(t, packEntry{"bad", "damage me"}, packEntry{"BAD", "second"})
			offset := bytes.Index(data, []byte("damage me"))
			if tc.name == "header" {
				offset = bytes.LastIndex(data[:offset], []byte("PK\x03\x04"))
			}
			data[offset] ^= 1
			p := loadTestPack(t, data)
			for _, pack := range []*Pack{p, p.WithContentKey("key")} {
				got, err := pack.ReadFile("BAD")
				if got != nil || !errors.Is(err, tc.want) || err.Error() != tc.prefix+tc.want.Error() {
					t.Fatalf("ReadFile = %q, %v", got, err)
				}
				if got, err := pack.ReadFile("manifest.json"); err != nil || string(got) != "{}" {
					t.Fatalf("unrelated entry = %q, %v", got, err)
				}
			}
		})
	}
}

func TestPackReadFileInsecurePath(t *testing.T) {
	t.Setenv("GODEBUG", "zipinsecurepath=1")
	p := loadTestPack(t, testPackArchive(t, packEntry{"../bad", "data"}))
	if _, err := p.ReadFile("manifest.json"); err != nil {
		t.Fatal(err)
	}
	if p.content.directory != nil {
		t.Fatal("cached a directory whose names depend on zipinsecurepath")
	}
	t.Setenv("GODEBUG", "zipinsecurepath=0")
	got, err := p.WithContentKey("key").ReadFile("manifest.json")
	if got != nil || !errors.Is(err, zip.ErrInsecurePath) || err.Error() != "failed to create zip reader: "+zip.ErrInsecurePath.Error() {
		t.Fatalf("ReadFile with strict paths = %q, %v", got, err)
	}
	t.Setenv("GODEBUG", "zipinsecurepath=1")
	if _, err := p.ReadFile("manifest.json"); err != nil {
		t.Fatal(err)
	}
}

func TestPackReadFileReuse(t *testing.T) {
	entries := make([]packEntry, 64)
	for i := range entries {
		entries[i].name = fmt.Sprint(i)
	}
	p := loadTestPack(t, testPackArchive(t, entries...))
	// Parsing the ZIP directory costs at least one allocation per entry.
	// A warm lookup through a new copy should only allocate the missing-file error.
	allocs := testing.AllocsPerRun(10, func() {
		if _, err := p.WithContentKey("key").ReadFile("missing"); err == nil {
			t.Fatal("unexpected hit")
		}
	})
	if allocs >= float64(len(entries)) {
		t.Fatalf("%.0f allocations per lookup for %d entries, ZIP directory appears to be reparsed", allocs, len(entries))
	}
}
