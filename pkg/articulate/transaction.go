package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/decode"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func (abiCache *AbiCache) ArticulateTransaction(tx *types.Transaction) error {
	// TODO: This `Articulate` function is different from the other ones (for Log, etc.) because it
	// TODO: doesn't try to articulate the transaction by selector first.  It should.  But it doesn't.
	// TODO: The reason it doesn't is because of conflicting four-bytes (for example, `donate`)
	// if found, message, err := articulateTx(tx, &abiCache.AbiMap); err != nil {
	// 	return err
	//
	// } else if found != nil {
	// 	tx.ArticulatedTx = found
	// 	tx.Message = message
	//
	// } else {
	address := tx.To
	usable, err := abiCache.abiUsable(address, tx.BlockNumber, len(tx.Input) >= 10)
	if err != nil {
		return abiCache.returnError(err)
	}

	if usable {
		if tx.ArticulatedTx, tx.Message, err = articulateTx(tx, &abiCache.AbiMap); err != nil {
			return abiCache.returnError(err)
		}
	} else {
		if message, ok := decode.ArticulateString(tx.Input); ok {
			tx.Message = message
		}
	}
	// }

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
		found = chooseFunction(abiMap.GetValues(selector), inputData, outputData)
		if found != nil {
			art = found.Clone()
			if err := ArticulateFunction(art, inputData, outputData); err != nil {
				return found, "", err
			}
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
