package ascapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// routes answers each request path with a canned body and records the
// query each path was called with.
type routes struct {
	t       *testing.T
	bodies  map[string]string
	status  map[string]int
	queries map[string]url.Values
}

func newRoutes(t *testing.T) *routes {
	return &routes{t: t, bodies: map[string]string{}, status: map[string]int{}, queries: map[string]url.Values{}}
}

func (rt *routes) handle(w http.ResponseWriter, r *http.Request) {
	rt.queries[r.URL.Path] = r.URL.Query()
	if code, ok := rt.status[r.URL.Path]; ok {
		w.WriteHeader(code)
		return
	}
	body, ok := rt.bodies[r.URL.Path]
	if !ok {
		rt.t.Errorf("unexpected request %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write([]byte(body))
}

func TestListApps(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/apps"] = `{"data":[{"type":"apps","id":"111","attributes":{"name":"Alpha","bundleId":"com.example.alpha","sku":"A1"}}],
		"links":{"next":"https://api.appstoreconnect.apple.com/v1/apps?cursor=x"}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListApps(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := App{ID: "111", Name: "Alpha", BundleID: "com.example.alpha", SKU: "A1"}
	if len(page.Items) != 1 || page.Items[0] != want || !page.More {
		t.Fatalf("page = %+v", page)
	}
	if q := rt.queries["/v1/apps"]; q.Get("limit") != "20" || q.Get("sort") != "name" {
		t.Fatalf("query = %v", q)
	}
}

func TestLimitIsChecked(t *testing.T) {
	c, _ := newTestClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("no request expected")
	})
	for _, n := range []int{-1, MaxLimit + 1} {
		if _, err := c.ListApps(context.Background(), n); err == nil {
			t.Errorf("limit %d was accepted", n)
		}
	}
}

func TestIDsAreChecked(t *testing.T) {
	c, _ := newTestClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("no request expected")
	})
	ctx := context.Background()
	for _, id := range []string{"", "../v1/users", "1/2", "a b", "1?x=y"} {
		if _, err := c.ListBuilds(ctx, id, 0); err == nil {
			t.Errorf("ListBuilds accepted %q", id)
		}
		if _, err := c.ListBuildRuns(ctx, id, 0); err == nil {
			t.Errorf("ListBuildRuns accepted %q", id)
		}
		if _, err := c.BuildRunActions(ctx, id); err == nil {
			t.Errorf("BuildRunActions accepted %q", id)
		}
		if _, err := c.ListReviews(ctx, id, 0, 0); err == nil {
			t.Errorf("ListReviews accepted %q", id)
		}
		if _, err := c.ListWorkflows(ctx, id, 0); err == nil {
			t.Errorf("ListWorkflows accepted %q", id)
		}
		if _, err := c.ListWorkflowBuildRuns(ctx, id, 0); err == nil {
			t.Errorf("ListWorkflowBuildRuns accepted %q", id)
		}
		if _, err := c.ListAppStoreVersions(ctx, id, 0); err == nil {
			t.Errorf("ListAppStoreVersions accepted %q", id)
		}
		if _, err := c.ListReviewSubmissions(ctx, id, 0); err == nil {
			t.Errorf("ListReviewSubmissions accepted %q", id)
		}
		if _, err := c.ListBetaGroups(ctx, id, 0); err == nil {
			t.Errorf("ListBetaGroups accepted %q", id)
		}
		if _, err := c.ListFeedback(ctx, id, FeedbackCrashes, 0); err == nil {
			t.Errorf("ListFeedback accepted %q", id)
		}
		if _, err := c.GetCrashLog(ctx, id); err == nil {
			t.Errorf("GetCrashLog accepted %q", id)
		}
	}
}

func TestListBuildsJoinsPreReleaseVersion(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/builds"] = `{"data":[
		{"type":"builds","id":"b1","attributes":{"version":"42","uploadedDate":"2026-12-01T00:00:00Z","expirationDate":"2027-03-01T00:00:00Z","expired":false,"processingState":"VALID"},
		 "relationships":{"preReleaseVersion":{"data":{"type":"preReleaseVersions","id":"p1"}},
		   "buildBetaDetail":{"data":{"type":"buildBetaDetails","id":"bd1"}},
		   "betaGroups":{"data":[{"type":"betaGroups","id":"g1"},{"type":"betaGroups","id":"g2"}]}}},
		{"type":"builds","id":"b2","attributes":{"version":"41","processingState":"PROCESSING"},
		 "relationships":{"preReleaseVersion":{"links":{"related":"x"}}}}],
		"included":[{"type":"preReleaseVersions","id":"p1","attributes":{"version":"1.2.0","platform":"IOS"}},
		  {"type":"buildBetaDetails","id":"bd1","attributes":{"internalBuildState":"IN_BETA_TESTING","externalBuildState":"WAITING_FOR_BETA_REVIEW"}},
		  {"type":"betaGroups","id":"g1","attributes":{"name":"QA"}},{"type":"betaGroups","id":"g2","attributes":{"name":"Friends"}}],
		"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListBuilds(context.Background(), "123", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.More {
		t.Fatalf("page = %+v", page)
	}
	b := page.Items[0]
	if b.BuildNumber != "42" || b.Version != "1.2.0" || b.Platform != "IOS" || b.ProcessingState != "VALID" {
		t.Fatalf("build = %+v", b)
	}
	if b.InternalState != "IN_BETA_TESTING" || b.ExternalState != "WAITING_FOR_BETA_REVIEW" || strings.Join(b.BetaGroups, ",") != "QA,Friends" {
		t.Fatalf("TestFlight fields = %+v", b)
	}
	if page.Items[1].Version != "" {
		t.Fatalf("a build without an included version got %q", page.Items[1].Version)
	}
	q := rt.queries["/v1/builds"]
	if q.Get("filter[app]") != "123" || q.Get("limit") != "5" || q.Get("sort") != "-uploadedDate" || q.Get("include") != "preReleaseVersion,buildBetaDetail,betaGroups" {
		t.Fatalf("query = %v", q)
	}
}

func TestListBuildRuns(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/apps/123/ciProduct"] = `{"data":{"type":"ciProducts","id":"prod-1"}}`
	rt.bodies["/v1/ciProducts/prod-1/buildRuns"] = `{"data":[{"type":"ciBuildRuns","id":"run-1",
		"attributes":{"number":7,"executionProgress":"COMPLETE","completionStatus":"FAILED","isPullRequestBuild":true,
		  "sourceCommit":{"commitSha":"abc123","message":"fix","author":{"displayName":"Yu"}},
		  "issueCounts":{"errors":2,"warnings":1,"analyzerWarnings":0,"testFailures":3}},
		"relationships":{"workflow":{"data":{"type":"ciWorkflows","id":"wf-1"}},
		  "sourceBranchOrTag":{"data":{"type":"scmGitReferences","id":"ref-1"}},
		  "builds":{"data":[{"type":"builds","id":"b1"}]}}}],
		"included":[{"type":"ciWorkflows","id":"wf-1","attributes":{"name":"PR checks"}},
		  {"type":"builds","id":"b1","attributes":{"version":"42"}},
		  {"type":"scmGitReferences","id":"ref-1","attributes":{"name":"feature/x"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListBuildRuns(context.Background(), "123", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
	r := page.Items[0]
	if r.Number != 7 || r.Workflow != "PR checks" || r.Branch != "feature/x" || r.Status != "FAILED" || !r.IsPullRequest {
		t.Fatalf("run = %+v", r)
	}
	if r.Commit == nil || r.Commit.SHA != "abc123" || r.Commit.Author != "Yu" {
		t.Fatalf("commit = %+v", r.Commit)
	}
	if r.Issues != (IssueCounts{Errors: 2, Warnings: 1, TestFailures: 3}) {
		t.Fatalf("issues = %+v", r.Issues)
	}
	if len(r.Builds) != 1 || r.Builds[0] != (BuildRef{ID: "b1", BuildNumber: "42"}) {
		t.Fatalf("builds = %+v", r.Builds)
	}
	if q := rt.queries["/v1/ciProducts/prod-1/buildRuns"]; q.Get("sort") != "-number" {
		t.Fatalf("query = %v", q)
	}
}

func TestListBuildRunsWithoutXcodeCloud(t *testing.T) {
	rt := newRoutes(t)
	rt.status["/v1/apps/123/ciProduct"] = http.StatusNotFound
	c, _ := newTestClient(t, rt.handle)

	if _, err := c.ListBuildRuns(context.Background(), "123", 0); !errors.Is(err, ErrNoXcodeCloud) {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildRunActions(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/ciBuildRuns/run-1/actions"] = `{"data":[
		{"type":"ciBuildActions","id":"act-build","attributes":{"name":"Build - iOS","actionType":"BUILD","executionProgress":"COMPLETE","completionStatus":"FAILED","issueCounts":{"errors":1}}},
		{"type":"ciBuildActions","id":"act-test","attributes":{"name":"Test - iOS","actionType":"TEST","executionProgress":"COMPLETE","completionStatus":"FAILED","issueCounts":{"testFailures":1}}},
		{"type":"ciBuildActions","id":"act-clean","attributes":{"name":"Archive","actionType":"ARCHIVE","executionProgress":"COMPLETE","completionStatus":"SUCCEEDED","issueCounts":{}}}],"links":{}}`
	rt.bodies["/v1/ciBuildActions/act-build/issues"] = `{"data":[{"type":"ciIssues","id":"i1","attributes":{"issueType":"ERROR","message":"cannot find 'x' in scope","fileSource":{"path":"App/Main.swift","lineNumber":12}}}],
		"links":{"next":"more"}}`
	rt.bodies["/v1/ciBuildActions/act-test/testResults"] = `{"data":[
		{"type":"ciTestResults","id":"t1","attributes":{"className":"AppTests","name":"testOK()","status":"SUCCESS"}},
		{"type":"ciTestResults","id":"t2","attributes":{"className":"AppTests","name":"testLogin()","status":"FAILURE","message":"XCTAssertEqual failed","fileSource":{"path":"AppTests/LoginTests.swift","lineNumber":30}}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	actions, err := c.BuildRunActions(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 3 {
		t.Fatalf("actions = %+v", actions)
	}
	build, test, archive := actions[0], actions[1], actions[2]
	if len(build.IssueList) != 1 || build.IssueList[0].File != "App/Main.swift" || build.IssueList[0].Line != 12 || !build.Truncated {
		t.Fatalf("build = %+v", build)
	}
	if len(test.FailedTests) != 1 || test.FailedTests[0].Name != "testLogin()" || test.Truncated {
		t.Fatalf("test = %+v", test)
	}
	if archive.IssueList != nil || archive.FailedTests != nil {
		t.Fatalf("archive = %+v", archive)
	}
	if _, asked := rt.queries["/v1/ciBuildActions/act-clean/issues"]; asked {
		t.Fatal("issues were fetched for an action without issues")
	}
}

func TestBuildRunActionsPassesErrorsOn(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/ciBuildRuns/run-1/actions"] = `{"data":[{"type":"ciBuildActions","id":"act-1","attributes":{"name":"Build","issueCounts":{"errors":1}}}]}`
	rt.status["/v1/ciBuildActions/act-1/issues"] = http.StatusForbidden
	c, _ := newTestClient(t, rt.handle)

	_, err := c.BuildRunActions(context.Background(), "run-1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden || !strings.Contains(err.Error(), "issues of action Build") {
		t.Fatalf("err = %v", err)
	}
}

func TestListReviews(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/apps/123/customerReviews"] = `{"data":[
		{"type":"customerReviews","id":"r1","attributes":{"rating":4,"title":"Nice","body":"Works well","reviewerNickname":"kei","createdDate":"2026-12-10T00:00:00Z","territory":"JPN"},
		 "relationships":{"response":{"data":{"type":"customerReviewResponses","id":"resp-1"}}}},
		{"type":"customerReviews","id":"r2","attributes":{"rating":4}}],
		"included":[{"type":"customerReviewResponses","id":"resp-1","attributes":{"responseBody":"Thanks!","state":"PUBLISHED"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListReviews(context.Background(), "123", 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("page = %+v", page)
	}
	got := page.Items[0]
	if got.Response == nil || *got.Response != (ReviewResponse{Body: "Thanks!", State: "PUBLISHED"}) {
		t.Fatalf("response = %+v", got.Response)
	}
	got.Response = nil
	want := Review{ID: "r1", Rating: 4, Title: "Nice", Body: "Works well", Reviewer: "kei", Territory: "JPN", CreatedDate: "2026-12-10T00:00:00Z"}
	if got != want {
		t.Fatalf("review = %+v", got)
	}
	if page.Items[1].Response != nil {
		t.Fatalf("a review without a reply got %+v", page.Items[1].Response)
	}
	if q := rt.queries["/v1/apps/123/customerReviews"]; q.Get("sort") != "-createdDate" || q.Get("filter[rating]") != "4" {
		t.Fatalf("query = %v", q)
	}
	if _, err := c.ListReviews(context.Background(), "123", 6, 0); err == nil {
		t.Fatal("rating 6 was accepted")
	}
}

func TestFailedTestsFollowNextPages(t *testing.T) {
	pages := 0
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/ciBuildRuns/run-1/actions":
			_, _ = w.Write([]byte(`{"data":[{"type":"ciBuildActions","id":"act-test","attributes":{"name":"Test","issueCounts":{"testFailures":1}}}]}`))
		case r.URL.Path == "/v1/ciBuildActions/act-test/testResults" && r.URL.Query().Get("cursor") == "":
			pages++
			_, _ = w.Write([]byte(`{"data":[{"type":"ciTestResults","id":"t1","attributes":{"name":"testOK()","status":"SUCCESS"}}],
				"links":{"next":"https://asc.test/v1/ciBuildActions/act-test/testResults?cursor=2"}}`))
		case r.URL.Path == "/v1/ciBuildActions/act-test/testResults" && r.URL.Query().Get("cursor") == "2":
			pages++
			_, _ = w.Write([]byte(`{"data":[{"type":"ciTestResults","id":"t2","attributes":{"name":"testLogin()","status":"FAILURE"}}],
				"links":{"next":"https://asc.test/v1/ciBuildActions/act-test/testResults?cursor=3"}}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})

	actions, err := c.BuildRunActions(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	a := actions[0]
	if len(a.FailedTests) != 1 || a.FailedTests[0].Name != "testLogin()" || a.Truncated {
		t.Fatalf("action = %+v", a)
	}
	if pages != 2 {
		t.Fatalf("read %d pages; want to stop once the reported failure was found", pages)
	}
}

func TestNextLinkMustStayOnTheAPIHost(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "asc.test" {
			t.Errorf("request sent to %s", r.URL.Host)
		}
		switch r.URL.Path {
		case "/v1/ciBuildRuns/run-1/actions":
			_, _ = w.Write([]byte(`{"data":[{"type":"ciBuildActions","id":"act-test","attributes":{"name":"Test","issueCounts":{"testFailures":1}}}]}`))
		default:
			_, _ = w.Write([]byte(`{"data":[],"links":{"next":"https://evil.example/v1/steal"}}`))
		}
	})
	if _, err := c.BuildRunActions(context.Background(), "run-1"); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("err = %v", err)
	}
}

func TestTestFailureIssuesAreNotListedTwice(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/ciBuildRuns/run-1/actions"] = `{"data":[{"type":"ciBuildActions","id":"act-1","attributes":{"name":"Test","issueCounts":{"errors":1}}}]}`
	rt.bodies["/v1/ciBuildActions/act-1/issues"] = `{"data":[
		{"type":"ciIssues","id":"i1","attributes":{"issueType":"TEST_FAILURE","message":"XCTAssert failed"}},
		{"type":"ciIssues","id":"i2","attributes":{"issueType":"ERROR","message":"build failed"}}]}`
	c, _ := newTestClient(t, rt.handle)

	actions, err := c.BuildRunActions(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := actions[0].IssueList; len(got) != 1 || got[0].Type != "ERROR" {
		t.Fatalf("issues = %+v", got)
	}
}

func TestIssueCapCountsOnlyRealIssues(t *testing.T) {
	var issues []string
	for i := range 60 {
		issues = append(issues, `{"type":"ciIssues","id":"t`+strconv.Itoa(i)+`","attributes":{"issueType":"TEST_FAILURE","message":"x"}}`)
	}
	issues = append(issues, `{"type":"ciIssues","id":"e1","attributes":{"issueType":"ERROR","message":"build failed"}}`)
	rt := newRoutes(t)
	rt.bodies["/v1/ciBuildRuns/run-1/actions"] = `{"data":[{"type":"ciBuildActions","id":"act-1","attributes":{"name":"Test","issueCounts":{"errors":1}}}]}`
	rt.bodies["/v1/ciBuildActions/act-1/issues"] = `{"data":[` + strings.Join(issues, ",") + `]}`
	c, _ := newTestClient(t, rt.handle)

	actions, err := c.BuildRunActions(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := actions[0].IssueList; len(got) != 1 || got[0].Type != "ERROR" || actions[0].Truncated {
		t.Fatalf("action = %+v", actions[0])
	}
	if q := rt.queries["/v1/ciBuildActions/act-1/issues"]; q.Get("limit") != "200" {
		t.Fatalf("query = %v", q)
	}
}
