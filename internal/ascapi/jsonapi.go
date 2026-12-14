package ascapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
)

// Page sizes for list calls. The API returns at most 200 items per request.
const (
	DefaultLimit = 20
	MaxLimit     = 200
)

// Page is one page of a list.
type Page[T any] struct {
	Items []T
	// More is true when the API has more items than were returned.
	More bool
}

// The App Store Connect API speaks JSON:API: every response has data
// (one resource or a list), optional included resources and links.next.
type listDocument[A any] struct {
	Data     []resource[A] `json:"data"`
	Included []rawResource `json:"included"`
	Links    struct {
		Next string `json:"next"`
	} `json:"links"`
}

type singleDocument[A any] struct {
	Data resource[A] `json:"data"`
}

type resource[A any] struct {
	ID            string                  `json:"id"`
	Attributes    A                       `json:"attributes"`
	Relationships map[string]relationship `json:"relationships"`
}

// relationship keeps data raw: it is an object for to-one, a list for
// to-many, and missing unless the relationship was included.
type relationship struct {
	Data json.RawMessage `json:"data"`
}

type ref struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type rawResource struct {
	Type       string          `json:"type"`
	ID         string          `json:"id"`
	Attributes json.RawMessage `json:"attributes"`
}

// related returns the to-one relationship name, or the zero ref if the
// response did not carry it.
func (r resource[A]) related(name string) ref {
	rel, ok := r.Relationships[name]
	if !ok || len(rel.Data) == 0 {
		return ref{}
	}
	var x ref
	if err := json.Unmarshal(rel.Data, &x); err != nil {
		return ref{}
	}
	return x
}

// relatedMany returns the to-many relationship name, or nil if the
// response did not carry it.
func (r resource[A]) relatedMany(name string) []ref {
	rel, ok := r.Relationships[name]
	if !ok || len(rel.Data) == 0 {
		return nil
	}
	var xs []ref
	if err := json.Unmarshal(rel.Data, &xs); err != nil {
		return nil
	}
	return xs
}

// includedIndex maps included resources by type and ID.
type includedIndex map[ref]json.RawMessage

func indexIncluded(inc []rawResource) includedIndex {
	idx := make(includedIndex, len(inc))
	for _, r := range inc {
		idx[ref{Type: r.Type, ID: r.ID}] = r.Attributes
	}
	return idx
}

// attrsOf decodes the attributes of the included resource r into T, or
// returns the zero T when r was not included.
func attrsOf[T any](idx includedIndex, r ref) T {
	var out T
	if raw, found := idx[r]; found && r.ID != "" {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// getList fetches one page of a list endpoint.
func getList[A any](ctx context.Context, c *Client, path string, query url.Values) (listDocument[A], error) {
	var doc listDocument[A]
	err := c.Get(ctx, path, query, &doc)
	return doc, err
}

// limitParam checks a page size and returns it as a query value; 0 means
// DefaultLimit.
func limitParam(limit int) (string, error) {
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > MaxLimit {
		return "", fmt.Errorf("limit must be between 1 and %d, got %d", MaxLimit, limit)
	}
	return strconv.Itoa(limit), nil
}

// App Store Connect IDs are digits (apps, builds) or UUIDs (Xcode Cloud).
var idPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// checkID rejects anything that is not an ID before it goes into a URL path.
func checkID(what, id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid %s %q: expected letters, digits and dashes", what, id)
	}
	return nil
}
