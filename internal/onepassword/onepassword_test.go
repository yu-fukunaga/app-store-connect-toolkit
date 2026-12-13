package onepassword

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const itemJSON = `{
  "id": "item123",
  "vault": {"id": "vault456", "name": "Private"},
  "fields": [
    {"id": "notesPlain", "label": "notesPlain", "value": ""},
    {"id": "k1", "label": "Key ID", "value": "KEY123"}
  ],
  "files": [{"id": "f1", "name": "AuthKey.p8", "size": 257}]
}`

func TestGetItem(t *testing.T) {
	var gotArgs []string
	c := &CLI{run: func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte(itemJSON), nil
	}}

	it, err := c.GetItem(context.Background(), "item123")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"item", "get", "item123", "--format", "json"}; !reflect.DeepEqual(gotArgs, want) {
		t.Fatalf("args = %v", gotArgs)
	}
	want := Item{
		ID:      "item123",
		VaultID: "vault456",
		Fields:  []Field{{Label: "notesPlain"}, {Label: "Key ID", Value: "KEY123"}},
		Files:   []File{{Name: "AuthKey.p8"}},
	}
	if !reflect.DeepEqual(it, want) {
		t.Fatalf("got %+v", it)
	}
}

func TestItemField(t *testing.T) {
	it := Item{Fields: []Field{{Label: " Key ID ", Value: "KEY123"}}}
	if v, ok := it.Field("key id"); !ok || v != "KEY123" {
		t.Fatalf("Field = %q, %v", v, ok)
	}
	if _, ok := it.Field("issuer id"); ok {
		t.Fatal("found a field that is not there")
	}
}

func TestRead(t *testing.T) {
	var gotArgs []string
	c := &CLI{run: func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("secret"), nil
	}}
	ref := Reference("v", "i", "f.p8")
	out, err := c.Read(context.Background(), ref)
	if err != nil || string(out) != "secret" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if strings.Join(gotArgs, " ") != "read --no-newline op://v/i/f.p8" {
		t.Fatalf("args = %v", gotArgs)
	}
}

func TestCallTimesOut(t *testing.T) {
	c := &CLI{
		timeout: 20 * time.Millisecond,
		// Like op waiting on a Touch ID prompt nobody answers.
		run: func(ctx context.Context, _ ...string) ([]byte, error) {
			<-ctx.Done()
			return nil, errors.New("signal: killed")
		},
	}
	_, err := c.Read(context.Background(), "op://v/i/f")
	if err == nil || !strings.Contains(err.Error(), "Touch ID") {
		t.Fatalf("err = %v", err)
	}
}

func TestZeroTimeoutMeansDefault(t *testing.T) {
	var deadline time.Time
	c := &CLI{run: func(ctx context.Context, _ ...string) ([]byte, error) {
		deadline, _ = ctx.Deadline()
		return nil, ctx.Err()
	}}
	if _, err := c.Read(context.Background(), "op://v/i/f"); err != nil {
		t.Fatalf("a zero timeout expired at once: %v", err)
	}
	if left := time.Until(deadline); left < DefaultTimeout-time.Second {
		t.Fatalf("deadline in %v, want about %v", left, DefaultTimeout)
	}
}
