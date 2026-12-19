package types

import "testing"

// Every printer of a decoded record shows source when it is set, and leaves it out otherwise
func Test_Source_PrintedOnEveryDecodedRecord(t *testing.T) {
	extra := map[string]any{"articulate": true}
	marked := func(src string) *Function {
		f := &Function{Name: "transfer"}
		f.SetSource(src)
		return f
	}
	sourceOf := func(m any) any {
		if mm, ok := m.(map[string]any); ok {
			return mm["source"]
		}
		return nil
	}

	for _, src := range []string{"proxy", ""} {
		log := Log{ArticulatedLog: marked(src)}
		tx := Transaction{ArticulatedTx: marked(src), Receipt: &Receipt{Logs: []Log{log}}}
		trace := Trace{ArticulatedTrace: marked(src), Action: &TraceAction{}, Result: &TraceResult{}}

		txModel := tx.Model("mainnet", "json", false, extra).Data
		nested := txModel["receipt"].(map[string]any)["logs"].([]map[string]any)[0]["articulatedLog"]
		got := map[string]any{
			"transaction":        sourceOf(txModel["articulatedTx"]),
			"log in transaction": sourceOf(nested),
			"log":                sourceOf(log.Model("mainnet", "json", false, extra).Data["articulatedLog"]),
			"trace":              sourceOf(trace.Model("mainnet", "json", false, extra).Data["articulatedTrace"]),
		}
		for where, value := range got {
			if src == "" && value != nil {
				t.Errorf("%s: no source set, but %v printed", where, value)
			}
			if src != "" && value != src {
				t.Errorf("%s: want source %q, got %v", where, src, value)
			}
		}
	}
}
