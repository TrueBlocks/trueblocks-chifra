package ledger

import (
	"encoding/json"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/names"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// ReconcilerOptions defines the configuration options for the Reconciler.
// It includes filters, block ranges, and appearance settings for reconciliation.
type ReconcilerOptions struct {
	AccountFor   base.Address
	FirstBlock   base.Blknum
	LastBlock    base.Blknum
	AsEther      bool
	UseTraces    bool
	Reversed     bool
	AssetFilters []base.Address
	AppFilters   *types.AppearanceFilter
	// StartsPartway is true when the run starts after the account's first appearance. In such a
	// run an asset's first block has no balance carried in, so it is never read from or written
	// to the statements cache (#4194).
	StartsPartway bool
	// NoCacheWrite is true when the run may drop some of the account's transactions in a block
	// (--fourbytes, --reverted), so no block it works out is complete enough to cache.
	NoCacheWrite bool
}

// -----------------------------------------------------------------
// Reconciler performs reconciliation of blockchain data for a specific account.
// It manages connections, options, and intermediate data structures.
type Reconciler struct {
	Connection     *rpc.Connection
	Opts           *ReconcilerOptions
	ShowDebugging  bool
	RemoveAirdrops bool
	Running        map[assetHolder]runningBalance
	AssetMap       map[assetHolder]*types.Name
	Names          map[base.Address]types.Name
	lastReconNote  string
	pending        *pendingBlock
	ethEnd         *ethMark
	ethBal         map[base.Blknum]*base.Wei
	tokens         map[base.Address]bool
	nfts           map[base.Address]bool
	unreadable     map[balanceOptions]bool // token balances the contract gave none for (#4240)
	nodeErr        error                   // a question isToken or isNft couldn't put to the node (#4215)
}

// -----------------------------------------------------------------
func (r *Reconciler) String() string {
	bytes, _ := json.MarshalIndent(r, "", "  ")
	return string(bytes)
}

// -----------------------------------------------------------------
func NewReconciler(conn *rpc.Connection, opts *ReconcilerOptions) *Reconciler {
	parts := types.Custom | types.Prefund | types.Regular
	names, _ := names.LoadNamesMap("mainnet", parts, []string{})
	r := &Reconciler{
		Opts:           opts,
		Connection:     conn,
		Names:          names,
		ShowDebugging:  true,
		RemoveAirdrops: true,
		Running:        make(map[assetHolder]runningBalance),
		AssetMap:       make(map[assetHolder]*types.Name),
		tokens:         make(map[base.Address]bool),
		nfts:           make(map[base.Address]bool),
	}
	return r
}
