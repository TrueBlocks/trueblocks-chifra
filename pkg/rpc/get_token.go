package rpc

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/decode"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// erc721SupportsInterfaceData is the data needed to call the ERC-721 supportsInterface function
// 0x01ffc9a7: supportsInterface -- eips.ethereum.org/EIPS/eip-165
// 0x80ac58cd: ERC-721 interface ID -- eips.ethereum.org/EIPS/eip-721
const erc721SupportsInterfaceData = "0x01ffc9a780ac58cd00000000000000000000000000000000000000000000000000000000"

type tokenStateSelector = string

// TODO: If we used encoding we could use the function signature instead of the selector.

const tokenStateTotalSupply tokenStateSelector = "0x18160ddd"
const tokenStateDecimals tokenStateSelector = "0x313ce567"
const tokenStateSymbol tokenStateSelector = "0x95d89b41"
const tokenStateName tokenStateSelector = "0x06fdde03"
const tokenStateBalanceOf tokenStateSelector = "0x70a08231"

// ErrNotAToken means the contract answered but gave no name, symbol or decimals. Any other error
// from GetTokenState means the question could not be asked or answered (#4164).
var ErrNotAToken = errors.New("address is not token")

// GetTokenState returns token state for given block. `hexBlockNo` can be "latest" or "" for the latest
// block or decimal number or hex number with 0x prefix. (search: FromRpc)
func (conn *Connection) GetTokenState(tokenAddress base.Address, hexBlockNo string) (token *types.Token, err error) {
	if hexBlockNo != "" && hexBlockNo != "latest" && !strings.HasPrefix(hexBlockNo, "0x") {
		hexBlockNo = fmt.Sprintf("0x%x", base.MustParseUint64(hexBlockNo))
	}
	payloads := []query.BatchPayload{
		{
			Key: "name",
			Payload: &query.Payload{
				Method: "eth_call",
				Params: query.Params{
					map[string]any{
						"to":   tokenAddress,
						"data": tokenStateName,
					},
					hexBlockNo,
				},
			},
		},
		{
			Key: "symbol",
			Payload: &query.Payload{
				Method: "eth_call",
				Params: query.Params{
					map[string]any{
						"to":   tokenAddress,
						"data": tokenStateSymbol,
					},
					hexBlockNo,
				},
			},
		},
		{
			Key: "decimals",
			Payload: &query.Payload{
				Method: "eth_call",
				Params: query.Params{
					map[string]any{
						"to":   tokenAddress,
						"data": tokenStateDecimals,
					},
					hexBlockNo,
				},
			},
		},
		{
			Key: "totalSupply",
			Payload: &query.Payload{
				Method: "eth_call",
				Params: query.Params{
					map[string]any{
						"to":   tokenAddress,
						"data": tokenStateTotalSupply,
					},
					hexBlockNo,
				},
			},
		},
	}
	// Supports interface: ERC-721, plus the two ERC-165 questions that show the answer is real
	for _, q := range []struct{ key, data string }{
		{"erc721", erc721SupportsInterfaceData},
		{"erc165", erc165SupportsInterfaceData},
		{"erc165invalid", erc165InvalidSupportsInterfaceData},
	} {
		payloads = append(payloads, query.BatchPayload{
			Key: q.key,
			Payload: &query.Payload{
				Method: "eth_call",
				Params: query.Params{map[string]any{"to": tokenAddress, "data": q.data}, hexBlockNo},
			},
		})
	}

	batch, err := query.QueryBatch[string](conn.Chain, payloads)
	if err != nil {
		return
	}
	results, err := answers(batch, "name", "symbol", "decimals", "totalSupply", "erc721", "erc165", "erc165invalid")
	if err != nil {
		return nil, err
	}

	name, _ := decode.ArticulateStringOrBytes(results["name"])
	symbol, _ := decode.ArticulateStringOrBytes(results["symbol"])

	var decimals uint64 = 0
	strDecimals := results["decimals"]
	parsedDecimals, parseErr := strconv.ParseUint(strDecimals, 0, 8)
	if parseErr == nil {
		decimals = uint64(parsedDecimals)
	}

	totalSupply := base.HexToWei(results["totalSupply"])

	// TODO: Maybe reconcsider this
	// TODO: According to ERC-20, name, symbol and decimals are optional, but such a token
	// TODO: would be of no use to us
	if name == "" && symbol == "" && decimals == 0 {
		return nil, fmt.Errorf("%s %w", tokenAddress.Hex(), ErrNotAToken)
	}

	tokenType := types.TokenErc20
	if erc721FromAnswers(results) {
		tokenType = types.TokenErc721
	}

	token = &types.Token{
		Address:     tokenAddress,
		Decimals:    decimals,
		HasDecimals: parseErr == nil,
		Name:        name,
		Symbol:      symbol,
		TotalSupply: *totalSupply,
		TokenType:   tokenType,
	}

	return
}

// answers reads the replies to questions put to a contract (name, symbol, supportsInterface…),
// where a revert or other EVM failure (an invalid opcode, for example) is the contract's answer
// that it doesn't have the function: it reads as "", the
// same as no answer. Any other error (the node's, or no reply) is returned, since then the
// contract was never really asked (#4240).
func answers(batch map[string]*query.BatchResult[string], keys ...string) (map[string]string, error) {
	ret := make(map[string]string, len(keys))
	for _, key := range keys {
		reply := batch[key]
		switch {
		case reply == nil:
			return nil, fmt.Errorf("%w (%s)", query.ErrNoReply, key)
		case reply.Err != nil && query.IsContractFailure(reply.Err):
			ret[key] = ""
		case reply.Err != nil:
			return nil, fmt.Errorf("%s: %w", key, reply.Err)
		default:
			ret[key] = *reply.Result
		}
	}
	return ret, nil
}

// The ERC-165 questions IsNft asks: the final ERC-721 interface id, the draft id CryptoKitties
// answers, ERC-165 itself, and 0xffffffff, which ERC-165 says an implementer must deny.
const (
	erc721DraftSupportsInterfaceData   = "0x01ffc9a79a20483d00000000000000000000000000000000000000000000000000000000"
	erc165SupportsInterfaceData        = "0x01ffc9a701ffc9a700000000000000000000000000000000000000000000000000000000"
	erc165InvalidSupportsInterfaceData = "0x01ffc9a7ffffffff00000000000000000000000000000000000000000000000000000000"
)

// IsNft says whether the contract at addr is a non-fungible token, asked at the latest block
// (nftFromAnswers has the rule). If the contract can't answer, the answer is no. If the node
// never answered (query.NodeFailed), the error is returned instead (#4215).
func (conn *Connection) IsNft(addr base.Address) (bool, error) {
	call := func(key, data string) query.BatchPayload {
		return query.BatchPayload{
			Key: key,
			Payload: &query.Payload{
				Method: "eth_call",
				Params: query.Params{map[string]any{"to": addr, "data": data}, "latest"},
			},
		}
	}
	payloads := []query.BatchPayload{
		call("erc721", erc721SupportsInterfaceData),
		call("erc721draft", erc721DraftSupportsInterfaceData),
		call("erc165", erc165SupportsInterfaceData),
		call("erc165invalid", erc165InvalidSupportsInterfaceData),
		call("decimals", string(tokenStateDecimals)),
	}
	batch, err := query.QueryBatch[string](conn.Chain, payloads)
	if err == nil {
		var results map[string]string
		if results, err = answers(batch, "erc721", "erc721draft", "erc165", "erc165invalid", "decimals"); err == nil {
			return nftFromAnswers(results), nil
		}
	}
	if query.NodeFailed(err) {
		// the node never answered: the answer isn't known, so it must not be taken as no (#4215)
		return false, fmt.Errorf("asking whether %s is an NFT: %w", addr.Hex(), err)
	}
	logger.Warn("Could not ask whether", addr.Hex(), "is an NFT, taken as no:", err)
	return false, nil
}

// nftFromAnswers decides IsNft from a contract's answers, keyed as IsNft asks them. A contract
// is an NFT only if it really implements ERC-165: it says yes to ERC-165 and no to 0xffffffff,
// the check ERC-165 prescribes. That keeps out contracts whose fallback function answers true to
// any call it doesn't know, such as TheDAO (#4234). Then it is an NFT if it says it supports
// ERC-721 (the final interface id, or the draft id CryptoKitties used), or if it has no
// decimals(): NFTs from before ERC-721 (Blockchain Cuties, for example) answer ERC-165 for their
// own interfaces and have no decimals, while fungible tokens have decimals.
func nftFromAnswers(results map[string]string) bool {
	if !implementsErc165(results) {
		return false
	}
	if says(results, "erc721", true) || says(results, "erc721draft", true) {
		return true
	}
	// A missing decimals() answers nothing (a revert) or "0x"; a token with no decimals answers a
	// full word of zero.
	hasDecimals := len(strings.TrimPrefix(results["decimals"], "0x")) >= 64
	return !hasDecimals
}

// erc721FromAnswers says whether GetTokenState's answers show an ERC-721 token: it really
// implements ERC-165 and says yes to the final ERC-721 interface id (#4234).
func erc721FromAnswers(results map[string]string) bool {
	return implementsErc165(results) && says(results, "erc721", true)
}

// implementsErc165 is the check ERC-165 prescribes: yes to ERC-165's own id and no to 0xffffffff.
// A contract whose fallback function answers true to any call it doesn't know fails it.
func implementsErc165(results map[string]string) bool {
	return says(results, "erc165", true) && says(results, "erc165invalid", false)
}

// says is true if the answer under key is a well-formed bool (wordBool) equal to want.
func says(results map[string]string, key string, want bool) bool {
	value, ok := wordBool(results[key])
	return ok && value == want
}

// wordBool reads a reply as a Solidity bool: exactly one 32-byte word holding 0 or 1. Anything
// else (empty, longer, or another value) is not a bool, and ok is false. A fallback function may
// send back anything, so a reply only counts as yes or no if it has that exact shape.
func wordBool(reply string) (value, ok bool) {
	word := strings.TrimPrefix(reply, "0x")
	if len(word) != 64 || strings.Trim(word[:63], "0") != "" {
		return false, false
	}
	switch word[63] {
	case '0':
		return false, true
	case '1':
		return true, true
	}
	return false, false
}

// ErrNoBalance means the token contract gave no balance: its balanceOf (or allowance) reverted or
// failed in the EVM, or it answered something that isn't a 32-byte number. The balance is unknown, not zero. Asking again
// gives the same answer, so it is not a failure to stop for; each caller decides what to do (#4240).
var ErrNoBalance = errors.New("the token contract gives no balance")

// balanceFromReply reads the node's reply to a balanceOf (or allowance) call. It returns the
// value, whether that value may be cached, and an error:
//   - a 32-byte word: its value, cached;
//   - "0x": no code at that block (before the token was deployed, or after it self-destructed),
//     so nobody holds any: 0, cached;
//   - a revert or other EVM failure, a missing result, or a result that isn't a 32-byte hex number: ErrNoBalance,
//     not cached;
//   - any other error from the node (pruned state, rate limit…), or no reply: that error, not
//     cached, since the real balance exists but wasn't read.
func balanceFromReply(reply *query.BatchResult[string]) (*base.Wei, bool, error) {
	switch {
	case reply == nil:
		return nil, false, query.ErrNoReply
	case reply.Err != nil && query.IsContractFailure(reply.Err):
		return nil, false, ErrNoBalance
	case reply.Err != nil:
		return nil, false, reply.Err
	case reply.Result == nil:
		return nil, false, ErrNoBalance
	}
	value := *reply.Result
	if value == "0x" {
		return base.NewWei(0), true, nil
	}
	digits := strings.TrimPrefix(value, "0x")
	if len(digits) == len(value) || len(digits) < 64 || !isHexDigits(digits) {
		return nil, false, ErrNoBalance
	}
	return base.HexToWei(value), true, nil
}

// isHexDigits says every character of s is a hex digit.
func isHexDigits(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// GetBalanceAtToken returns token balance for given block. A token contract that gives no
// balance returns ErrNoBalance (see balanceFromReply).
func (conn *Connection) GetBalanceAtToken(token, holder base.Address, bn base.Blknum) (*base.Wei, error) {
	if token.Equal(base.FAKE_ETH_ADDRESS) {
		return conn.getBalanceAt(holder, bn)
	}

	// Try reading from disk cache first
	tokenBalance := &types.Token{
		Holder:      holder,
		Address:     token,
		BlockNumber: bn,
	}
	if err := conn.ReadFromCache(tokenBalance); err == nil {
		return &tokenBalance.Balance, nil
	}

	hexBlockNo := fmt.Sprintf("0x%x", bn)
	if hexBlockNo != "" && hexBlockNo != "latest" && !strings.HasPrefix(hexBlockNo, "0x") {
		hexBlockNo = fmt.Sprintf("0x%x", base.MustParseUint64(hexBlockNo))
	}

	payloads := []query.BatchPayload{{
		Key: "balance",
		Payload: &query.Payload{
			Method: "eth_call",
			Params: query.Params{
				map[string]any{
					"to":   token.Hex(),
					"data": tokenStateBalanceOf + holder.Pad32(),
				},
				hexBlockNo,
			},
		},
	}}

	output, err := query.QueryBatch[string](conn.Chain, payloads)
	if err != nil {
		return nil, err
	}

	balance, cacheable, err := balanceFromReply(output["balance"])
	if err != nil {
		return nil, err
	}
	if !cacheable {
		return balance, nil
	}

	// Write to disk cache
	tokenBalance.Balance = *balance
	if ts, ok := conn.cacheTimestamp(bn); ok {
		tokenBalance.Timestamp = ts
		if err := conn.WriteToCache(tokenBalance, walk.Cache_Tokens, tokenBalance.Timestamp); err != nil {
			logger.Warn("Failed to write token balance to cache:", err)
		}
	}

	return balance, nil
}

// GetAllowanceAtToken returns token allowance for given block.
func (conn *Connection) GetAllowanceAtToken(token, owner, spender base.Address, bn base.Blknum) (*base.Wei, error) {
	if token.IsZero() {
		return base.NewWei(0), fmt.Errorf("token address cannot be zero")
	}
	if owner.IsZero() {
		return base.NewWei(0), fmt.Errorf("owner address cannot be zero")
	}
	if spender.IsZero() {
		return base.NewWei(0), fmt.Errorf("spender address cannot be zero")
	}

	approval := &types.Approval{
		Owner:       owner,
		Token:       token,
		Spender:     spender,
		BlockNumber: bn,
	}
	if err := conn.ReadFromCache(approval); err == nil {
		return &approval.Allowance, nil
	}

	funcSig := "0xdd62ed3e"
	data := funcSig + owner.Pad32() + spender.Pad32()

	var blockParam string
	if bn == 0 {
		blockParam = "latest"
	} else {
		blockParam = fmt.Sprintf("0x%x", bn)
	}

	payloads := []query.BatchPayload{{
		Key: "allowance",
		Payload: &query.Payload{
			Method: "eth_call",
			Params: query.Params{
				map[string]any{
					"to":   token.Hex(),
					"data": data,
				},
				blockParam,
			},
		},
	}}

	output, err := query.QueryBatch[string](conn.Chain, payloads)
	if err != nil {
		return base.NewWei(0), fmt.Errorf("failed to query token allowance: %w", err)
	}

	allowance, cacheable, err := balanceFromReply(output["allowance"])
	if err != nil {
		return nil, fmt.Errorf("failed to query token allowance: %w", err)
	}
	if !cacheable {
		return allowance, nil
	}

	// Write to disk cache
	approval.Allowance = *allowance
	approval.Timestamp = conn.GetBlockTimestamp(bn)
	if err := conn.WriteToCache(approval, walk.Cache_Approvals, approval.Timestamp); err != nil {
		logger.Warn("Failed to write approval to cache:", err)
	}

	return allowance, nil
}
