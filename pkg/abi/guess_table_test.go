package abi

import (
	"testing"
)

const guessText = `# a comment
function	0xa9059cbb	transfer(address,uint256)	10
function	0x2bb1ae7c	send(bytes)	5
function	0x12345678	first(uint256)	3
function	0x12345678	second(address)	3
function	0x0000beef	pay((address,uint256)[],bool)	1
event	0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef	Transfer(address,address,uint256)	7
not a line
`

func guessTable(t *testing.T) *GuessTable {
	t.Helper()
	data, err := BuildGuessTable([]byte(guessText))
	if err != nil {
		t.Fatal(err)
	}
	table, err := OpenGuessTable(data)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func Test_GuessTable_FunctionsByShape(t *testing.T) {
	table := guessTable(t)
	if got := table.Functions("0xa9059cbb", 64, false); len(got) != 1 || got[0].Name != "transfer" || len(got[0].Inputs) != 2 {
		t.Errorf("transfer with 64 bytes: want one guess with two inputs, got %v", got)
	}
	if got := table.Functions("0xa9059cbb", 96, false); len(got) != 0 {
		t.Errorf("transfer with 96 bytes cannot fit, got %d guesses", len(got))
	}
	if got := table.Functions("0x2bb1ae7c", 32, false); len(got) != 0 {
		t.Errorf("send(bytes) needs at least 64 bytes, got %d guesses with 32", len(got))
	}
	if got := table.Functions("0x2bb1ae7c", 128, false); len(got) != 1 {
		t.Errorf("send(bytes) with 128 bytes: want one guess, got %d", len(got))
	}
	if got := table.Functions("0x12345678", 32, false); len(got) != 2 {
		t.Errorf("two signatures share the code and both fit the shape; want 2, got %d", len(got))
	}
	if got := table.Functions("0x0000beef", 128, false); len(got) != 1 || got[0].Inputs[0].ParameterType != "tuple[]" || len(got[0].Inputs[0].Components) != 2 {
		t.Errorf("a tuple-array input should parse, got %v", got)
	}
	if got := table.Functions("0xffffffff", 0, false); len(got) != 0 {
		t.Errorf("an unknown code has no guesses, got %d", len(got))
	}
}

func Test_GuessTable_EventArrangements(t *testing.T) {
	table := guessTable(t)
	topic := "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	// two indexed topics and one data slot: any two of the three inputs could be indexed
	if got := table.Events(topic, 2, 32, false); len(got) != 3 {
		t.Errorf("want 3 arrangements, got %d", len(got))
	}
	// three indexed and no data: one arrangement
	if got := table.Events(topic, 3, 0, false); len(got) != 1 {
		t.Errorf("want 1 arrangement, got %d", len(got))
	}
	// one indexed and one data slot cannot hold the other two inputs
	if got := table.Events(topic, 1, 32, false); len(got) != 0 {
		t.Errorf("want none, got %d", len(got))
	}
}

func Test_GuessTable_RejectsOtherVersions(t *testing.T) {
	data, _ := BuildGuessTable([]byte(guessText))
	data[4] ^= 0xff // the file version
	if _, err := OpenGuessTable(data); err == nil {
		t.Error("a table from another version should be rebuilt, not read")
	}
}
