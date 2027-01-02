package rpc

import (
	"context"
	"errors"
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/prefunds"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
	"github.com/ethereum/go-ethereum"
)

func (conn *Connection) GetTransactionByNumberAndId(bn base.Blknum, txid base.Txnum) (*types.Transaction, error) {
	tx := &types.Transaction{
		BlockNumber:      bn,
		TransactionIndex: txid,
	}
	if err := conn.ReadFromCache(tx); err == nil {
		if err := conn.repairCachedReceipt(tx); err != nil {
			return nil, err
		}
		return tx, nil
	}

	trans, err := conn.getTransactionFromRpc(notAHash, notAHash, bn, txid)
	if err != nil {
		return nil, err
	}

	blockTs := conn.GetBlockTimestamp(bn)
	receiptReq := TxReceipt(bn, txid, blockTs, HideAttackReceipts)
	receipts, err := conn.GetReceipts(receiptReq)
	if err != nil {
		return nil, err
	}
	receipt := receipts[0]

	trans.Timestamp = blockTs
	trans.GasUsed = receipt.GasUsed
	trans.IsError = receipt.IsError
	trans.Receipt = &receipt

	err = conn.WriteToCache(trans, walk.Cache_Transactions, blockTs)
	return trans, err
}

// GetTransactionByAppearance returns the transaction at the appearance, without its traces.
// To get a transaction with its traces, ask GetTraces with a PerTx request naming the appearance.
func (conn *Connection) GetTransactionByAppearance(app *types.Appearance) (*types.Transaction, error) {
	return conn.getTransactionByAppearance(app, nil)
}

// getTransactionByAppearance reads the transaction at the appearance. If traceReq is not nil it
// also fetches the transaction's traces with that request (prefunds and rewards have none).
func (conn *Connection) getTransactionByAppearance(app *types.Appearance, traceReq *TraceRequest) (*types.Transaction, error) {
	theApp := types.Appearance{
		BlockNumber:      app.BlockNumber,
		TransactionIndex: app.TransactionIndex,
	}
	if !app.Address.IsZero() {
		theApp.Address = app.Address
	}

	bn := base.Blknum(theApp.BlockNumber)
	txid := base.Txnum(theApp.TransactionIndex)

	tx := &types.Transaction{
		BlockNumber:      bn,
		TransactionIndex: txid,
	}
	if err := conn.ReadFromCache(tx); err == nil {
		if err := conn.repairCachedReceipt(tx); err != nil {
			return nil, err
		}
		if traceReq != nil {
			traceReq.tx = tx
			traces, err := conn.getTxTraces(*traceReq)
			if err != nil {
				return nil, err
			}
			tx.Traces = traces
		}
		return tx, nil
	}

	// the header's error is returned: a timestamp of 0 would go into the receipt request and the
	// cache write (#4215)
	header, err := conn.GetBlockHeaderByNumber(bn)
	if err != nil {
		return nil, fmt.Errorf("reading the header of block %d: %w", bn, err)
	}
	blockTs := header.Timestamp
	if bn == 0 {
		if tx, err := conn.GetTransactionPrefundByApp(&theApp); err != nil {
			return nil, err
		} else {
			tx.Timestamp = blockTs
			err = conn.WriteToCache(tx, walk.Cache_Transactions, blockTs)
			return tx, err
		}
	} else if txid >= types.WithdrawalAmt && txid <= types.BlockReward {
		// Rewards and withdrawals (99999 ... 99995): made from the block's payouts for
		// this address and never cached, since the same appearance index holds a different
		// stand-in for each address (#4229).
		if block, err := conn.blockPayouts(bn, txid); err != nil {
			return nil, err
		} else {
			return types.RewardsFor(block, theApp.Address, txid)
		}
	}

	receiptReq := TxReceipt(bn, txid, blockTs, HideAttackReceipts)
	receipts, err := conn.GetReceipts(receiptReq)
	if err != nil {
		return nil, err
	}
	receipt := receipts[0]

	trans, err := conn.getTransactionFromRpc(notAHash, notAHash, bn, txid)
	if err != nil {
		return nil, err
	}

	trans.Timestamp = blockTs
	trans.GasUsed = receipt.GasUsed
	trans.IsError = receipt.IsError
	trans.Receipt = &receipt

	err = conn.WriteToCache(trans, walk.Cache_Transactions, blockTs)
	if err == nil && traceReq != nil {
		traceReq.tx = trans
		if traces, err := conn.getTxTraces(*traceReq); err != nil {
			return nil, err
		} else {
			trans.Traces = traces
		}
	}
	return trans, err
}

// GetTransactionAppByHash returns a transaction's appearance if it's a valid transaction
func (conn *Connection) GetTransactionAppByHash(hash string) (types.Appearance, error) {
	var ret types.Appearance
	if trans, err := conn.getTransactionFromRpc(notAHash, base.HexToHash(hash), base.NOPOSN, base.NOPOSN); err != nil {
		return ret, err
	} else {
		ret.BlockNumber = uint32(trans.BlockNumber)
		ret.TransactionIndex = uint32(trans.TransactionIndex)
		return ret, nil
	}
}

// GetTransactionHashByNumberAndID returns a transaction's hash if it's a valid transaction
func (conn *Connection) GetTransactionHashByNumberAndID(bn base.Blknum, txId base.Txnum) (base.Hash, error) {
	if trans, err := conn.getTransactionFromRpc(notAHash, notAHash, bn, txId); err != nil {
		return base.Hash{}, err
	} else {
		return trans.Hash, nil
	}
}

// GetTransactionHashByHash returns a transaction's hash if it's a valid transaction, an empty string otherwise
func (conn *Connection) GetTransactionHashByHash(hash string) (string, error) {
	if trans, err := conn.getTransactionFromRpc(notAHash, base.HexToHash(hash), base.NOPOSN, base.NOPOSN); err != nil {
		return "", err
	} else {
		return trans.Hash.Hex(), nil
	}
}

// GetTransactionHashByHashAndID returns a transaction's hash if it's a valid transaction
func (conn *Connection) GetTransactionHashByHashAndID(hash string, txId base.Txnum) (string, error) {
	if trans, err := conn.getTransactionFromRpc(base.HexToHash(hash), notAHash, base.NOPOSN, txId); err != nil {
		return "", err
	} else {
		return trans.Hash.Hex(), nil
	}
}

func (conn *Connection) GetTransactionPrefundByApp(theApp *types.Appearance) (tx *types.Transaction, err error) {
	// TODO: performance - This loads and then drops the file every time it's called. Quite slow.
	// TODO: performance - in the old C++ we stored these values in a pre fundAddrMap so that given a txid in block zero
	// TODO: performance - we knew which address was granted allocation at that transaction.
	prefundPath := prefunds.GetPrefundPath(conn.Chain)
	if prefundMap, err := prefunds.LoadPrefundMap(conn.Chain, prefundPath); err != nil {
		return nil, err
	} else {
		var blockHash base.Hash
		var ts base.Timestamp
		if block, err := conn.GetBlockHeaderByNumber(0); err != nil {
			return nil, err
		} else {
			blockHash = block.Hash
			ts = block.Timestamp
		}

		entry := (*prefundMap)[theApp.Address]
		if entry.Address == theApp.Address {
			ret := types.Transaction{
				BlockHash:        blockHash,
				BlockNumber:      base.Blknum(theApp.BlockNumber),
				TransactionIndex: base.Txnum(theApp.TransactionIndex),
				Timestamp:        ts,
				From:             base.PrefundSender,
				To:               theApp.Address,
				Value:            entry.Prefund,
			}
			return &ret, nil
		}
	}
	return nil, errors.New("not found")
}

// GetTransactionCountInBlock returns the number of transactions in a block
func (conn *Connection) GetTransactionCountInBlock(bn base.Blknum) (uint64, error) {
	// TODO: Can we use our Query here?
	if ec, err := conn.getClient(); err != nil {
		return 0, err
	} else {
		defer ec.Close()

		block, err := ec.BlockByNumber(context.Background(), base.BiFromBn(bn))
		if err != nil {
			return 0, err
		}

		cnt, err := ec.TransactionCount(context.Background(), block.Hash())
		return uint64(cnt), err
	}
}

var (
	notAHash = base.Hash{}
)

func (conn *Connection) getTransactionFromRpc(blkHash base.Hash, txHash base.Hash, bn base.Blknum, txid base.Txnum) (*types.Transaction, error) {
	method := "eth_getTransactionByBlockNumberAndIndex"
	params := query.Params{fmt.Sprintf("0x%x", bn), fmt.Sprintf("0x%x", txid)}
	if txHash != notAHash {
		method = "eth_getTransactionByHash"
		params = query.Params{txHash.Hex()}
	} else if blkHash != notAHash {
		method = "eth_getTransactionByBlockHashAndIndex"
		params = query.Params{blkHash.Hex(), fmt.Sprintf("0x%x", txid)}
	}

	if trans, err := query.Query[types.Transaction](conn.Chain, method, params); err != nil {
		return &types.Transaction{
			Receipt: &types.Receipt{},
		}, err
	} else if trans.Hash.IsZero() {
		return &types.Transaction{
			Receipt: &types.Receipt{},
		}, ethereum.NotFound
	} else {
		return trans, nil
	}
}
