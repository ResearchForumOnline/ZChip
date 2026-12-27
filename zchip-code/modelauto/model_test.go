package modelauto

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"zchip-code/gguf"
)

func TestAutomationExitContract(t *testing.T) {
	for _, tc := range []struct {
		status string
		code   int
	}{{"protected", 0}, {"healthy", 0}, {"repaired", 3}, {"unrecoverable", 1}, {"recoverable", 1}} {
		var out, diag bytes.Buffer
		r := gguf.Report{Status: tc.status, DamagedBlocks: 2, Output: "a new copy.gguf"}
		result := finish(r, nil, &out, &diag, true)
		var received gguf.Report
		if result.Code != tc.code || json.Unmarshal(out.Bytes(), &received) != nil || received.Status != r.Status || received.Output != r.Output {
			t.Fatalf("%s %v %s", tc.status, result, out.String())
		}
		if tc.status == "repaired" && !strings.Contains(result.Message, r.Output) {
			t.Error("missing copy location")
		}
		out.Reset()
		if human := finish(r, nil, &out, &diag, false); human.Code != tc.code || human.Message != result.Message {
			t.Error("inconsistent message")
		}
	}
}
func TestAutomationInvalid(t *testing.T) {
	var buf bytes.Buffer
	for _, args := range [][]string{nil, {"a", "b"}, {""}} {
		if Run(context.Background(), args, &buf, &buf, true).Code != 2 {
			t.Error(args)
		}
	}
	if Run(context.Background(), []string{"absent.gguf"}, &buf, &buf, false).Code != 1 {
		t.Error("accepted unsupported file")
	}
	if !strings.Contains(finish(gguf.Report{}, context.Canceled, &buf, &buf, false).Message, "stopped") {
		t.Error("missing cancellation")
	}
}
