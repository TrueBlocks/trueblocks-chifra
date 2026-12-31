package query

import (
	"errors"
	"testing"
)

// TestMatchReplies feeds matchReplies made-up batch replies, since a real node can't be made to
// reorder, drop or fail one call of a batch on demand (#4240).
func TestMatchReplies(t *testing.T) {
	keys := []string{"a", "b", "c"}
	ids := []int{7, 8, 9}

	t.Run("in order", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","id":7,"result":"0x1"},{"jsonrpc":"2.0","id":8,"result":"0x2"},{"jsonrpc":"2.0","id":9,"result":"0x3"}]`
		got, err := matchReplies[string](keys, ids, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"a": "0x1", "b": "0x2", "c": "0x3"}
		for k, v := range want {
			if got[k].Err != nil || got[k].Result == nil || *got[k].Result != v {
				t.Errorf("%s: want %s, got %+v", k, v, got[k])
			}
		}
	})

	t.Run("out of order", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","id":9,"result":"0x3"},{"jsonrpc":"2.0","id":7,"result":"0x1"},{"jsonrpc":"2.0","id":8,"result":"0x2"}]`
		got, err := matchReplies[string](keys, ids, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"a": "0x1", "b": "0x2", "c": "0x3"}
		for k, v := range want {
			if got[k].Err != nil || got[k].Result == nil || *got[k].Result != v {
				t.Errorf("%s: want %s, got %+v", k, v, got[k])
			}
		}
	})

	t.Run("one reply is an error", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","id":7,"result":"0x1"},{"jsonrpc":"2.0","id":8,"error":{"code":3,"message":"execution reverted","data":"0x"}},{"jsonrpc":"2.0","id":9,"error":{"code":-32000,"message":"missing trie node"}}]`
		got, err := matchReplies[string](keys, ids, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if got["a"].Err != nil || *got["a"].Result != "0x1" {
			t.Errorf("a: want 0x1, got %+v", got["a"])
		}
		if got["b"].Result != nil || !IsContractFailure(got["b"].Err) {
			t.Errorf("b: want a revert, got %+v", got["b"])
		}
		if got["c"].Result != nil || got["c"].Err == nil || IsContractFailure(got["c"].Err) {
			t.Errorf("c: want a node error that is not a revert, got %+v", got["c"])
		}
		if got["c"].Err.Error() != "-32000: missing trie node" {
			t.Errorf("c: wrong message %q", got["c"].Err.Error())
		}
	})

	t.Run("a reply is missing", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","id":7,"result":"0x1"},{"jsonrpc":"2.0","id":9,"result":"0x3"}]`
		got, err := matchReplies[string](keys, ids, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if got["b"].Result != nil || !errors.Is(got["b"].Err, ErrNoReply) {
			t.Errorf("b: want ErrNoReply, got %+v", got["b"])
		}
		if *got["a"].Result != "0x1" || *got["c"].Result != "0x3" {
			t.Errorf("a, c: wrong results %+v %+v", got["a"], got["c"])
		}
	})

	t.Run("string ids", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","id":"8","result":"0x2"},{"jsonrpc":"2.0","id":"7","result":"0x1"},{"jsonrpc":"2.0","id":"9","result":"0x3"}]`
		got, err := matchReplies[string](keys, ids, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if *got["a"].Result != "0x1" || *got["b"].Result != "0x2" || *got["c"].Result != "0x3" {
			t.Errorf("wrong results %+v %+v %+v", got["a"], got["b"], got["c"])
		}
	})

	t.Run("whole batch refused", func(t *testing.T) {
		body := `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"batch too large"}}`
		got, err := matchReplies[string](keys, ids, []byte(body))
		if got != nil || err == nil || err.Error() != "-32600: batch too large" {
			t.Errorf("want the batch error, got %v %v", got, err)
		}
	})

	t.Run("not json", func(t *testing.T) {
		got, err := matchReplies[string](keys, ids, []byte("<html>bad gateway</html>"))
		if got != nil || err == nil {
			t.Errorf("want an error, got %v %v", got, err)
		}
	})
}
