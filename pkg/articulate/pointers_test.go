package articulate

import (
	"strings"
	"testing"
)

// postData(address recipient, string topic, bytes32 data), called in transaction 0xa5c9c1a6…
// (tested as getTrans_core_dump_bug). The caller wrote a 46-character IPFS hash into the 32-byte
// data slot; the 14 characters that did not fit spilled into an extra word between the fixed part
// of the call and the string, and the string's offset points past it (0x80, not 0x60).
const postDataDef = `[{"type":"function","name":"postData","inputs":[{"name":"recipient","type":"address"},{"name":"topic","type":"string"},{"name":"data","type":"bytes32"}],"outputs":[]}]`

const postDataInput = "" +
	"000000000000000000000000d31f381ad54386895852f311fc3be2008c88cb27" +
	"0000000000000000000000000000000000000000000000000000000000000080" +
	"516d51344e3338384c736e77384e486e4a72526f59327561676d5071736d3353" +
	"3641436955616645364b6b32506f000000000000000000000000000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000040" +
	"546869732069732074686520737472696e67207468617420726570726573656e" +
	"7473207468652074797065206f662064617461206265696e6720706f73746564"

func Test_FitByPointers_ExtraWordInTheMiddle(t *testing.T) {
	c := chooseFunction(defsFrom(t, postDataDef), postDataInput, "")
	if c.def == nil {
		t.Fatal("every argument reads back from where the data says it is; it should fit")
	}
	if got := string(c.extra[:14]); got != "6ACiUafE6Kk2Po" || len(c.extra) != 32 {
		t.Errorf("want the spilled word as extra bytes, got %q (%d bytes)", c.extra, len(c.extra))
	}

	art := c.def.Clone()
	if err := articulateFunction(art, withoutExtra(postDataInput, c.extra), "", c.inputs, nil); err != nil {
		t.Fatal(err)
	}
	if art.Inputs[1].Value != "This is the string that represents the type of data being posted" {
		t.Errorf("topic: got %v", art.Inputs[1].Value)
	}
	if art.Inputs[2].Value != "QmQ4N388Lsnw8NHnJrRoY2uagmPqsm3S" {
		t.Errorf("data: got %v", art.Inputs[2].Value)
	}
}

func Test_FitByPointers_PointerThatLeadsNowhere(t *testing.T) {
	// multiTransfer(address[],uint256[]) from transaction 6409270.108 (getTrans_old_hang_bug): its
	// first word, read as an offset, is a 78-digit number
	def := `[{"type":"function","name":"multiTransfer","inputs":[{"name":"destinations","type":"address[]"},{"name":"tokens","type":"uint256[]"}],"outputs":[{"name":"success","type":"bool"}]}]`
	input := "dd2f1e6e498202e86d8f5442af596580a4f03c2c5088d623ba0fcf0131e0897a" +
		"91734a4d83596aa0000000000000000000000000000000000000000000000000" +
		"000000000bebc2000000000000000000000000000000000000000000000000000" +
		"000000011e1a300"
	if c := chooseFunction(defsFrom(t, def), input, ""); c.def != nil {
		t.Errorf("a pointer that leads outside the data cannot fit, got %v", c.def.Name)
	}
}

func Test_FitByPointers_WrongDefinitionStillFails(t *testing.T) {
	// the same bytes read as (address, bytes32, string): the string's offset would be the IPFS
	// hash, far outside the data
	wrong := `[{"type":"function","name":"postData","inputs":[{"name":"a","type":"address"},{"name":"b","type":"bytes32"},{"name":"c","type":"string"}],"outputs":[]}]`
	if c := chooseFunction(defsFrom(t, wrong), postDataInput, ""); c.def != nil {
		t.Errorf("a definition whose pointers lead nowhere must not fit")
	}
	// and an address with junk in its upper bytes
	addr := `[{"type":"function","name":"f","inputs":[{"name":"a","type":"address"},{"name":"s","type":"string"}],"outputs":[]}]`
	junk := strings.Repeat("f", 24) + strings.Repeat("1", 40) + strings.Repeat("0", 62) + "40" + strings.Repeat("0", 64)
	if c := chooseFunction(defsFrom(t, addr), junk, ""); c.def != nil {
		t.Errorf("an address with junk in its upper bytes must not fit")
	}
}
