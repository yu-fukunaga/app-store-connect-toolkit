package main

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/ascapi"
	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/mcpserver"
	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/onepassword"
)

// envOpItemID names the 1Password item that holds the API key. It is an ID,
// not a secret.
const envOpItemID = "ASC_OP_ITEM_ID"

// Labels of the item's text fields, matched ignoring case and spaces.
const (
	labelKeyID    = "Key ID"
	labelIssuerID = "Issuer ID"
)

// opClient is the part of onepassword.CLI that keyItem uses.
type opClient interface {
	GetItem(ctx context.Context, item string) (onepassword.Item, error)
	Read(ctx context.Context, reference string) ([]byte, error)
}

// keyItemInfo is the non-secret part of the item, kept between signings.
type keyItemInfo struct {
	vaultID  string
	keyID    string
	issuerID string
	fileName string
}

// keyItem turns one 1Password item into ascapi.Credentials: the "Key ID" and
// "Issuer ID" fields and the item's only .p8 attachment. The non-secret part
// is read once; the key is read every time a token is signed.
type keyItem struct {
	op     opClient
	itemID string

	mu   sync.Mutex
	info *keyItemInfo
}

// Load is an ascapi.CredentialsLoader.
func (k *keyItem) Load(ctx context.Context) (ascapi.Credentials, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.info == nil {
		item, err := k.op.GetItem(ctx, k.itemID)
		if err != nil {
			return ascapi.Credentials{}, err
		}
		info, err := keyItemInfoFrom(item)
		if err != nil {
			return ascapi.Credentials{}, fmt.Errorf("1Password item %s: %w", k.itemID, err)
		}
		k.info = info
	}

	key, err := k.op.Read(ctx, onepassword.Reference(k.info.vaultID, k.itemID, k.info.fileName))
	if err != nil {
		k.info = nil // the item may have changed (file renamed, moved); look again next time
		return ascapi.Credentials{}, err
	}
	return ascapi.Credentials{KeyID: k.info.keyID, IssuerID: k.info.issuerID, PrivateKey: key}, nil
}

// Forget drops the cached key ID, issuer ID, vault and file name, so the next
// Load reads the item again. TokenSource calls it when Apple rejects a token,
// for example after the key was rotated in 1Password.
func (k *keyItem) Forget() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.info = nil
}

func keyItemInfoFrom(item onepassword.Item) (*keyItemInfo, error) {
	keyID, _ := item.Field(labelKeyID)
	issuerID, _ := item.Field(labelIssuerID)
	info := &keyItemInfo{
		vaultID:  item.VaultID,
		keyID:    strings.TrimSpace(keyID),
		issuerID: strings.TrimSpace(issuerID),
	}

	var missing []string
	if info.vaultID == "" {
		missing = append(missing, "vault id")
	}
	if info.keyID == "" {
		missing = append(missing, fmt.Sprintf("a %q field", labelKeyID))
	}
	if info.issuerID == "" {
		missing = append(missing, fmt.Sprintf("a %q field", labelIssuerID))
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}

	var p8 []string
	for _, f := range item.Files {
		if strings.HasSuffix(strings.ToLower(f.Name), ".p8") {
			p8 = append(p8, f.Name)
		}
	}
	if len(p8) != 1 {
		return nil, fmt.Errorf("want exactly one .p8 attachment, found %d", len(p8))
	}
	info.fileName = p8[0]
	return info, nil
}

// mcpConfig wires the MCP server: the API client gets its credentials from
// the 1Password item with itemID (the value of ASC_OP_ITEM_ID). Nothing is
// read from 1Password until a tool needs a token.
func mcpConfig(version, itemID string) mcpserver.Config {
	cfg := mcpserver.Config{Version: version}
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		cfg.ASCUnavailable = fmt.Errorf("set %s to the ID of the 1Password item with the API key", envOpItemID)
		return cfg
	}
	item := &keyItem{op: onepassword.New(), itemID: itemID}
	cfg.ASC = ascapi.New(ascapi.NewTokenSource(item.Load, item.Forget))
	return cfg
}
