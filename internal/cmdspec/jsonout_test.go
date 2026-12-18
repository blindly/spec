package cmdspec

import (
	"bytes"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

func TestInboxJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	if _, err := st.Create("idea", "An idea", "# i\n\nNotes\n", nil); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := CmdInbox(nil, &buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res InboxJSON
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if len(res.Ideas) != 1 || res.Ideas[0].ID == "" {
		t.Fatalf("unexpected inbox json: %+v", res)
	}
}
