package articulate

import (
	"sync"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
)

type AbiCache struct {
	Conn           *rpc.Connection
	Chain          string
	AbiMap         abi.SelectorSyncMap
	contracts      *contractCache
	suppressErrors bool
	// Strict is left from --strict, whose order (the contract's own ABI first) is now the only one;
	// it changes nothing and goes when the flag does
	Strict  bool
	ownAbis sync.Map // address -> *abi.SelectorSyncMap, or nil when the contract has none
	// borrowed holds every contract ABI loaded in the run, the first met for an encoding first.
	// It is tried after the known set, for records nothing else decodes.
	borrowed abi.SelectorSyncMap
	// proxies remembers, per run, each contract's implementation (zero: not a proxy)
	proxyOf proxyFinder
	proxies sync.Map // base.Address -> base.Address
	// loader reads a contract's ABI from disk or downloads it; nil means abi.LoadContractAbi
	loader func(base.Address, *abi.SelectorSyncMap) error
	// guesses are bare signatures, tried only when nothing else decodes a record
	guesses *abi.GuessTable
}

func NewAbiCache(conn *rpc.Connection, suppressErrors, loadKnown bool) *AbiCache {
	ret := &AbiCache{
		Conn:           conn,
		Chain:          conn.Chain,
		AbiMap:         abi.SelectorSyncMap{},
		contracts:      &contractCache{hasCode: nodeCodeChecker(conn)},
		suppressErrors: suppressErrors,
		proxyOf:        conn.GetContractProxyAt,
	}

	if loadKnown {
		ret.guesses = abi.LoadGuesses(conn.Chain)
		if err := ret.AbiMap.LoadKnownAbis(conn.Chain); err != nil {
			// report error, but continue processing
			if !suppressErrors {
				logger.Error("error preloading known abis", "error", err)
			}
		}
	}

	return ret
}

func (abiCache *AbiCache) returnError(err error) error {
	if abiCache.suppressErrors {
		return nil
	}
	return err
}
