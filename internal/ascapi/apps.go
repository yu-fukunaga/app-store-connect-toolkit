package ascapi

import (
	"context"
	"net/url"
)

// App is an app in App Store Connect.
type App struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	BundleID string `json:"bundle_id"`
	SKU      string `json:"sku,omitempty"`
}

// ListApps returns the apps the key can see, sorted by name.
func (c *Client) ListApps(ctx context.Context, limit int) (Page[App], error) {
	n, err := limitParam(limit)
	if err != nil {
		return Page[App]{}, err
	}
	query := url.Values{
		"limit":        {n},
		"sort":         {"name"},
		"fields[apps]": {"name,bundleId,sku"},
	}
	doc, err := getList[struct {
		Name     string `json:"name"`
		BundleID string `json:"bundleId"`
		SKU      string `json:"sku"`
	}](ctx, c, "/v1/apps", query)
	if err != nil {
		return Page[App]{}, err
	}
	page := Page[App]{Items: make([]App, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		page.Items = append(page.Items, App{ID: r.ID, Name: r.Attributes.Name, BundleID: r.Attributes.BundleID, SKU: r.Attributes.SKU})
	}
	return page, nil
}
