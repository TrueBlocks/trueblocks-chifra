package base

var (
	Byzantium      = "byzantium"
	Constantinople = "constantinople"
	London         = "london"
	Merge          = "merge"
	Shanghai       = "shanghai"
	Dencun         = "dencun"
	FirstTrace     = "first_trace"
)

var knownBlocks = map[string]map[string]Blknum{
	"mainnet": {
		Byzantium:      4370000,
		Constantinople: 7280000,
		London:         12965000,
		Merge:          15537393,
		Shanghai:       17034870,
		Dencun:         19426587,
	},
	"sepolia": {
		Merge:    1450409,
		Shanghai: 2990908,
		Dencun:   5187023, // published fork block; not checked against a node
	},
	"optimism": {
		FirstTrace: 105235063,
	},
}

// KnownBlock returns the block at which the named fork happened on the chain, or zero if the
// chain or the fork is not in the table.
func KnownBlock(chain, blockName string) Blknum {
	return knownBlocks[chain][blockName]
}

// IsKnownBlockName returns true if the name is one of the forks above (on any chain).
func IsKnownBlockName(blockName string) bool {
	switch blockName {
	case Byzantium, Constantinople, London, Merge, Shanghai, Dencun, FirstTrace:
		return true
	}
	return false
}
