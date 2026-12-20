package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	goEthAbi "github.com/ethereum/go-ethereum/accounts/abi"
)

func (abiCache *AbiCache) ArticulateTrace(trace *types.Trace) (err error) {
	trace.ArticulatedTrace, err = abiCache.decodeRecord(trace.Action.To, trace.BlockNumber, len(trace.Action.Input) >= 10, callRecord(trace.Action.Input), func(abiMap *abi.SelectorSyncMap) (*types.Function, error) {
		return articulateTrace(trace, abiMap)
	})
	return abiCache.returnError(err)
}

func articulateTrace(trace *types.Trace, abiMap *abi.SelectorSyncMap) (articulated *types.Function, err error) {
	input := trace.Action.Input
	if len(input) < 10 {
		return
	}

	if trace.Result == nil {
		return
	}
	outputHex := ""
	if len(trace.Result.Output) >= 2 {
		outputHex = trace.Result.Output[2:]
	}
	choice := chooseFunction(abiMap.GetValues(input[:10]), input[10:], outputHex)
	if choice.def == nil {
		return
	}
	extra, extraOut := choice.extra, choice.extraOut

	// Clone the function to avoid modifying the cached instance
	articulated = choice.def.Clone()
	articulated.SetExtraBytes(extra)
	articulated.SetExtraOutputBytes(extraOut)

	var abiMethod *goEthAbi.Method

	if len(trace.Action.Input) >= 10 {
		abiMethod, err = articulated.GetAbiMethod()
		if err != nil {
			return nil, err
		}
		err = decodeArguments(
			abiMethod.Inputs,
			withoutExtra(trace.Action.Input[10:], extra),
			nil,
			articulated.Inputs,
			choice.inputs,
		)
		if err != nil {
			return
		}
	}

	abiMethod, err = articulated.GetAbiMethod()
	if err != nil {
		return nil, err
	}
	if len(trace.Result.Output) >= 2 {
		err = decodeArguments(
			abiMethod.Outputs,
			withoutExtra(trace.Result.Output[2:], extraOut),
			nil,
			articulated.Outputs,
			choice.outputs,
		)
	}

	return
}
