package topics

import "github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"

// TransferTopic is here because these three topics make up almost all of the logs in the entire history
// of the chain, we get significant speed-ups if we handle these items without regular processing.
var TransferTopic = base.HexToHash(
	"0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef",
)
var ApprovalTopic = base.HexToHash(
	"0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925",
)
var EnsTransferTopic = base.HexToHash(
	"0xd4735d920b0f87494915f556dd9b54c8f309026070caea5c737245152564d266",
)

var ApprovalFourbyte = string("0x095ea7b3")

// DepositTopic is Deposit(address indexed dst, uint256 wad): ETH wrapped into WETH for dst.
var DepositTopic = base.HexToHash(
	"0xe1fffcc4923d04b559f4d29a8bfc6cda04eb5b0d3c460751c2402c5c5cc9109c",
)

// WithdrawalTopic is Withdrawal(address indexed src, uint256 wad): WETH unwrapped into ETH for src.
var WithdrawalTopic = base.HexToHash(
	"0x7fcf532c15f0a6db0bd6d0e038bea71d30d808c7d98cb3bf7268a95bf5081b65",
)

// BalanceTopics are events other than Transfer that move a token's balance for the one address
// they name (topics[1]) by the amount in their data. The value says whether the amount comes in
// (true) or goes out (false). This is a list of events, never of contracts: a log is counted
// only if it has the event's shape, its contract is a token, and the same contract logs no
// Transfer to or from 0x0 for that address in the transaction (which would count it twice).
var BalanceTopics = map[base.Hash]bool{
	DepositTopic:    true,
	WithdrawalTopic: false,
}

var KnownTopics = map[base.Hash]bool{
	TransferTopic: true,
	ApprovalTopic: true,
}
