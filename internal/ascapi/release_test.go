package ascapi

import (
	"context"
	"strings"
	"testing"
)

func TestListWorkflows(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/apps/123/ciProduct"] = `{"data":{"type":"ciProducts","id":"prod-1"}}`
	rt.bodies["/v1/ciProducts/prod-1/workflows"] = `{"data":[{"type":"ciWorkflows","id":"wf-1","attributes":{"name":"Release","isEnabled":true,"lastModifiedDate":"2026-12-01T00:00:00Z"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListWorkflows(context.Background(), "123", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := Workflow{ID: "wf-1", Name: "Release", Enabled: true, LastModifiedDate: "2026-12-01T00:00:00Z"}
	if len(page.Items) != 1 || page.Items[0] != want {
		t.Fatalf("page = %+v", page)
	}
}

func TestListWorkflowBuildRuns(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/ciWorkflows/wf-1/buildRuns"] = `{"data":[{"type":"ciBuildRuns","id":"run-1","attributes":{"number":3,"executionProgress":"RUNNING"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListWorkflowBuildRuns(context.Background(), "wf-1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Number != 3 || page.Items[0].Progress != "RUNNING" {
		t.Fatalf("page = %+v", page)
	}
	if q := rt.queries["/v1/ciWorkflows/wf-1/buildRuns"]; q.Get("limit") != "5" || q.Get("sort") != "-number" {
		t.Fatalf("query = %v", q)
	}
}

func TestListAppStoreVersions(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/apps/123/appStoreVersions"] = `{"data":[
		{"type":"appStoreVersions","id":"v1","attributes":{"platform":"IOS","versionString":"1.2.0","appVersionState":"READY_FOR_DISTRIBUTION","appStoreState":"READY_FOR_SALE","releaseType":"AFTER_APPROVAL"},
		 "relationships":{"build":{"data":{"type":"builds","id":"b1"}},"appStoreVersionPhasedRelease":{"data":{"type":"appStoreVersionPhasedReleases","id":"pr1"}}}},
		{"type":"appStoreVersions","id":"v2","attributes":{"versionString":"1.3.0","appVersionState":"PREPARE_FOR_SUBMISSION"},
		 "relationships":{"build":{"data":null},"appStoreVersionPhasedRelease":{"data":null}}}],
		"included":[{"type":"builds","id":"b1","attributes":{"version":"42"}},
		  {"type":"appStoreVersionPhasedReleases","id":"pr1","attributes":{"phasedReleaseState":"ACTIVE","currentDayNumber":3}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListAppStoreVersions(context.Background(), "123", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("page = %+v", page)
	}
	v := page.Items[0]
	if v.Version != "1.2.0" || v.AppVersionState != "READY_FOR_DISTRIBUTION" || v.AppStoreState != "READY_FOR_SALE" || v.ReleaseType != "AFTER_APPROVAL" {
		t.Fatalf("version = %+v", v)
	}
	if v.Build == nil || *v.Build != (BuildRef{ID: "b1", BuildNumber: "42"}) {
		t.Fatalf("build = %+v", v.Build)
	}
	if v.PhasedRelease == nil || v.PhasedRelease.State != "ACTIVE" || v.PhasedRelease.CurrentDay != 3 {
		t.Fatalf("phased release = %+v", v.PhasedRelease)
	}
	if v2 := page.Items[1]; v2.Build != nil || v2.PhasedRelease != nil {
		t.Fatalf("a version without build or phased release = %+v", v2)
	}
}

func TestListReviewSubmissions(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/reviewSubmissions"] = `{"data":[{"type":"reviewSubmissions","id":"s1","attributes":{"platform":"IOS","state":"WAITING_FOR_REVIEW","submittedDate":"2026-12-12T00:00:00Z"},
		"relationships":{"appStoreVersionForReview":{"data":{"type":"appStoreVersions","id":"v1"}}}}],
		"included":[{"type":"appStoreVersions","id":"v1","attributes":{"versionString":"1.2.0"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListReviewSubmissions(context.Background(), "123", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := ReviewSubmission{ID: "s1", Platform: "IOS", State: "WAITING_FOR_REVIEW", SubmittedDate: "2026-12-12T00:00:00Z", Version: "1.2.0"}
	if len(page.Items) != 1 || page.Items[0] != want {
		t.Fatalf("page = %+v", page)
	}
	if q := rt.queries["/v1/reviewSubmissions"]; q.Get("filter[app]") != "123" {
		t.Fatalf("query = %v", q)
	}
}

func TestListBetaGroups(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/betaGroups"] = `{"data":[
		{"type":"betaGroups","id":"g1","attributes":{"name":"Public","publicLinkEnabled":true,"publicLink":"https://testflight.apple.com/join/abc"}},
		{"type":"betaGroups","id":"g2","attributes":{"name":"QA","isInternalGroup":true,"publicLinkEnabled":false,"publicLink":"https://testflight.apple.com/join/old"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListBetaGroups(context.Background(), "123", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || !page.Items[0].PublicLinkEnabled || page.Items[1].PublicLinkEnabled || page.Items[1].PublicLink == "" || !page.Items[1].Internal {
		t.Fatalf("page = %+v", page)
	}
	if q := rt.queries["/v1/betaGroups"]; q.Get("filter[app]") != "123" {
		t.Fatalf("query = %v", q)
	}
}

func TestListFeedback(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/apps/123/betaFeedbackCrashSubmissions"] = `{"data":[{"type":"betaFeedbackCrashSubmissions","id":"c1","attributes":{"createdDate":"2026-12-13T00:00:00Z","comment":"crashed on launch","deviceModel":"iPhone17,1","osVersion":"26.2"},
		"relationships":{"build":{"data":{"type":"builds","id":"b1"}}}}],
		"included":[{"type":"builds","id":"b1","attributes":{"version":"42"}}],"links":{}}`
	c, _ := newTestClient(t, rt.handle)

	page, err := c.ListFeedback(context.Background(), "123", FeedbackCrashes, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
	f := page.Items[0]
	if f.Comment != "crashed on launch" || f.DeviceModel != "iPhone17,1" || f.Build == nil || f.Build.BuildNumber != "42" {
		t.Fatalf("feedback = %+v", f)
	}
	q := rt.queries["/v1/apps/123/betaFeedbackCrashSubmissions"]
	if q.Get("sort") != "-createdDate" || strings.Contains(q.Get("fields[betaFeedbackCrashSubmissions]"), "email") {
		t.Fatalf("query = %v", q)
	}
	if _, err := c.ListFeedback(context.Background(), "123", "video", 0); err == nil {
		t.Fatal("an unknown kind was accepted")
	}
}

func TestGetCrashLogIsCapped(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/betaFeedbackCrashSubmissions/c1/crashLog"] = `{"data":{"type":"betaCrashLogs","id":"l1","attributes":{"logText":"` + strings.Repeat("x", maxCrashLogBytes+10) + `"}}}`
	c, _ := newTestClient(t, rt.handle)

	log, err := c.GetCrashLog(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Text) != maxCrashLogBytes || !log.Truncated {
		t.Fatalf("len = %d, truncated = %v", len(log.Text), log.Truncated)
	}
}
