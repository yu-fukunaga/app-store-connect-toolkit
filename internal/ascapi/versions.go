package ascapi

import (
	"context"
	"net/url"
)

// AppStoreVersion is a version of an app on the App Store, with where it
// stands in review and release.
type AppStoreVersion struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Platform string `json:"platform,omitempty"`
	// AppVersionState is e.g. PREPARE_FOR_SUBMISSION, WAITING_FOR_REVIEW,
	// IN_REVIEW, REJECTED, PENDING_DEVELOPER_RELEASE or
	// READY_FOR_DISTRIBUTION.
	AppVersionState string `json:"app_version_state,omitempty"`
	// AppStoreState is Apple's older, deprecated state field (e.g.
	// READY_FOR_SALE), passed through as the API returns it.
	AppStoreState string `json:"app_store_state,omitempty"`
	// ReleaseType is MANUAL, AFTER_APPROVAL or SCHEDULED.
	ReleaseType         string         `json:"release_type,omitempty"`
	EarliestReleaseDate string         `json:"earliest_release_date,omitempty"`
	CreatedDate         string         `json:"created_date,omitempty"`
	Build               *BuildRef      `json:"build,omitempty"`
	PhasedRelease       *PhasedRelease `json:"phased_release,omitempty"`
}

// PhasedRelease is the 7-day phased release of a version.
type PhasedRelease struct {
	// State is INACTIVE, ACTIVE, PAUSED or COMPLETE.
	State      string `json:"state"`
	StartDate  string `json:"start_date,omitempty"`
	CurrentDay int    `json:"current_day,omitempty"`
	// TotalPauseDuration is in days.
	TotalPauseDuration int `json:"total_pause_duration,omitempty"`
}

// ListAppStoreVersions returns an app's App Store versions.
func (c *Client) ListAppStoreVersions(ctx context.Context, appID string, limit int) (Page[AppStoreVersion], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[AppStoreVersion]{}, err
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[AppStoreVersion]{}, err
	}
	query := url.Values{
		"limit":                                 {n},
		"fields[appStoreVersions]":              {"platform,versionString,appStoreState,appVersionState,releaseType,earliestReleaseDate,createdDate,build,appStoreVersionPhasedRelease"},
		"include":                               {"build,appStoreVersionPhasedRelease"},
		"fields[builds]":                        {"version"},
		"fields[appStoreVersionPhasedReleases]": {"phasedReleaseState,startDate,currentDayNumber,totalPauseDuration"},
	}
	doc, err := getList[struct {
		Platform            string `json:"platform"`
		VersionString       string `json:"versionString"`
		AppStoreState       string `json:"appStoreState"`
		AppVersionState     string `json:"appVersionState"`
		ReleaseType         string `json:"releaseType"`
		EarliestReleaseDate string `json:"earliestReleaseDate"`
		CreatedDate         string `json:"createdDate"`
	}](ctx, c, "/v1/apps/"+appID+"/appStoreVersions", query)
	if err != nil {
		return Page[AppStoreVersion]{}, err
	}
	inc := indexIncluded(doc.Included)
	page := Page[AppStoreVersion]{Items: make([]AppStoreVersion, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		v := AppStoreVersion{
			ID:                  r.ID,
			Version:             a.VersionString,
			Platform:            a.Platform,
			AppVersionState:     a.AppVersionState,
			AppStoreState:       a.AppStoreState,
			ReleaseType:         a.ReleaseType,
			EarliestReleaseDate: a.EarliestReleaseDate,
			CreatedDate:         a.CreatedDate,
		}
		if b := r.related("build"); b.ID != "" {
			v.Build = &BuildRef{ID: b.ID, BuildNumber: attrsOf[struct{ Version string }](inc, b).Version}
		}
		if pr := r.related("appStoreVersionPhasedRelease"); pr.ID != "" {
			p := attrsOf[struct {
				PhasedReleaseState string `json:"phasedReleaseState"`
				StartDate          string `json:"startDate"`
				CurrentDayNumber   int    `json:"currentDayNumber"`
				TotalPauseDuration int    `json:"totalPauseDuration"`
			}](inc, pr)
			v.PhasedRelease = &PhasedRelease{State: p.PhasedReleaseState, StartDate: p.StartDate, CurrentDay: p.CurrentDayNumber, TotalPauseDuration: p.TotalPauseDuration}
		}
		page.Items = append(page.Items, v)
	}
	return page, nil
}

// ReviewSubmission is a submission of an app to App Review.
type ReviewSubmission struct {
	ID       string `json:"id"`
	Platform string `json:"platform,omitempty"`
	// State is READY_FOR_REVIEW, WAITING_FOR_REVIEW, IN_REVIEW,
	// UNRESOLVED_ISSUES, CANCELING, COMPLETING or COMPLETE.
	State         string `json:"state"`
	SubmittedDate string `json:"submitted_date,omitempty"`
	// Version is the App Store version submitted, if the submission has one.
	Version string `json:"version,omitempty"`
}

// ListReviewSubmissions returns an app's submissions to App Review.
func (c *Client) ListReviewSubmissions(ctx context.Context, appID string, limit int) (Page[ReviewSubmission], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[ReviewSubmission]{}, err
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[ReviewSubmission]{}, err
	}
	query := url.Values{
		"filter[app]":               {appID},
		"limit":                     {n},
		"fields[reviewSubmissions]": {"platform,state,submittedDate,appStoreVersionForReview"},
		"include":                   {"appStoreVersionForReview"},
		"fields[appStoreVersions]":  {"versionString"},
	}
	doc, err := getList[struct {
		Platform      string `json:"platform"`
		State         string `json:"state"`
		SubmittedDate string `json:"submittedDate"`
	}](ctx, c, "/v1/reviewSubmissions", query)
	if err != nil {
		return Page[ReviewSubmission]{}, err
	}
	inc := indexIncluded(doc.Included)
	page := Page[ReviewSubmission]{Items: make([]ReviewSubmission, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		page.Items = append(page.Items, ReviewSubmission{
			ID:            r.ID,
			Platform:      a.Platform,
			State:         a.State,
			SubmittedDate: a.SubmittedDate,
			Version:       attrsOf[struct{ VersionString string }](inc, r.related("appStoreVersionForReview")).VersionString,
		})
	}
	return page, nil
}
