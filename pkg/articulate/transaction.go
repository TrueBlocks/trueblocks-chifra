package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/decode"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func (abiCache *AbiCache) ArticulateTransaction(tx *types.Transaction) (err error) {
	// The message (input that reads as text) is whatever the last try found; it is empty once a
	// definition fits.
	tx.ArticulatedTx, err = abiCache.decodeRecord(tx.To, tx.BlockNumber, len(tx.Input) >= 10, callRecord(tx.Input), func(abiMap *abi.SelectorSyncMap) (*types.Function, error) {
		art, message, err := articulateTx(tx, abiMap)
		tx.Message = message
		return art, err
	})
	if err != nil {
		return abiCache.returnError(err)
	}
	if tx.ArticulatedTx != nil {
		tx.Message = "" // a definition fits, perhaps one found before the last try
	}

	if err = abiCache.ArticulateReceipt(tx.Receipt); err != nil {
		return abiCache.returnError(err)
	}

	for index := range tx.Traces {
		if err = abiCache.ArticulateTrace(&tx.Traces[index]); err != nil {
			return abiCache.returnError(err)
		}
	}

	return nil
}

func articulateTx(tx *types.Transaction, abiMap *abi.SelectorSyncMap) (*types.Function, string, error) {
	var found *types.Function
	var message string
	var art *types.Function
	var selector string
	var input = tx.Input
	var outputData string
	if len(tx.Traces) > 0 && tx.Traces[0].Result != nil && len(tx.Traces[0].Result.Output) > 2 {
		outputData = tx.Traces[0].Result.Output[2:]
	}

	if len(input) >= 10 {
		selector = input[:10]
		inputData := input[10:]
		choice := chooseFunction(abiMap.GetValues(selector), inputData, outputData)
		found = choice.def
		if found != nil {
			art = found.Clone()
			if err := articulateFunction(art, withoutExtra(inputData, choice.extra), withoutExtra(outputData, choice.extraOut), choice.inputs, choice.outputs); err != nil {
				return found, "", err
			}
			art.SetExtraBytes(choice.extra)
			art.SetExtraOutputBytes(choice.extraOut)
		}
	}

	if found == nil && len(input) > 0 {
		var ok bool
		var msg string
		if msg, ok = decode.ArticulateString(tx.Input); ok {
			message = msg
		}
	}

	return art, message, nil
}
