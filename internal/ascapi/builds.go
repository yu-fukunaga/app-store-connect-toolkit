package ascapi

import (
	"context"
	"net/url"
)

// Build is a build uploaded to App Store Connect (what TestFlight shows).
type Build struct {
	ID string `json:"id"`
	// BuildNumber is CFBundleVersion, e.g. "42".
	BuildNumber string `json:"build_number"`
	// Version is CFBundleShortVersionString, e.g. "1.2.0".
	Version         string `json:"version,omitempty"`
	Platform        string `json:"platform,omitempty"`
	ProcessingState string `json:"processing_state"`
	UploadedDate    string `json:"uploaded_date"`
	ExpirationDate  string `json:"expiration_date,omitempty"`
	Expired         bool   `json:"expired"`
	// InternalState and ExternalState are the TestFlight states for
	// internal and external testers, e.g. IN_BETA_TESTING,
	// WAITING_FOR_BETA_REVIEW or READY_FOR_BETA_SUBMISSION.
	InternalState string `json:"internal_testflight_state,omitempty"`
	ExternalState string `json:"external_testflight_state,omitempty"`
	// BetaGroups are the TestFlight groups the build is given to.
	BetaGroups []string `json:"beta_groups,omitempty"`
}

// ListBuilds returns the builds of an app, newest upload first.
func (c *Client) ListBuilds(ctx context.Context, appID string, limit int) (Page[Build], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[Build]{}, err
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[Build]{}, err
	}
	query := url.Values{
		"filter[app]":                {appID},
		"limit":                      {n},
		"sort":                       {"-uploadedDate"},
		"fields[builds]":             {"version,uploadedDate,expirationDate,expired,processingState,preReleaseVersion,buildBetaDetail,betaGroups"},
		"include":                    {"preReleaseVersion,buildBetaDetail,betaGroups"},
		"fields[preReleaseVersions]": {"version,platform"},
		"fields[buildBetaDetails]":   {"internalBuildState,externalBuildState"},
		"fields[betaGroups]":         {"name"},
		"limit[betaGroups]":          {"50"},
	}
	doc, err := getList[struct {
		Version         string `json:"version"`
		UploadedDate    string `json:"uploadedDate"`
		ExpirationDate  string `json:"expirationDate"`
		Expired         bool   `json:"expired"`
		ProcessingState string `json:"processingState"`
	}](ctx, c, "/v1/builds", query)
	if err != nil {
		return Page[Build]{}, err
	}
	inc := indexIncluded(doc.Included)
	page := Page[Build]{Items: make([]Build, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		pre := attrsOf[struct {
			Version  string `json:"version"`
			Platform string `json:"platform"`
		}](inc, r.related("preReleaseVersion"))
		beta := attrsOf[struct {
			InternalBuildState string `json:"internalBuildState"`
			ExternalBuildState string `json:"externalBuildState"`
		}](inc, r.related("buildBetaDetail"))
		var groups []string
		for _, g := range r.relatedMany("betaGroups") {
			if name := attrsOf[struct{ Name string }](inc, g).Name; name != "" {
				groups = append(groups, name)
			}
		}
		a := r.Attributes
		page.Items = append(page.Items, Build{
			ID:              r.ID,
			BuildNumber:     a.Version,
			Version:         pre.Version,
			Platform:        pre.Platform,
			ProcessingState: a.ProcessingState,
			UploadedDate:    a.UploadedDate,
			ExpirationDate:  a.ExpirationDate,
			Expired:         a.Expired,
			InternalState:   beta.InternalBuildState,
			ExternalState:   beta.ExternalBuildState,
			BetaGroups:      groups,
		})
	}
	return page, nil
}
