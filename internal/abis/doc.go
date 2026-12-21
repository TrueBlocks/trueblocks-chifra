// Copyright 2016, 2024 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

// abisPkg implements the chifra abis command.
//
// The chifra abis tool retrieves one or more ABI files for the given address(es). It searches
// for ABIs, sequentially, in the following locations:
//
// - the current working folder,
// - the TrueBlocks local cache,
// - Sourcify,
// - Etherscan, if you have an Etherscan API key.
//
// Sourcify needs no API key. An Etherscan key is optional, but it may find more contracts, since some
// are verified on one service and not the other. If neither has the ABI on the chain you are using,
// both are asked about the same address on mainnet.
//
// When no source has a contract's ABI, chifra saves a "no ABI" note in its place, so it does not ask
// again. The note names the sources that said no, and only a source not named is ever asked:
//
//   - notes saved by older versions of chifra, when Etherscan was the only source, are asked of Sourcify
//     once;
//   - if you add an Etherscan key later, Etherscan is asked once about every note that does not name it.
//
// chifra abis --decache with no addresses removes every "no ABI" note on the chain; with addresses,
// it removes the saved ABI (or note) for each one. --clean does the same. Both ask "are you sure?"
// before removing anything, so a script that runs them must answer the question. The API does not ask.
//
// While this tool may be used from the command line, its primary purpose is in support of
// the --articulate option for tools such as chifra export and chifra logs.
//
// If possible, the tool will follow proxied addresses searching for the ABI, but that does not
// always work. In that case, you may use the --proxy_for option.
//
// The --known option prints a list of semi-standard function signatures such as the ERC20 standard,
// ERC 721 standard, various functions from OpenZeppelin, various Uniswap functions, etc. As an
// optimization, the known signatures are searched first during articulation.
//
// The --encode option generates a 32-byte encoding for a given canonical function or event signature. For
// functions, you may manually extract the first four bytes of the hash.
//
// The --find option is experimental. Please see the notes below for more information.
package abisPkg
