## chifra abis

The `chifra abis` tool retrieves one or more ABI files for the given address(es). It searches
for ABIs, sequentially, in the following locations:

- the current working folder,
- the TrueBlocks local cache,
- Sourcify,
- Etherscan, if you have an Etherscan API key.

Sourcify needs no API key. An Etherscan key is optional, but it may find more contracts, since some
are verified on one service and not the other. If neither has the ABI on the chain you are using,
both are asked about the same address on mainnet.

When no source has a contract's ABI, chifra saves a "no ABI" note in its place, so it does not ask
again. The note names the sources that said no, and only a source not named is ever asked:

- notes saved by older versions of chifra, when Etherscan was the only source, are asked of Sourcify
  once;
- if you add an Etherscan key later, Etherscan is asked once about every note that does not name it.

`chifra abis --decache` with no addresses removes every "no ABI" note on the chain; with addresses,
it removes the saved ABI (or note) for each one. `--clean` does the same. Both ask "are you sure?"
before removing anything, so a script that runs them must answer the question. The API does not ask.

While this tool may be used from the command line, its primary purpose is in support of
the `--articulate` option for tools such as `chifra export` and `chifra logs`.

If possible, the tool will follow proxied addresses searching for the ABI, but that does not
always work. In that case, you may use the `--proxy_for` option.

The `--known` option prints a list of semi-standard function signatures such as the ERC20 standard,
ERC 721 standard, various functions from OpenZeppelin, various Uniswap functions, etc. As an
optimization, the `known` signatures are searched first during articulation.

The `--encode` option generates a 32-byte encoding for a given canonical function or event signature. For
functions, you may manually extract the first four bytes of the hash.

The `--find` option is experimental. Please see the notes below for more information.

```[plaintext]
Purpose:
  Fetches the ABI for a smart contract.

Usage:
  chifra abis [flags] <address> [address...]

Arguments:
  addrs - a list of one or more smart contracts whose ABIs to display (required)

Flags:
  -k, --known              load common 'known' ABIs from cache
  -r, --proxy_for string   redirects the query to this implementation
  -l, --list               a list of downloaded abi files
  -d, --details            show the functions and events instead of summaries for all abi files
  -U, --count              show the number of abis downloaded
  -f, --find strings       search for function or event declarations given a four- or 32-byte code(s)
  -n, --hint strings       for the --find option only, provide hints to speed up the search
  -e, --encode string      generate the 32-byte encoding for a given canonical function or event signature
      --clean              an alias for the --decache option
  -o, --cache              force the results of the query into the cache
  -D, --decache            removes related items from the cache
  -x, --fmt string         export format, one of [none|json*|txt|csv]
  -v, --verbose            enable verbose output
  -h, --help               display this help screen

Notes:
  - Search for either four byte signatures or event signatures with the --find option.
```

Data models produced by this tool:

- [abi](/data-model/other/#abi)
- [function](/data-model/other/#function)
- [parameter](/data-model/other/#parameter)

### further information

Without the --verbose option, the result is a compacted form of the ABI. Add --verbose for full details.

**What chifra tells Sourcify and Etherscan.** Each request names the client as
`chifra/<version> (+https://trueblocks.io)`, as Sourcify's fair-use rules ask, so these services
can tell that a request came from chifra and which version.

**Pacing and limits.** chifra sends at most 5 requests a second to Etherscan and 10 a second to
Sourcify. When a service says it is being asked too fast, chifra slows down and tries again, up to
four times. Any single request that takes longer than 20 seconds is treated as a failure.

The `chifra abis --find` option scans the cross product of two sets. The first set contains more than 100,000 function and event
names. The second set contains approximately 700 function signatures. The cross product of these two sets creates 70,000,000
combinations of name(signature) each of which is hashed to create either a four-byte or a 32-byte hash. Very infrequently,
the tool will find matches for an otherwise unknown signatures.

### Other Options

All tools accept the following additional flags, although in some cases, they have no meaning.

```[plaintext]
  -v, --version         display the current version of the tool
      --output string   write the results to file 'fn' and return the filename
      --append          for --output command only append to instead of replace contents of file
      --file string     specify multiple sets of command line options in a file
```

**Note:** For the `--file string` option, you may place a series of valid command lines in a file using any
valid flags. In some cases, this may significantly improve performance. A semi-colon at the start
of any line makes it a comment.

**Note:** If you use `--output --append` option and at the same time the `--file` option, you may not switch
export formats in the command file. For example, a command file with two different commands, one with `--fmt csv`
and the other with `--fmt json` will produce both invalid CSV and invalid JSON.

*Copyright (c) 2024, TrueBlocks, LLC. All rights reserved. Generated with goMaker.*
