package scrapePkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestRescrapeTargets(t *testing.T) {
	chunks := []ranges.FileRange{
		{First: 0, Last: 0},
		{First: 1, Last: 590510},
		{First: 590511, Last: 864345},
		// a gap: 864346-1000000
		{First: 1000001, Last: 1076302},
	}
	tests := []struct {
		name    string
		blocks  []string
		want    []string
		wantErr string
	}{
		{"one block", []string{"700000"}, []string{"000590511-000864345"}, ""},
		{"duplicates collapse and sort", []string{"1050000", "600000", "864345", "1076302"}, []string{"000590511-000864345", "001000001-001076302"}, ""},
		{"first and last blocks of a chunk", []string{"1", "590510"}, []string{"000000001-000590510"}, ""},
		{"a block in no chunk", []string{"900000"}, []string{"block 900000"}, ""},
		{"gap blocks stay separate and sort with chunks", []string{"950000", "900000", "900000", "700000"}, []string{"000590511-000864345", "block 900000", "block 950000"}, ""},
		{"past the last finalized block", []string{"1076303"}, nil, "past the last finalized block"},
		{"genesis", []string{"0"}, nil, "genesis chunk"},
		{"not a number", []string{"12a"}, nil, "not a block number"},
		{"one bad block fails the whole list", []string{"700000", "2000000"}, nil, "past the last finalized block"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rescrapeTargets(tt.blocks, chunks, 1076302)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i].String() != tt.want[i] {
					t.Errorf("target %d = %s, want %s", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestCutBefore(t *testing.T) {
	if cutBefore(1999999, 5, 2000000) {
		t.Error("cut below the limit")
	}
	if !cutBefore(2000000, 5, 2000000) || !cutBefore(2000017, 1, 2000000) {
		t.Error("no cut before a block with appearances at or past the limit")
	}
	if cutBefore(2000017, 0, 2000000) {
		t.Error("cut before a block with no appearances; it belongs to the full chunk")
	}
}

func TestChunkEnds(t *testing.T) {
	tests := []struct {
		name      string
		bn        base.Blknum
		nBefore   int
		thisCount int
		isSnap    bool
		wantDone  bool
		wantErr   bool
	}{
		{"below the limit, not a snap", 150, 1999990, 5, false, false, false},
		{"limit reached at the old end", 200, 1999990, 10, false, true, false},
		{"limit passed at the old end", 200, 1999990, 27, false, true, false},
		{"full, then an empty old end", 200, 2000027, 0, false, true, false},
		{"full, then empty blocks before the old end", 150, 2000027, 0, false, false, false},
		{"snap at the old end", 200, 10, 0, true, true, false},
		{"limit reached early", 150, 1999990, 10, false, false, false},
		{"full before a block with appearances", 150, 2000000, 3, false, false, true},
		{"full before the old end, which has appearances", 200, 2000000, 3, false, false, true},
		{"snap reached early", 150, 10, 0, true, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			done, err := chunkEnds(tt.bn, 200, tt.nBefore, tt.thisCount, 2000000, tt.isSnap)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if done != tt.wantDone {
				t.Errorf("done = %v, want %v", done, tt.wantDone)
			}
		})
	}
}

// withTempIndex points the index (and so the manifest) at a temporary folder.
func withTempIndex(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func TestFinalizedRanges(t *testing.T) {
	withTempIndex(t)
	folder := filepath.Join(config.PathToIndex("mainnet"), "finalized")
	for _, name := range []string{"000590511-000864345.bin", "000000001-000590510.bin", "000000000-000000000.bin", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got := finalizedRanges("mainnet")
	want := []string{"000000000-000000000", "000000001-000590510", "000590511-000864345"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i].String() != want[i] {
			t.Errorf("range %d = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestMarkManifest(t *testing.T) {
	withTempIndex(t)
	opts := &ScrapeOptions{}
	opts.Globals.Chain = "mainnet"
	rng := ranges.FileRange{First: 1, Last: 590510}

	// No manifest: nothing happens.
	if err := opts.markManifest(rng); err != nil {
		t.Fatal(err)
	}
	manifestFn := config.PathToManifestFile("mainnet")
	if _, err := os.Stat(manifestFn); err == nil {
		t.Fatal("markManifest created a manifest")
	}

	// A manifest listing the chunk: its hashes become the sentinel; others are untouched.
	man := &manifest.Manifest{
		Version: config.ExpectedVersion(),
		Chain:   "mainnet",
		Chunks: []types.ChunkRecord{
			{Range: "000000001-000590510", IndexHash: "QmIndexA", BloomHash: "QmBloomA"},
			{Range: "000590511-000864345", IndexHash: "QmIndexB", BloomHash: "QmBloomB"},
		},
	}
	if err := man.SaveManifest("mainnet", manifestFn); err != nil {
		t.Fatal(err)
	}
	if err := opts.markManifest(rng); err != nil {
		t.Fatal(err)
	}
	got, err := manifest.LoadManifest("mainnet", base.ZeroAddr, manifest.LocalCache)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got.Chunks {
		switch c.Range {
		case "000000001-000590510":
			if c.IndexHash != rescrapedHash || c.BloomHash != rescrapedHash {
				t.Errorf("rescraped chunk hashes = %s, %s; want the sentinel", c.IndexHash, c.BloomHash)
			}
		case "000590511-000864345":
			if c.IndexHash != "QmIndexB" || c.BloomHash != "QmBloomB" {
				t.Errorf("other chunk changed: %s, %s", c.IndexHash, c.BloomHash)
			}
		}
	}
}
