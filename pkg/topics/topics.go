package topics

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/ethereum/go-ethereum/crypto"
)

// topicOf returns the keccak256 hash of an event signature, the value a log carries in topics[0].
// The signature is the event's name and its parameter types, with no spaces and no names.
func topicOf(signature string) base.Hash {
	return base.BytesToHash(crypto.Keccak256([]byte(signature)))
}

// fourbyteOf returns the first four bytes of the keccak256 hash of a function signature, the
// selector that starts a transaction's input, as 0x-prefixed hex.
func fourbyteOf(signature string) string {
	return "0x" + base.Bytes2Hex(crypto.Keccak256([]byte(signature))[:4])
}

// TransferTopic is here because these three topics make up almost all of the logs in the entire history
// of the chain, we get significant speed-ups if we handle these items without regular processing.
// 0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef
var TransferTopic = topicOf("Transfer(address,address,uint256)")

// 0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925
var ApprovalTopic = topicOf("Approval(address,address,uint256)")

// ApprovalForAllTopic is ApprovalForAll(address indexed owner, address indexed operator, bool
// approved), the ERC-721 and ERC-1155 approval. Like Approval, it moves no balance.
// 0x17307eab39ab6107e8899845ad3d59bd9653f200f220920489ca2b5937696c31
var ApprovalForAllTopic = topicOf("ApprovalForAll(address,address,bool)")

// 0x095ea7b3
var ApprovalFourbyte = fourbyteOf("approve(address,uint256)")

// DepositTopic is Deposit(address indexed dst, uint256 wad): ETH wrapped into WETH for dst.
// 0xe1fffcc4923d04b559f4d29a8bfc6cda04eb5b0d3c460751c2402c5c5cc9109c
var DepositTopic = topicOf("Deposit(address,uint256)")

// WithdrawalTopic is Withdrawal(address indexed src, uint256 wad): WETH unwrapped into ETH for src.
// 0x7fcf532c15f0a6db0bd6d0e038bea71d30d808c7d98cb3bf7268a95bf5081b65
var WithdrawalTopic = topicOf("Withdrawal(address,uint256)")

// MintTopic is Mint(address indexed guy, uint256 wad): DSToken (Maker's PETH, SAI and others)
// creating wad tokens for guy, with no Transfer logged (#4249).
// 0x0f6798a560793a54c3bcfe86a93cde1e73087d944c0ea20544137d4121396885
var MintTopic = topicOf("Mint(address,uint256)")

// BurnTopic is Burn(address indexed guy, uint256 wad): DSToken destroying wad of guy's tokens,
// with no Transfer logged (#4249).
// 0xcc16f5dbb4873280815c1ee09dbd06736cffcc184412cf7a71a0fdb75d397ca5
var BurnTopic = topicOf("Burn(address,uint256)")

// BalanceTopics are events other than Transfer that move a token's balance for the one address
// they name (topics[1]) by the amount in their data. The value says whether the amount comes in
// (true) or goes out (false). This is a list of events, never of contracts: a log is counted
// only if it has the event's shape, its contract is a token, and the same contract logs no
// Transfer to or from 0x0 for that address in the transaction (which would count it twice).
//
// The list is kept short on purpose. An event joins it only after a real example has been checked
// against the chain's balances: a name and a shape are not enough (Uniswap's Mint names the
// router, not the holder). Any other event that names an account is still caught, by reading the
// balance instead of the event (Receipt.UnreadAssets, #4249).
var BalanceTopics = map[base.Hash]bool{
	DepositTopic:    true,
	WithdrawalTopic: false,
	MintTopic:       true,
	BurnTopic:       false,
}

var KnownTopics = map[base.Hash]bool{
	TransferTopic: true,
	ApprovalTopic: true,
}
