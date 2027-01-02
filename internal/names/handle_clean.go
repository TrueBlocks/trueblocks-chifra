package namesPkg

// TODO: New tests -- chifra names --autoname (address in the environment)
// TODO: New tests -- chifra names --autoname <address>

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/names"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/prefunds"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

func (opts *NamesOptions) HandleClean(rCtx *output.RenderCtx) error {
	_ = rCtx
	chain := opts.Globals.Chain

	label := "custom"
	db := names.DatabaseCustom
	if opts.Regular {
		label = "regular"
		db = names.DatabaseRegular
	}
	sourcePath := filepath.Join(config.MustGetPathToChainConfig(chain), string(db))
	logger.Info("Processing", label, "names file", "("+sourcePath+")")
	destinationLabel := sourcePath
	if opts.DryRun {
		destinationLabel = "standard output"
	}
	logger.Info("Writing results to", destinationLabel)

	var message string
	modifiedCount, err := opts.cleanNames()
	if err != nil {
		message = fmt.Sprintf("The %s names database was not cleaned", label)
		logger.Warn(message)
	} else {
		message = fmt.Sprintf("The %s names database was cleaned. %d names have been modified", label, modifiedCount)
		if modifiedCount == 1 {
			message = strings.Replace(message, "names have been", "name has been", 1)
		}
		logger.Info(message)
		if opts.Regular && !opts.DryRun && modifiedCount > 0 {
			// The build copies the repo's names.tab over this one, so a clean is lost unless copied back (#4164).
			logger.Info("To keep these changes, copy", sourcePath, "to src/other/install/names/names.tab in trueblocks-core.")
			logger.Info("The next build overwrites the copy in the config folder.")
		}
	}

	if opts.Globals.IsApiMode() {
		fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
			_ = errorChan
			modelChan <- &types.Message{
				Msg: message,
			}
		}
		rCtx := output.NewRenderContext()
		_ = output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
	}
	return err
}

func (opts *NamesOptions) cleanNames() (int, error) {
	chain := opts.Globals.Chain

	parts := types.Custom
	if opts.Regular {
		parts = types.Regular
	}

	// Load databases
	allNames, err := names.LoadNamesMap(chain, parts, []string{})
	if err != nil {
		return 0, err
	}
	prefundMap, err := preparePrefunds(chain)
	if err != nil {
		return 0, err
	}

	// Prepare progress reporting. We will report percentage.
	total := len(allNames)
	var done atomic.Int32
	// changedCount counts rows that really differ after cleaning (#4164). It is kept here, not by the
	// progress reporter, so it is complete as soon as the iteration ends.
	var changedCount atomic.Int32
	// skippedCount counts rows the node could not be asked about; they are left as they were.
	var skippedCount atomic.Int32
	progressChan := make(chan int32)
	defer close(progressChan)
	// Listen on a channel and whenever it updates, call `reportProgress`
	go func() {
		for delta := range progressChan {
			doneNow := done.Add(delta)
			logger.PctProgress(doneNow, total, 10)
		}
	}()

	defer func() {
		// Clean line after progress report.
		if done.Load() > 0 {
			logger.CleanLine()
		}
	}()

	iterFunc := func(address base.Address, name types.Name) error {
		before := name
		if _, err := cleanName(chain, &name); err != nil {
			// One failed request must not cost the whole run: leave the row alone and go on. A later
			// clean checks it again (#4164).
			logger.Warn("could not check; row left as it was:", wrapErrorWithAddr(&address, err))
			skippedCount.Add(1)
			progressChan <- 1
			return nil
		}
		name.IsPrefund = prefundMap[name.Address]

		progressChan <- 1

		// A rule may act without changing anything; only a real difference counts and is written.
		if sameRow(&before, &name) {
			return nil
		}
		changedCount.Add(1)

		// update names in-memory cache
		dbType := names.DatabaseCustom
		if opts.Regular {
			dbType = names.DatabaseRegular
		}
		if err := names.UpdateName(dbType, chain, &name); err != nil {
			return wrapErrorWithAddr(&address, err)
		}
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errorChan := make(chan error)
	go utils.IterateOverMap(ctx, errorChan, allNames, iterFunc)

	// Block until we get an error from any of the iterations or the iteration finishes
	if stepErr := <-errorChan; stepErr != nil {
		cancel()
		return 0, stepErr
	}

	if skipped := skippedCount.Load(); skipped > 0 {
		logger.Warn(skipped, "names could not be checked and were left as they were. Run the clean again to check them.")
	}

	modifiedCount := int(changedCount.Load())
	if modifiedCount == 0 {
		return 0, nil
	}

	if opts.Regular {
		return modifiedCount, names.RegularWriteNames(chain, opts.DryRun)
	}

	return modifiedCount, names.CustomWriteNames(chain, opts.DryRun)
}

// sameRow reports whether two names would be written to the names file identically: it compares
// the values the file holds (#4164, #4178).
func sameRow(a, b *types.Name) bool {
	return a.Tags == b.Tags &&
		a.Address == b.Address &&
		a.Name == b.Name &&
		a.Symbol == b.Symbol &&
		a.Source == b.Source &&
		names.WrittenDecimals(a) == names.WrittenDecimals(b) &&
		a.Deleted == b.Deleted &&
		a.IsCustom == b.IsCustom &&
		a.IsPrefund == b.IsPrefund &&
		a.IsContract == b.IsContract &&
		a.IsErc20 == b.IsErc20 &&
		a.IsErc721 == b.IsErc721 &&
		a.Notes == b.Notes
}

// wrapErrorWithAddr prepends `err` with `address`, so that we can learn which name caused troubles
func wrapErrorWithAddr(address *base.Address, err error) error {
	return fmt.Errorf("%s: %w", address, err)
}

func preparePrefunds(chain string) (results map[base.Address]bool, err error) {
	prefunds, err := prefunds.LoadPrefunds(
		chain,
		prefunds.GetPrefundPath(chain),
		nil,
	)
	if err != nil {
		return
	}

	results = make(map[base.Address]bool, len(prefunds))
	for _, prefund := range prefunds {
		results[prefund.Address] = true
	}
	return
}

func cleanName(chain string, name *types.Name) (bool, error) {
	var modified bool
	var err error

	conn := rpc.TempConnection(chain)
	code, err := conn.GetContractCodeAt(name.Address, base.NOPOSN)
	if err != nil {
		return modified, err
	}

	modified = names.TrimFields(name) // every string field, broad whitespace (#4164)
	if cleanCommon(name) {
		modified = true
	}

	// A personal account pointing at borrowed code (EIP-7702) has code, so it is a contract on chain,
	// but a key still runs it: it keeps its tag and its notes say 7702 (#4164, #4178).
	if rpc.IsDelegationCode(code) {
		if clean7702(name) {
			modified = true
		}
		return modified, nil
	}

	// Any other code, or none, means the pointer (if there was one) is gone.
	if unmark7702(name) {
		modified = true
	}

	if len(code) == 0 {
		if mod := cleanNonContract(name); mod {
			modified = true
		}
		return modified, nil
	}

	// If this address is not a token, we're done
	tokenState, tokenErr := conn.GetTokenState(name.Address, "latest")

	// A failed question is not a "no": only a contract that answered with no token data loses its
	// token fields. Otherwise the row's token fields are left as they were (#4164).
	checked := tokenErr == nil || errors.Is(tokenErr, rpc.ErrNotAToken)
	if !checked {
		logger.Warn("could not check token state; token fields left as they were:", name.Address.Hex(), tokenErr)
	}

	contractModified, err := cleanContract(tokenState, name, checked)
	if err != nil {
		return modified, err
	}

	modified = modified || contractModified
	return modified, err
}

func cleanCommon(name *types.Name) (modified bool) {
	lowerCaseSource := strings.ToLower(name.Source)
	switch lowerCaseSource {
	case "etherscan":
		name.Source = "EtherScan.io"
		modified = true
	case "trueblocks":
		name.Source = "TrueBlocks.io"
		modified = true
	}

	sourceDedup, strModified := removeDoubleSpaces(name.Source)
	if strModified && name.Source != sourceDedup {
		name.Source = sourceDedup
		modified = true
	}

	return
}

func removeDoubleSpaces(str string) (string, bool) {
	if !strings.Contains(str, "  ") {
		return str, false
	}

	result := strings.ReplaceAll(str, "  ", " ")
	return result, true
}

// mergeParenthesizedText intelligently merges parenthetical content from oldName into tokenName
// Returns the tokenName with properly merged parenthetical content
func mergeParenthesizedText(tokenName, oldName string) string {
	// Extract parenthetical content from old name
	oldParenStart := strings.Index(oldName, "(")
	if oldParenStart == -1 {
		return tokenName // No parenthetical content in old name
	}
	oldParenEnd := strings.LastIndex(oldName, ")")
	if oldParenEnd == -1 || oldParenEnd <= oldParenStart {
		return tokenName // Invalid parentheses in old name
	}
	oldParenContent := oldName[oldParenStart+1 : oldParenEnd] // Content without parentheses

	// Check if token name has parenthetical content
	tokenParenStart := strings.Index(tokenName, "(")
	if tokenParenStart == -1 {
		// Token name has no parentheses, simply append the old parenthetical
		return strings.TrimSpace(tokenName) + " (" + oldParenContent + ")"
	}

	// Token name has parentheses, extract its content
	tokenParenEnd := strings.LastIndex(tokenName, ")")
	if tokenParenEnd == -1 || tokenParenEnd <= tokenParenStart {
		// Invalid parentheses in token name, append old parenthetical
		return strings.TrimSpace(tokenName) + " (" + oldParenContent + ")"
	}

	tokenParenContent := tokenName[tokenParenStart+1 : tokenParenEnd]
	tokenBaseName := strings.TrimSpace(tokenName[:tokenParenStart])

	// Check if old parenthetical content is already in token parenthetical content
	if strings.Contains(strings.ToLower(tokenParenContent), strings.ToLower(oldParenContent)) {
		return tokenName // Already contains the content, no change needed
	}

	// Merge the parenthetical content with comma separation
	mergedContent := strings.TrimSpace(tokenParenContent) + ", " + strings.TrimSpace(oldParenContent)
	return tokenBaseName + " (" + mergedContent + ")"
}

// cleanContract fixes a contract's row. checked is false when the token question could not be
// answered; the row's token fields are then left alone.
func cleanContract(token *types.Token, name *types.Name, checked bool) (modified bool, err error) {
	if !name.IsContract {
		// This is not a bug. We want to re-assign it here.
		name.IsContract = true
		modified = true
	}

	if token != nil {
		tokenModified := cleanToken(name, token)
		if !modified && tokenModified {
			modified = true
		}
	} else if checked {
		if name.IsErc20 || name.IsErc721 {
			// Not a token
			name.IsErc20 = false
			name.IsErc721 = false
			name.Decimals = 0
			name.Symbol = ""
			if name.Tags == "50-Tokens:ERC20" || name.Tags == "50-Tokens:ERC721" {
				name.Tags = ""
			}
			modified = true
		}
	}

	if name.Tags == "" {
		name.Tags = "30-Contracts"
		modified = true
	}

	trimmedName := names.TrimSpaceLike(name.Name)
	if name.Name != trimmedName {
		name.Name = trimmedName
		modified = true
	}

	trimmedSymbol := names.TrimSpaceLike(name.Symbol)
	if name.Symbol != trimmedSymbol {
		name.Symbol = trimmedSymbol
		modified = true
	}

	return
}

func cleanToken(name *types.Name, token *types.Token) (modified bool) {
	if !name.IsErc20 && token.TokenType.IsErc20() {
		name.IsErc20 = true
		modified = true
	}

	airdrop := strings.Contains(name.Name, "airdrop")
	if name.Tags == "60-Airdrops" {
		name.Tags = ""
		modified = true
	}

	if token.TokenType.IsErc20() && (name.Tags == "" ||
		strings.Contains(name.Tags, "token") ||
		strings.Contains(name.Tags, "30-contracts") ||
		strings.Contains(name.Tags, "55-defi") ||
		airdrop) {
		name.Tags = "50-Tokens:ERC20"
		modified = true
	}

	if name.Source != "On chain" &&
		(name.Source == "" || name.Source == "TrueBlocks.io" || name.Source == "EtherScan.io") {
		name.Source = "On chain"
		modified = true
	}

	tokenName := token.Name

	// Merge any parenthesized text from the existing name with the token name
	if tokenName != "" {
		tokenName = mergeParenthesizedText(tokenName, name.Name)
	}

	var strModified bool
	if tokenName != "" {
		tokenName, strModified = removeDoubleSpaces(tokenName)
		if strModified && name.Name != tokenName {
			name.Name = tokenName
			modified = true
		}
	}

	// If token name contains 3x `-`, it's Kickback Event, so we need to ignore
	// token.Name, e.g.: 0x2ac0ac19f8680d5e9fdebad515f596265134f018. Comment from C++ code:
	// some sort of hacky renaming for Kickback
	if tokenName != "" && strings.Count(tokenName, "-") < 4 {
		tokenName = names.TrimSpaceLike(tokenName)
		if name.Name != tokenName {
			name.Name = tokenName
			modified = true
		}
	}

	if token.Symbol != "" {
		tokenSymbol := names.TrimSpaceLike(token.Symbol)

		if name.Symbol != tokenSymbol {
			name.Symbol = tokenSymbol
			modified = true
		}

		tokenSymbol, strModified = removeDoubleSpaces(token.Symbol)
		if strModified && name.Symbol != tokenSymbol {
			name.Symbol = tokenSymbol
			modified = true
		}
	}

	// A decimals() that answers, even with 0, is written; one that doesn't answer leaves the row
	// as it was (#4254). A nonzero count can only have come from an answer.
	if token.HasDecimals || token.Decimals > 0 {
		was := names.WrittenDecimals(name)
		name.Decimals = token.Decimals
		name.DecimalsSet = true
		if names.WrittenDecimals(name) != was {
			modified = true
		}
	}

	if token.TokenType.IsErc721() && !name.IsErc721 {
		name.IsErc721 = true
		modified = true
	}

	if !token.TokenType.IsErc721() && name.IsErc721 {
		name.IsErc721 = false
		modified = true
	}

	if token.TokenType.IsErc721() && name.IsErc721 && name.Tags == "" {
		name.Tags = "50-Tokens:ERC721"
		modified = true
	}

	return
}

// cleanNonContract files an address with no code as a personal account. A row already marked as a
// contract was a contract whose code is gone (self-destructed), not a person: it keeps its tag,
// which says what it was, and its notes say self-destructed (#4179, #4178).
func cleanNonContract(name *types.Name) (modified bool) {
	if name.IsContract {
		if noted := addNote(name.Notes, noteSelfDestructed); noted != name.Notes {
			name.Notes = noted
			return true
		}
		return false
	}

	if name.Tags == "30-Contracts:Humanity DAO" {
		name.Tags = "90-Individuals:Humanity DAO"
		modified = true
	}

	tagsEmpty := len(name.Tags) == 0
	tagContract := strings.Contains(name.Tags, "Contracts")
	tagToken := strings.Contains(name.Tags, "Tokens")

	if (tagsEmpty || tagContract || tagToken) && name.Tags != "90-Individuals:Other" {
		name.Tags = "90-Individuals:Other"
		modified = true
	}
	return
}

// Finish clean
//
// Prequisite:
//		latestBlock = testMode ? 10800000 : getLatestBlock_client()
//
// Source:
//		if contains (ignore case) 'etherscan' then the entire string becomes Etherscan.io
//		if contains (ignore case) 'trueblocks' then the entire string becomes TrueBlocks.io
//		change any white space to spaces, change double spaces to single spaces
//
// IsPrefund:
//		is the address a prefund for this chain?
//
// IsContract:
//		'isContract' (is the address a contract at the current block?)
//		'isAirdrop' (does the account's name contain the word "airdrop"

// static const string_q erc721QueryBytes = "0x" + padRight(substitute(_INTERFACE_ID_ERC721, "0x", ""), 64, '0');
// inline bool isErc721(const address_t& addr, const CAbi& abi_spec, blknum_t latest) {
//     string_q val = get TokenState(addr, "supportsInterface", abi_spec, latest, erc721QueryBytes);
//     return val == "T" || val == "true";
// }

//     bool isAirdrop = containsI(ac count.name, "airdrop");
//     if (ac count.tags == "60-Airdrops")
//         ac count.tags = "";

//     if (!isContract) {
//         bool isEmpty = ac count.tags.empty();
//         bool isContract = contains(ac count.tags, "Contracts");
//         bool isToken = contains(ac count.tags, "Tokens");
//         ac count.tags = !isEmpty && !isContract && !isToken ? ac count.tags : "90-Individuals:Other";

//     } else {
//         // This is a contract...
//         ac count.isContract = true;

//         string_q name = getToken State(ac count.address, "name", opts->abi_spec, latestBlock);
//         string_q symbol = getToken State(ac count.address, "symbol", opts->abi_spec, latestBlock);
//         uint64_t decimals = str_2_Uint(getToken State(ac count.address, "decimals", opts->abi_spec, latestBlock));
//         if (!name.empty() || !symbol.empty() || decimals > 0) {
//             ac count.isErc20 = true;
//             ac count.source =
//                 (ac count.source.empty() || ac count.source == "TrueBlocks.io" || ac count.source == "EtherScan.io")
//                     ? "On chain"
//                     : ac count.source;
//             // Use the values from on-chain if we can...
//             ac count.name = (!name.empty() ? name : ac count.name);
//             ac count.symbol = (!symbol.empty() ? symbol : ac count.symbol);
//             ac count.decimals = decimals ? decimals : (ac count.decimals ? ac count.decimals : 18);
//             ac count.isErc721 = isErc721(ac count.address, opts->abi_spec, latestBlock);
//             if (ac count.isErc721) {
//                 ac count.tags = "50-Tokens:ERC721";

//             } else {
//                 // This is an ERC20, so if we've not tagged it specifically, make it thus
//                 if (ac count.tags.empty() || containsI(ac count.tags, "token") ||
//                     containsI(ac count.tags, "30-contracts") || containsI(ac count.tags, "55-defi") || isAirdrop) {
//                     ac count.tags = "50-Tokens:ERC20";
//                 }
//             }

//         } else {
//             ac count.isErc20 = false;
//             ac count.isErc721 = false;
//         }
//         if (ac count.tags.empty())
//             ac count.tags = "30-Contracts";
//     }

//     if (isAirdrop && !containsI(ac count.name, "Airdrop")) {
//         replaceAll(ac count.name, " airdrop", "");
//         replaceAll(ac count.name, " Airdrop", "");
//         ac count.name = ac count.name + " Airdrop";
//     }

//     // Clean up name and symbol
//     ac count.name = trim(substitute(ac count.name, "  ", " "));
//     ac count.symbol = trim(substitute(ac count.symbol, "  ", " "));

//     return !ac count.name.empty();
// }

// 1) There are five files:
//		binary database
//		names.tab in $configPath
//		names_custom.tab in $configPath
//		the original source for names.tab (../src/other/install/names/)
//		the original source for custom_names.tab (in my case ~/Desktop, but generally ../src/other/install/names/)
//
// 2) Clean changes the binary database and updates the files in $configPath
// 3) If [settings]source=<path> and/or [settings]custom=<path> is set in $configPath/ethNames.toml, then
//      re-write these files too.
// 4) We can probably use Update quite easily
// 5) Clean - high level:
// 		Config paths should handle ~ and $HOME
// 		If the source doesn't exist (misconfig?), do nothing
// 		We edit the source and copy it to the destination, then the next time it runs it updates the binary
// 		Message the user that we are updateing source into dest
// 		Read entire source file
// 			for each name
// 				cleanName (use the same function we would use regularly)
// 				report progress on each clean of each name
// 		sort resulting array by address
// 		remove dups if there are any
// 		output the header
// 		output the array of data
//
// Open issues:
//
// 1) Should names span chains?
// 2) How does ENS interplay?
// 3) Can we extend to query ENS for registered names for the given address?
//

// establishFolder(cacheFolder_names);
// if ((contains(item.tags, "Kickback") || contains(item.tags, "Humanity")))  // don't expose people during testing
// Last name in wins in case the name is customized and overlays an existing name -- update if
//      - the new name is not empty
//      - the new name is different or if the new name is a Prefund
//      - only update the name
