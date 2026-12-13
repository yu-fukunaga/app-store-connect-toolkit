package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/onepassword"
)

// apiKeyItem looks like the item the README describes.
var apiKeyItem = onepassword.Item{
	ID:      "item123",
	VaultID: "vault456",
	Fields: []onepassword.Field{
		{Label: "notesPlain"},
		{Label: "Key ID", Value: " KEY123 "},
		{Label: "Issuer ID", Value: "issuer-uuid"},
	},
	Files: []onepassword.File{{Name: "AuthKey.P8"}},
}

// fakeOp records calls and serves apiKeyItem.
type fakeOp struct {
	calls    []string
	failRead bool
}

func (f *fakeOp) GetItem(_ context.Context, item string) (onepassword.Item, error) {
	f.calls = append(f.calls, "get "+item)
	return apiKeyItem, nil
}

func (f *fakeOp) Read(_ context.Context, ref string) ([]byte, error) {
	f.calls = append(f.calls, "read "+ref)
	if f.failRead {
		return nil, errors.New("op read: no such file")
	}
	return []byte("PEM"), nil
}

func TestKeyItemReadsInfoOnceAndKeyEachTime(t *testing.T) {
	op := &fakeOp{}
	k := &keyItem{op: op, itemID: "item123"}

	for range 2 {
		creds, err := k.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if creds.KeyID != "KEY123" || creds.IssuerID != "issuer-uuid" || string(creds.PrivateKey) != "PEM" {
			t.Fatalf("creds = %+v", creds)
		}
	}
	want := "get item123\nread op://vault456/item123/AuthKey.P8\nread op://vault456/item123/AuthKey.P8"
	if got := strings.Join(op.calls, "\n"); got != want {
		t.Fatalf("op calls:\n%s\nwant:\n%s", got, want)
	}
}

func TestKeyItemLooksAgainAfterFailedRead(t *testing.T) {
	op := &fakeOp{failRead: true}
	k := &keyItem{op: op, itemID: "item123"}
	ctx := context.Background()

	if _, err := k.Load(ctx); err == nil {
		t.Fatal("want the read error")
	}
	op.failRead = false
	if _, err := k.Load(ctx); err != nil {
		t.Fatal(err)
	}
	gets := 0
	for _, c := range op.calls {
		if strings.HasPrefix(c, "get ") {
			gets++
		}
	}
	if gets != 2 {
		t.Fatalf("item was read %d times, want 2 (again after the failure)", gets)
	}
}

func TestKeyItemInfoFromReportsWhatIsMissing(t *testing.T) {
	_, err := keyItemInfoFrom(onepassword.Item{VaultID: "v", Files: []onepassword.File{{Name: "a.p8"}}})
	if err == nil || !strings.Contains(err.Error(), `"Key ID"`) || !strings.Contains(err.Error(), `"Issuer ID"`) {
		t.Fatalf("err = %v", err)
	}

	two := apiKeyItem
	two.Files = []onepassword.File{{Name: "a.p8"}, {Name: "b.p8"}}
	if _, err := keyItemInfoFrom(two); err == nil || !strings.Contains(err.Error(), "found 2") {
		t.Fatalf("err = %v", err)
	}
}

func TestMCPConfig(t *testing.T) {
	for _, empty := range []string{"", "  "} {
		cfg := mcpConfig("test", empty)
		if cfg.ASC != nil || cfg.ASCUnavailable == nil || !strings.Contains(cfg.ASCUnavailable.Error(), envOpItemID) {
			t.Fatalf("without the setting (%q): %+v", empty, cfg)
		}
	}

	cfg := mcpConfig("test", "item123")
	if cfg.ASC == nil || cfg.ASCUnavailable != nil {
		t.Fatalf("with the setting: %+v", cfg)
	}
}

func TestKeyItemForgetReadsItemAgain(t *testing.T) {
	op := &fakeOp{}
	k := &keyItem{op: op, itemID: "item123"}
	ctx := context.Background()

	if _, err := k.Load(ctx); err != nil {
		t.Fatal(err)
	}
	k.Forget() // what TokenSource.Invalidate does after a 401
	if _, err := k.Load(ctx); err != nil {
		t.Fatal(err)
	}
	gets := 0
	for _, c := range op.calls {
		if strings.HasPrefix(c, "get ") {
			gets++
		}
	}
	if gets != 2 {
		t.Fatalf("item was read %d times, want 2 (again after Forget)", gets)
	}
}
