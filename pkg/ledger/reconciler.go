package ledger

import (
	"encoding/json"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/names"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// ReconcilerOptions defines the configuration options for the Reconciler.
// It includes filters, block ranges, and appearance settings for reconciliation.
type ReconcilerOptions struct {
	AccountFor       base.Address
	FirstBlock       base.Blknum
	LastBlock        base.Blknum
	AsEther          bool
	UseTraces        bool
	Reversed         bool
	AssetFilters     []base.Address
	AppFilters       *types.AppearanceFilter
	StartsPartway    bool              // starts after the first appearance: an asset's first block isn't cached (#4194)
	NoCacheWrite     bool              // --fourbytes or --reverted may drop transactions, so nothing is cached
	AppearanceBlocks []base.Blknum     // every block the account appears in, for locating gaps (#4249)
	Facts            *tokenfacts.Facts // old NFTs' kinds and rebasing tokens (#4249, #4254); nil means none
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
	lastGapNote    string    // the last gap noted, so a repeated one is dropped with its located lines
	keptNotes      *[]string // every note, in order, when a test asks for them
	pending        *pendingBlock
	ethEnd         *ethMark
	ethBal         map[base.Blknum]*base.Wei
	tokens         map[base.Address]bool
	nfts           map[base.Address]bool
	balanceOf      map[base.Address]bool                                               // whether a contract gives a balance, asked before probing it (#4249)
	unreadable     map[balanceOptions]bool                                             // token balances the contract gave none for (#4240)
	nodeErr        error                                                               // a question isToken or isNft couldn't put to the node (#4215)
	balanceReader  func(asset, holder base.Address, bn base.Blknum) (*base.Wei, error) // the node, in locateGap; tests replace it (#4249)
	logsReader     func(bn base.Blknum) ([]types.Log, error)                           // the same, for logs
	locateNotice   func(msg string)                                                    // replaces the still-locating warning in tests (watchLocate)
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
