package articulate

import (
	"encoding/hex"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// ArticulateLog articulates a log by attaching the Articulated log structure if the ABI is found.
func (abiCache *AbiCache) ArticulateLog(log *types.Log) (err error) {
	log.ArticulatedLog, err = abiCache.decodeRecord(log.Address, log.BlockNumber, true, logRecord(log), func(abiMap *abi.SelectorSyncMap) (*types.Function, error) {
		return articulateLogFromMap(log, abiMap)
	})
	return abiCache.returnError(err)
}

func articulateLogFromMap(log *types.Log, abiMap *abi.SelectorSyncMap) (*types.Function, error) {
	if len(log.Topics) < 1 {
		return nil, nil
	}

	selector := "0x" + hex.EncodeToString(log.Topics[0].Bytes())
	found, extra, values := chooseEvent(abiMap.GetValues(selector), log.Topics, log.Data)
	if found == nil {
		return nil, nil // no definition for this event
	}
	artLog := found.Clone()
	artLog.SetExtraBytes(extra)

	abiEvent, err := artLog.GetAbiEvent()
	if err != nil {
		return artLog, err
	}
	data := log.Data
	if len(log.Data) > 1 {
		data = log.Data[2:]
	}

	if err = decodeArguments(abiEvent.Inputs, withoutExtra(data, extra), log.Topics, artLog.Inputs, values); err != nil {
		return artLog, err
	}

	return artLog, nil
}

func logRecord(log *types.Log) record {
	if len(log.Topics) < 1 {
		return record{nIndexed: -1}
	}
	return record{encoding: "0x" + hex.EncodeToString(log.Topics[0].Bytes()), data: strings.TrimPrefix(log.Data, "0x"), nIndexed: len(log.Topics) - 1}
}
