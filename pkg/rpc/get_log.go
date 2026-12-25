package rpc

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// GetLogsByNumber returns the logs of a block. It follows GetReceipts' rules: with
// HideAttackReceipts, a block holding a transaction listed in shanghai.csv is not asked for in one
// request (that would include the listed one); its logs are taken from its receipts, asked for one
// transaction at a time, and a listed transaction has none. Those are not cached.
func (conn *Connection) GetLogsByNumber(bn base.Blknum, ts base.Timestamp, mode ReceiptMode) ([]types.Log, error) {
	if err := (ReceiptRequest{mode: mode}).check(); err != nil {
		return nil, err
	}

	logGroup := &types.LogGroup{
		BlockNumber:      bn,
		TransactionIndex: base.NOPOSN,
	}
	if err := conn.ReadFromCache(logGroup); err == nil {
		return logGroup.Logs, nil
	}

	if mode == HideAttackReceipts {
		if listed, err := types.BlockHasListedAttack(conn.Chain, bn); err != nil {
			return nil, err
		} else if listed {
			receipts, err := conn.getBlockReceiptsOneByOne(bn)
			if err != nil {
				return nil, err
			}
			logs := make([]types.Log, 0)
			for _, receipt := range receipts {
				for _, log := range receipt.Logs {
					log.Timestamp = ts
					logs = append(logs, log)
				}
			}
			return logs, nil
		}
	}

	filter := LogFilter{
		FromBlock: bn,
		ToBlock:   bn,
	}

	if logs, err := conn.getLogsFromRpc(filter); err != nil {
		return logs, err
	} else {
		logGroup := &types.LogGroup{
			BlockNumber:      bn,
			TransactionIndex: base.NOPOSN,
			Logs:             logs,
		}
		err = conn.WriteToCache(logGroup, walk.Cache_Logs, ts)
		return logs, err
	}
}

// GetLogsCountInBlock returns the number of logs in a block
func (conn *Connection) GetLogsCountInBlock(bn base.Blknum, ts base.Timestamp, mode ReceiptMode) (uint64, error) {
	if logs, err := conn.GetLogsByNumber(bn, ts, mode); err != nil {
		return 0, err
	} else {
		return uint64(len(logs)), nil
	}
}

func (conn *Connection) getLogsFromRpc(filter LogFilter) ([]types.Log, error) {
	p := struct {
		FromBlock string   `json:"fromBlock"`
		ToBlock   string   `json:"toBlock"`
		Address   []string `json:"address"` // sorry for the weird conversion...
		Topics    []string `json:"topics"`
	}{
		FromBlock: fmt.Sprintf("0x%x", filter.FromBlock),
		ToBlock:   fmt.Sprintf("0x%x", filter.ToBlock),
	}
	for _, addr := range filter.Emitters {
		p.Address = append(p.Address, addr.Hex())
	}
	for _, topic := range filter.Topics {
		p.Topics = append(p.Topics, topic.Hex())
	}

	method := "eth_getLogs"
	params := query.Params{p}

	if logs, err := query.Query[[]types.Log](conn.Chain, method, params); err != nil {
		return []types.Log{}, err

	} else if logs == nil || len(*logs) == 0 {
		return []types.Log{}, nil

	} else {
		curBlock := types.LightBlock{
			BlockNumber: base.NOPOSN,
			Timestamp:   base.NOPOSI,
		}
		for i := range *logs {
			r := &(*logs)[i] // avoid a copy, don't change
			if r.BlockNumber != curBlock.BlockNumber {
				curBlock = types.LightBlock{
					BlockNumber: (*logs)[i].BlockNumber,
					Timestamp:   conn.GetBlockTimestamp(r.BlockNumber),
				}
			}
			r.BlockNumber = curBlock.BlockNumber
			r.Timestamp = curBlock.Timestamp
		}

		// TODO: BOGUS - avoid copy
		return *logs, nil
	}
}

type LogFilter struct {
	BlockHash base.Hash      `json:"blockHash"`
	Emitters  []base.Address `json:"emitters"`
	FromBlock base.Blknum    `json:"fromBlock"`
	ToBlock   base.Blknum    `json:"toBlock"`
	Topics    []base.Hash    `json:"topics"`
}

func NewLogFilter(emitters []string, topics []string) *LogFilter {
	logFilter := &LogFilter{}
	for _, e := range emitters {
		logFilter.Emitters = append(logFilter.Emitters, base.HexToAddress(e))
	}
	for _, t := range topics {
		logFilter.Topics = append(logFilter.Topics, base.HexToHash(t))
	}
	return logFilter
}

func (filter *LogFilter) PassesFilter(log *types.Log) bool {
	foundEmitter := false
	for _, e := range filter.Emitters {
		if e == log.Address {
			foundEmitter = true
			break
		}
	}

	topicsFound := 0
	for _, t := range filter.Topics {
		for _, lt := range log.Topics {
			if t == lt {
				topicsFound++
			}
		}
	}

	passesEmitter := len(filter.Emitters) == 0 || foundEmitter
	passesTopic := len(filter.Topics) == 0 || topicsFound > 0

	return passesEmitter && passesTopic
}
