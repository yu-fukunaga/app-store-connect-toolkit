package ascapi

import (
	"context"
	"fmt"
	"net/url"
)

// maxCrashLogBytes caps the crash log GetCrashLog returns.
const maxCrashLogBytes = 64 << 10

// BetaGroup is a TestFlight group.
type BetaGroup struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Internal          bool   `json:"internal"`
	PublicLinkEnabled bool   `json:"public_link_enabled"`
	PublicLink        string `json:"public_link,omitempty"`
	FeedbackEnabled   bool   `json:"feedback_enabled"`
	CreatedDate       string `json:"created_date,omitempty"`
}

// ListBetaGroups returns an app's TestFlight groups, sorted by name.
func (c *Client) ListBetaGroups(ctx context.Context, appID string, limit int) (Page[BetaGroup], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[BetaGroup]{}, err
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[BetaGroup]{}, err
	}
	query := url.Values{
		"filter[app]":        {appID},
		"limit":              {n},
		"sort":               {"name"},
		"fields[betaGroups]": {"name,isInternalGroup,publicLinkEnabled,publicLink,feedbackEnabled,createdDate"},
	}
	doc, err := getList[struct {
		Name              string `json:"name"`
		IsInternalGroup   bool   `json:"isInternalGroup"`
		PublicLinkEnabled bool   `json:"publicLinkEnabled"`
		PublicLink        string `json:"publicLink"`
		FeedbackEnabled   bool   `json:"feedbackEnabled"`
		CreatedDate       string `json:"createdDate"`
	}](ctx, c, "/v1/betaGroups", query)
	if err != nil {
		return Page[BetaGroup]{}, err
	}
	page := Page[BetaGroup]{Items: make([]BetaGroup, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		page.Items = append(page.Items, BetaGroup{
			ID:                r.ID,
			Name:              a.Name,
			Internal:          a.IsInternalGroup,
			PublicLinkEnabled: a.PublicLinkEnabled,
			PublicLink:        a.PublicLink,
			FeedbackEnabled:   a.FeedbackEnabled,
			CreatedDate:       a.CreatedDate,
		})
	}
	return page, nil
}

// FeedbackKind says which TestFlight feedback to list.
type FeedbackKind string

// The kinds of TestFlight feedback.
const (
	FeedbackScreenshots FeedbackKind = "screenshot"
	FeedbackCrashes     FeedbackKind = "crash"
)

// Feedback is a report a tester sent from TestFlight. The tester's email is
// left out on purpose.
type Feedback struct {
	ID             string    `json:"id"`
	CreatedDate    string    `json:"created_date"`
	Comment        string    `json:"comment,omitempty"`
	DeviceModel    string    `json:"device_model,omitempty"`
	OSVersion      string    `json:"os_version,omitempty"`
	AppPlatform    string    `json:"app_platform,omitempty"`
	DevicePlatform string    `json:"device_platform,omitempty"`
	Build          *BuildRef `json:"build,omitempty"`
}

// ListFeedback returns an app's TestFlight feedback of one kind, newest
// first.
func (c *Client) ListFeedback(ctx context.Context, appID string, kind FeedbackKind, limit int) (Page[Feedback], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[Feedback]{}, err
	}
	var typ string
	switch kind {
	case FeedbackScreenshots, "":
		typ = "betaFeedbackScreenshotSubmissions"
	case FeedbackCrashes:
		typ = "betaFeedbackCrashSubmissions"
	default:
		return Page[Feedback]{}, fmt.Errorf("kind must be %q or %q, got %q", FeedbackScreenshots, FeedbackCrashes, kind)
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[Feedback]{}, err
	}
	query := url.Values{
		"limit":               {n},
		"sort":                {"-createdDate"},
		"fields[" + typ + "]": {"createdDate,comment,deviceModel,osVersion,appPlatform,devicePlatform,build"},
		"include":             {"build"},
		"fields[builds]":      {"version"},
	}
	doc, err := getList[struct {
		CreatedDate    string `json:"createdDate"`
		Comment        string `json:"comment"`
		DeviceModel    string `json:"deviceModel"`
		OSVersion      string `json:"osVersion"`
		AppPlatform    string `json:"appPlatform"`
		DevicePlatform string `json:"devicePlatform"`
	}](ctx, c, "/v1/apps/"+appID+"/"+typ, query)
	if err != nil {
		return Page[Feedback]{}, err
	}
	inc := indexIncluded(doc.Included)
	page := Page[Feedback]{Items: make([]Feedback, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		f := Feedback{
			ID:             r.ID,
			CreatedDate:    a.CreatedDate,
			Comment:        a.Comment,
			DeviceModel:    a.DeviceModel,
			OSVersion:      a.OSVersion,
			AppPlatform:    a.AppPlatform,
			DevicePlatform: a.DevicePlatform,
		}
		if b := r.related("build"); b.ID != "" {
			f.Build = &BuildRef{ID: b.ID, BuildNumber: attrsOf[struct{ Version string }](inc, b).Version}
		}
		page.Items = append(page.Items, f)
	}
	return page, nil
}

// CrashLog is the crash log of a TestFlight crash report.
type CrashLog struct {
	Text string `json:"text"`
	// Truncated is true when the log was longer than 64 KiB and was cut.
	Truncated bool `json:"truncated,omitempty"`
}

// GetCrashLog returns the crash log of a TestFlight crash report.
func (c *Client) GetCrashLog(ctx context.Context, submissionID string) (CrashLog, error) {
	if err := checkID("crash report ID", submissionID); err != nil {
		return CrashLog{}, err
	}
	var doc singleDocument[struct {
		LogText string `json:"logText"`
	}]
	query := url.Values{"fields[betaCrashLogs]": {"logText"}}
	if err := c.Get(ctx, "/v1/betaFeedbackCrashSubmissions/"+submissionID+"/crashLog", query, &doc); err != nil {
		return CrashLog{}, err
	}
	text := doc.Data.Attributes.LogText
	if len(text) > maxCrashLogBytes {
		return CrashLog{Text: text[:maxCrashLogBytes], Truncated: true}, nil
	}
	return CrashLog{Text: text}, nil
}
