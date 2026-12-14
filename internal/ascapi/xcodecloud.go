package ascapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Caps on what BuildRunActions fetches per action, so one noisy build
// cannot flood the result.
const (
	maxIssuesPerAction       = 50
	maxTestFailuresPerAction = 50
	testResultsPageSize      = 200
	// maxTestResultPages bounds how far BuildRunActions pages through test
	// results looking for failures (2,000 results).
	maxTestResultPages = 10
)

// IssueCounts is how many problems a build run or action reported.
type IssueCounts struct {
	Errors           int `json:"errors"`
	Warnings         int `json:"warnings"`
	AnalyzerWarnings int `json:"analyzer_warnings"`
	TestFailures     int `json:"test_failures"`
}

// Commit is the source commit a build run built.
type Commit struct {
	SHA     string `json:"sha"`
	Message string `json:"message,omitempty"`
	Author  string `json:"author,omitempty"`
}

// BuildRun is one Xcode Cloud build run.
type BuildRun struct {
	ID       string `json:"id"`
	Number   int    `json:"number"`
	Workflow string `json:"workflow,omitempty"`
	// Branch is the branch or tag that was built.
	Branch string `json:"branch,omitempty"`
	// Progress is PENDING, RUNNING or COMPLETE.
	Progress string `json:"progress"`
	// Status is SUCCEEDED, FAILED, ERRORED, CANCELED or SKIPPED once complete.
	Status        string      `json:"status,omitempty"`
	StartReason   string      `json:"start_reason,omitempty"`
	IsPullRequest bool        `json:"is_pull_request"`
	CreatedDate   string      `json:"created_date,omitempty"`
	StartedDate   string      `json:"started_date,omitempty"`
	FinishedDate  string      `json:"finished_date,omitempty"`
	Commit        *Commit     `json:"commit,omitempty"`
	Issues        IssueCounts `json:"issues"`
	// Builds are the builds the run uploaded to App Store Connect (see
	// list_builds).
	Builds []BuildRef `json:"builds,omitempty"`
}

// BuildRef names a build uploaded to App Store Connect.
type BuildRef struct {
	ID          string `json:"id"`
	BuildNumber string `json:"build_number,omitempty"`
}

// ErrNoXcodeCloud means the app has no Xcode Cloud product, or there is no
// app with that ID.
// The API answers 404 for both, so the two cannot be told apart.
var ErrNoXcodeCloud = errors.New("no Xcode Cloud product for this app ID: the app does not use Xcode Cloud, or the ID is not an app ID from list_apps")

type issueCountsAttr struct {
	Errors           int `json:"errors"`
	Warnings         int `json:"warnings"`
	AnalyzerWarnings int `json:"analyzerWarnings"`
	TestFailures     int `json:"testFailures"`
}

func (a issueCountsAttr) counts() IssueCounts {
	return IssueCounts(a)
}

type buildRunAttrs struct {
	Number             int    `json:"number"`
	CreatedDate        string `json:"createdDate"`
	StartedDate        string `json:"startedDate"`
	FinishedDate       string `json:"finishedDate"`
	ExecutionProgress  string `json:"executionProgress"`
	CompletionStatus   string `json:"completionStatus"`
	StartReason        string `json:"startReason"`
	IsPullRequestBuild bool   `json:"isPullRequestBuild"`
	SourceCommit       *struct {
		CommitSha string `json:"commitSha"`
		Message   string `json:"message"`
		Author    struct {
			DisplayName string `json:"displayName"`
		} `json:"author"`
	} `json:"sourceCommit"`
	IssueCounts issueCountsAttr `json:"issueCounts"`
}

// ListBuildRuns returns the Xcode Cloud build runs of an app, newest first.
func (c *Client) ListBuildRuns(ctx context.Context, appID string, limit int) (Page[BuildRun], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[BuildRun]{}, err
	}
	if _, err := limitParam(limit); err != nil {
		return Page[BuildRun]{}, err
	}
	productID, err := c.ciProductID(ctx, appID)
	if err != nil {
		return Page[BuildRun]{}, err
	}
	return c.listBuildRuns(ctx, "/v1/ciProducts/"+productID+"/buildRuns", limit)
}

// ListWorkflowBuildRuns returns the build runs of one Xcode Cloud workflow,
// newest first.
func (c *Client) ListWorkflowBuildRuns(ctx context.Context, workflowID string, limit int) (Page[BuildRun], error) {
	if err := checkID("workflow ID", workflowID); err != nil {
		return Page[BuildRun]{}, err
	}
	return c.listBuildRuns(ctx, "/v1/ciWorkflows/"+workflowID+"/buildRuns", limit)
}

func (c *Client) listBuildRuns(ctx context.Context, path string, limit int) (Page[BuildRun], error) {
	n, err := limitParam(limit)
	if err != nil {
		return Page[BuildRun]{}, err
	}
	query := url.Values{
		"limit":                    {n},
		"sort":                     {"-number"},
		"fields[ciBuildRuns]":      {"number,createdDate,startedDate,finishedDate,executionProgress,completionStatus,startReason,isPullRequestBuild,sourceCommit,issueCounts,workflow,sourceBranchOrTag,builds"},
		"include":                  {"workflow,sourceBranchOrTag,builds"},
		"fields[ciWorkflows]":      {"name"},
		"fields[scmGitReferences]": {"name"},
		"fields[builds]":           {"version"},
	}
	doc, err := getList[buildRunAttrs](ctx, c, path, query)
	if err != nil {
		return Page[BuildRun]{}, err
	}
	inc := indexIncluded(doc.Included)
	page := Page[BuildRun]{Items: make([]BuildRun, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		run := BuildRun{
			ID:            r.ID,
			Number:        a.Number,
			Workflow:      attrsOf[struct{ Name string }](inc, r.related("workflow")).Name,
			Branch:        attrsOf[struct{ Name string }](inc, r.related("sourceBranchOrTag")).Name,
			Progress:      a.ExecutionProgress,
			Status:        a.CompletionStatus,
			StartReason:   a.StartReason,
			IsPullRequest: a.IsPullRequestBuild,
			CreatedDate:   a.CreatedDate,
			StartedDate:   a.StartedDate,
			FinishedDate:  a.FinishedDate,
			Issues:        a.IssueCounts.counts(),
		}
		if sc := a.SourceCommit; sc != nil {
			run.Commit = &Commit{SHA: sc.CommitSha, Message: sc.Message, Author: sc.Author.DisplayName}
		}
		for _, b := range r.relatedMany("builds") {
			run.Builds = append(run.Builds, BuildRef{ID: b.ID, BuildNumber: attrsOf[struct{ Version string }](inc, b).Version})
		}
		page.Items = append(page.Items, run)
	}
	return page, nil
}

// Workflow is an Xcode Cloud workflow.
type Workflow struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description,omitempty"`
	Enabled          bool   `json:"enabled"`
	LockedForEditing bool   `json:"locked_for_editing"`
	LastModifiedDate string `json:"last_modified_date,omitempty"`
}

// ListWorkflows returns the Xcode Cloud workflows of an app.
func (c *Client) ListWorkflows(ctx context.Context, appID string, limit int) (Page[Workflow], error) {
	if err := checkID("app ID", appID); err != nil {
		return Page[Workflow]{}, err
	}
	n, err := limitParam(limit)
	if err != nil {
		return Page[Workflow]{}, err
	}
	productID, err := c.ciProductID(ctx, appID)
	if err != nil {
		return Page[Workflow]{}, err
	}
	query := url.Values{
		"limit":               {n},
		"fields[ciWorkflows]": {"name,description,isEnabled,isLockedForEditing,lastModifiedDate"},
	}
	doc, err := getList[struct {
		Name               string `json:"name"`
		Description        string `json:"description"`
		IsEnabled          bool   `json:"isEnabled"`
		IsLockedForEditing bool   `json:"isLockedForEditing"`
		LastModifiedDate   string `json:"lastModifiedDate"`
	}](ctx, c, "/v1/ciProducts/"+productID+"/workflows", query)
	if err != nil {
		return Page[Workflow]{}, err
	}
	page := Page[Workflow]{Items: make([]Workflow, 0, len(doc.Data)), More: doc.Links.Next != ""}
	for _, r := range doc.Data {
		a := r.Attributes
		page.Items = append(page.Items, Workflow{
			ID:               r.ID,
			Name:             a.Name,
			Description:      a.Description,
			Enabled:          a.IsEnabled,
			LockedForEditing: a.IsLockedForEditing,
			LastModifiedDate: a.LastModifiedDate,
		})
	}
	return page, nil
}

// ciProductID returns the ID of the app's Xcode Cloud product.
func (c *Client) ciProductID(ctx context.Context, appID string) (string, error) {
	var doc singleDocument[struct{}]
	err := c.Get(ctx, "/v1/apps/"+appID+"/ciProduct", url.Values{"fields[ciProducts]": {"name"}}, &doc)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return "", ErrNoXcodeCloud
	}
	if err != nil {
		return "", err
	}
	if err := checkID("Xcode Cloud product ID", doc.Data.ID); err != nil {
		return "", err
	}
	return doc.Data.ID, nil
}

// BuildAction is one action of a build run (build, test, analyze, archive).
type BuildAction struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Type is BUILD, ANALYZE, TEST or ARCHIVE.
	Type     string      `json:"type"`
	Progress string      `json:"progress"`
	Status   string      `json:"status,omitempty"`
	Issues   IssueCounts `json:"issue_counts"`
	// IssueList holds up to 50 of the action's errors and warnings.
	IssueList []Issue `json:"issue_list,omitempty"`
	// FailedTests holds up to 50 of the action's failed tests.
	FailedTests []TestFailure `json:"failed_tests,omitempty"`
	// Truncated is true when the action has more issues or failed tests
	// than are listed.
	Truncated bool `json:"truncated,omitempty"`
}

// Issue is an error or warning an action reported.
type Issue struct {
	// Type is ERROR, WARNING, ANALYZER_WARNING or TEST_FAILURE.
	Type     string `json:"type"`
	Category string `json:"category,omitempty"`
	Message  string `json:"message"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
}

// TestFailure is a test that failed in a test action.
type TestFailure struct {
	Class   string `json:"class,omitempty"`
	Name    string `json:"name"`
	Message string `json:"message,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
}

type fileSourceAttr struct {
	Path       string `json:"path"`
	LineNumber int    `json:"lineNumber"`
}

// BuildRunActions returns the actions of a build run with the errors,
// warnings and failed tests each one reported.
func (c *Client) BuildRunActions(ctx context.Context, runID string) ([]BuildAction, error) {
	if err := checkID("build run ID", runID); err != nil {
		return nil, err
	}
	query := url.Values{
		"limit":                  {"200"},
		"fields[ciBuildActions]": {"name,actionType,executionProgress,completionStatus,issueCounts"},
	}
	doc, err := getList[struct {
		Name              string          `json:"name"`
		ActionType        string          `json:"actionType"`
		ExecutionProgress string          `json:"executionProgress"`
		CompletionStatus  string          `json:"completionStatus"`
		IssueCounts       issueCountsAttr `json:"issueCounts"`
	}](ctx, c, "/v1/ciBuildRuns/"+runID+"/actions", query)
	if err != nil {
		return nil, err
	}
	actions := make([]BuildAction, 0, len(doc.Data))
	for _, r := range doc.Data {
		if err := checkID("build action ID", r.ID); err != nil {
			return nil, err
		}
		a := r.Attributes
		action := BuildAction{
			ID:       r.ID,
			Name:     a.Name,
			Type:     a.ActionType,
			Progress: a.ExecutionProgress,
			Status:   a.CompletionStatus,
			Issues:   a.IssueCounts.counts(),
		}
		if n := action.Issues; n.Errors+n.Warnings+n.AnalyzerWarnings > 0 {
			if err := c.addIssues(ctx, &action); err != nil {
				return nil, err
			}
		}
		if action.Issues.TestFailures > 0 {
			if err := c.addFailedTests(ctx, &action); err != nil {
				return nil, err
			}
		}
		actions = append(actions, action)
	}
	return actions, nil
}

func (c *Client) addIssues(ctx context.Context, action *BuildAction) error {
	query := url.Values{
		// A full page, because TEST_FAILURE issues are dropped below and
		// must not use up the slots of real errors.
		"limit":            {fmt.Sprint(MaxLimit)},
		"fields[ciIssues]": {"issueType,category,message,fileSource"},
	}
	doc, err := getList[struct {
		IssueType  string         `json:"issueType"`
		Category   string         `json:"category"`
		Message    string         `json:"message"`
		FileSource fileSourceAttr `json:"fileSource"`
	}](ctx, c, "/v1/ciBuildActions/"+action.ID+"/issues", query)
	if err != nil {
		return fmt.Errorf("issues of action %s: %w", action.Name, err)
	}
	for _, r := range doc.Data {
		a := r.Attributes
		if a.IssueType == "TEST_FAILURE" {
			continue // listed under FailedTests, with the test's name
		}
		if len(action.IssueList) == maxIssuesPerAction {
			action.Truncated = true
			break
		}
		action.IssueList = append(action.IssueList, Issue{
			Type:     a.IssueType,
			Category: a.Category,
			Message:  a.Message,
			File:     a.FileSource.Path,
			Line:     a.FileSource.LineNumber,
		})
	}
	if doc.Links.Next != "" {
		action.Truncated = true
	}
	return nil
}

// addFailedTests pages through the test results and keeps the failures.
// The API cannot filter by status, so it reads until it has found as many
// failures as the action reported (at most maxTestFailuresPerAction), or
// gives up after maxTestResultPages pages.
func (c *Client) addFailedTests(ctx context.Context, action *BuildAction) error {
	want := min(action.Issues.TestFailures, maxTestFailuresPerAction)
	query := url.Values{
		"limit":                 {fmt.Sprint(testResultsPageSize)},
		"fields[ciTestResults]": {"className,name,status,message,fileSource"},
	}
	type testResult struct {
		ClassName  string         `json:"className"`
		Name       string         `json:"name"`
		Status     string         `json:"status"`
		Message    string         `json:"message"`
		FileSource fileSourceAttr `json:"fileSource"`
	}
	doc, err := getList[testResult](ctx, c, "/v1/ciBuildActions/"+action.ID+"/testResults", query)
	for page := 1; ; page++ {
		if err != nil {
			return fmt.Errorf("test results of action %s: %w", action.Name, err)
		}
		for _, r := range doc.Data {
			a := r.Attributes
			// MIXED: failed on some devices or repetitions, counted as a failure.
			if (a.Status != "FAILURE" && a.Status != "MIXED") || len(action.FailedTests) == want {
				continue
			}
			action.FailedTests = append(action.FailedTests, TestFailure{
				Class:   a.ClassName,
				Name:    a.Name,
				Message: a.Message,
				File:    a.FileSource.Path,
				Line:    a.FileSource.LineNumber,
			})
		}
		if len(action.FailedTests) == want || doc.Links.Next == "" || page == maxTestResultPages {
			break
		}
		next := doc.Links.Next
		doc = listDocument[testResult]{}
		err = c.getNext(ctx, next, &doc)
	}
	if len(action.FailedTests) < action.Issues.TestFailures {
		action.Truncated = true
	}
	return nil
}
