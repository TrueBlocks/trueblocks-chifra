package cache

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache/locations"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

// testStaleData stands in for a type whose class definition says stale_before = "6.8.0:dencun".
type testStaleData struct {
	BlockNumber base.Blknum
	Value       string
}

func (t *testStaleData) StaleBefore() (string, string, base.Blknum) {
	return "6.8.0", base.Dencun, t.BlockNumber
}

func (t *testStaleData) MarshalCache(writer io.Writer) error {
	return base.WriteValue(writer, t.Value)
}

func (t *testStaleData) UnmarshalCache(fileVersion uint64, reader io.Reader) error {
	return base.ReadValue(reader, &t.Value, fileVersion)
}

func (t *testStaleData) CacheLocations() (string, string, string) {
	return "stale", fmt.Sprintf("%d", t.BlockNumber), "bin"
}

func versionOf(s string) uint64 {
	v := version.NewVersion(s)
	return v.Uint64()
}

func TestIsStale(t *testing.T) {
	dencun := base.KnownBlock("mainnet", base.Dencun)
	if dencun == 0 {
		t.Fatal("mainnet has no Dencun block")
	}
	tests := []struct {
		name  string
		chain string
		vers  string
		block base.Blknum
		want  bool
	}{
		{"old copy, Dencun block", "mainnet", "6.5.0", dencun, true},
		{"old copy, after Dencun", "mainnet", "6.7.9", dencun + 1000, true},
		{"old copy, block before Dencun", "mainnet", "6.5.0", dencun - 1, false},
		{"new copy, after Dencun", "mainnet", "6.8.0", dencun, false},
		{"newer copy, after Dencun", "mainnet", "6.9.1", dencun, false},
		{"unknown chain, old copy, early block", "nochain", "6.5.0", 1, true},
		{"unknown chain, new copy", "nochain", "6.8.0", 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := &testStaleData{BlockNumber: tt.block}
			if got := isStale(tt.chain, versionOf(tt.vers), value); got != tt.want {
				t.Errorf("isStale(%s, %s, %d) = %v, want %v", tt.chain, tt.vers, tt.block, got, tt.want)
			}
		})
	}

	t.Run("type without a stale rule", func(t *testing.T) {
		if isStale("mainnet", versionOf("1.0.0"), &testStoreData{Id: "x"}) {
			t.Error("a type without StaleBefore must never be stale")
		}
	})
}

// writeWithVersion puts a copy into the store as if an older chifra had written it.
func writeWithVersion(t *testing.T, store *Store, value *testStaleData, vers string) string {
	t.Helper()
	itemPath, err := store.resolvePath(value)
	if err != nil {
		t.Fatal(err)
	}
	buffer := new(bytes.Buffer)
	if err := base.WriteValue(buffer, &header{Magic: Magic, FileVersion: versionOf(vers)}); err != nil {
		t.Fatal(err)
	}
	if err := base.WriteValue(buffer, value); err != nil {
		t.Fatal(err)
	}
	writer, err := store.location.Writer(itemPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = buffer.WriteTo(writer)
	writer.Close()
	if err != nil {
		t.Fatal(err)
	}
	return itemPath
}

func TestReadFromStoreStale(t *testing.T) {
	dencun := base.KnownBlock("mainnet", base.Dencun)
	store, err := NewStore(&StoreOptions{Location: MemoryCache, Chain: "mainnet"})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("old copy after Dencun is removed and missed", func(t *testing.T) {
		itemPath := writeWithVersion(t, store, &testStaleData{BlockNumber: dencun, Value: "old"}, "6.5.0")
		result := &testStaleData{BlockNumber: dencun}
		err := store.ReadFromStore(result)
		if !errors.Is(err, locations.ErrNotFound) {
			t.Fatalf("expected a miss, got %v", err)
		}
		if result.Value != "" {
			t.Errorf("stale body was read: %q", result.Value)
		}
		if _, err := store.location.Reader(itemPath); !errors.Is(err, locations.ErrNotFound) {
			t.Error("stale copy was not removed")
		}
	})

	t.Run("old copy before Dencun is read", func(t *testing.T) {
		writeWithVersion(t, store, &testStaleData{BlockNumber: dencun - 1, Value: "kept"}, "6.5.0")
		result := &testStaleData{BlockNumber: dencun - 1}
		if err := store.ReadFromStore(result); err != nil {
			t.Fatalf("read failed: %v", err)
		}
		if result.Value != "kept" {
			t.Errorf("wrong value: %q", result.Value)
		}
	})

	t.Run("copy written by this version after Dencun is read", func(t *testing.T) {
		if err := store.Write(&testStaleData{BlockNumber: dencun + 1, Value: "fresh"}); err != nil {
			t.Fatal(err)
		}
		result := &testStaleData{BlockNumber: dencun + 1}
		if err := store.ReadFromStore(result); err != nil {
			t.Fatalf("read failed: %v", err)
		}
		if result.Value != "fresh" {
			t.Errorf("wrong value: %q", result.Value)
		}
	})

	t.Run("unknown chain treats every old copy as stale", func(t *testing.T) {
		other, err := NewStore(&StoreOptions{Location: MemoryCache, Chain: "nochain"})
		if err != nil {
			t.Fatal(err)
		}
		other.rootDir = "memory-nochain"
		writeWithVersion(t, other, &testStaleData{BlockNumber: 5, Value: "old"}, "6.7.9")
		result := &testStaleData{BlockNumber: 5}
		if err := other.ReadFromStore(result); !errors.Is(err, locations.ErrNotFound) {
			t.Fatalf("expected a miss, got %v", err)
		}
	})
}
