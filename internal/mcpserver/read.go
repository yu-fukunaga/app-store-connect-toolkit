package mcpserver

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/ascapi"
)

// client returns the API client, or why there is none.
func (cfg Config) client() (*ascapi.Client, error) {
	if cfg.ASC != nil {
		return cfg.ASC, nil
	}
	if cfg.ASCUnavailable != nil {
		return nil, cfg.ASCUnavailable
	}
	return nil, errors.New("the App Store Connect API is not configured")
}

// ListAppsInput is the argument object of list_apps.
type ListAppsInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"how many apps to return, 1 to 200 (default 20)"`
}

// AppListInput is the argument object of the tools that list one app's data.
type AppListInput struct {
	AppID string `json:"app_id" jsonschema:"the app's App Store Connect ID, from list_apps"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many items to return, 1 to 200 (default 20)"`
}

// ListRunsInput is the argument object of list_xcode_cloud_runs.
type ListRunsInput struct {
	AppID      string `json:"app_id,omitempty" jsonschema:"the app's App Store Connect ID, from list_apps; lists the runs of all its workflows"`
	WorkflowID string `json:"workflow_id,omitempty" jsonschema:"a workflow ID from list_xcode_cloud_workflows; lists only that workflow's runs (do not also give app_id)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"how many runs to return, 1 to 200 (default 20)"`
}

// ListReviewsInput is the argument object of list_customer_reviews.
type ListReviewsInput struct {
	AppID  string `json:"app_id" jsonschema:"the app's App Store Connect ID, from list_apps"`
	Rating int    `json:"rating,omitempty" jsonschema:"only reviews with this many stars, 1 to 5 (default: all)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many reviews to return, 1 to 200 (default 20)"`
}

// ListFeedbackInput is the argument object of list_testflight_feedback.
type ListFeedbackInput struct {
	AppID string `json:"app_id" jsonschema:"the app's App Store Connect ID, from list_apps"`
	Kind  string `json:"kind,omitempty" jsonschema:"screenshot (feedback with screenshots and comments, the default) or crash (crash reports)"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many reports to return, 1 to 200 (default 20)"`
}

// CrashLogInput is the argument object of get_testflight_crash_log.
type CrashLogInput struct {
	ReportID string `json:"report_id" jsonschema:"the crash report ID, from list_testflight_feedback with kind crash"`
}

// LogsInput is the argument object of get_xcode_cloud_logs.
type LogsInput struct {
	ActionID string `json:"action_id" jsonschema:"the build action ID, from get_xcode_cloud_run"`
	File     string `json:"file,omitempty" jsonschema:"a file name from the list this tool returns without file; returns the last 64 KiB of that file"`
}

// LogsOutput is the structured result of get_xcode_cloud_logs.
type LogsOutput struct {
	Files []ascapi.LogFile `json:"files,omitempty" jsonschema:"the files in the log bundle, largest first (when no file was given)"`
	Log   *ascapi.LogText  `json:"log,omitempty" jsonschema:"the end of the file asked for"`
}

// BuildRunInput is the argument object of get_xcode_cloud_run.
type BuildRunInput struct {
	RunID string `json:"run_id" jsonschema:"the build run ID, from list_xcode_cloud_runs"`
}

// ListAppsOutput is the structured result of list_apps.
type ListAppsOutput struct {
	Apps []ascapi.App `json:"apps" jsonschema:"the apps, sorted by name"`
	More bool         `json:"more" jsonschema:"true when there are more apps than were returned"`
}

// ListBuildsOutput is the structured result of list_builds.
type ListBuildsOutput struct {
	Builds []ascapi.Build `json:"builds" jsonschema:"the builds, newest upload first"`
	More   bool           `json:"more" jsonschema:"true when there are more builds than were returned"`
}

// ListBuildRunsOutput is the structured result of list_xcode_cloud_runs.
type ListBuildRunsOutput struct {
	Runs []ascapi.BuildRun `json:"runs" jsonschema:"the build runs, newest first"`
	More bool              `json:"more" jsonschema:"true when there are more runs than were returned"`
}

// BuildRunOutput is the structured result of get_xcode_cloud_run.
type BuildRunOutput struct {
	Actions []ascapi.BuildAction `json:"actions" jsonschema:"the run's actions with their errors, warnings and failed tests"`
}

// ListWorkflowsOutput is the structured result of list_xcode_cloud_workflows.
type ListWorkflowsOutput struct {
	Workflows []ascapi.Workflow `json:"workflows" jsonschema:"the workflows"`
	More      bool              `json:"more" jsonschema:"true when there are more workflows than were returned"`
}

// ListVersionsOutput is the structured result of list_app_store_versions.
type ListVersionsOutput struct {
	Versions []ascapi.AppStoreVersion `json:"versions" jsonschema:"the App Store versions"`
	More     bool                     `json:"more" jsonschema:"true when there are more versions than were returned"`
}

// ListSubmissionsOutput is the structured result of list_review_submissions.
type ListSubmissionsOutput struct {
	Submissions []ascapi.ReviewSubmission `json:"submissions" jsonschema:"the submissions to App Review"`
	More        bool                      `json:"more" jsonschema:"true when there are more submissions than were returned"`
}

// ListBetaGroupsOutput is the structured result of list_beta_groups.
type ListBetaGroupsOutput struct {
	Groups []ascapi.BetaGroup `json:"groups" jsonschema:"the TestFlight groups, sorted by name"`
	More   bool               `json:"more" jsonschema:"true when there are more groups than were returned"`
}

// ListFeedbackOutput is the structured result of list_testflight_feedback.
type ListFeedbackOutput struct {
	Feedback []ascapi.Feedback `json:"feedback" jsonschema:"the reports, newest first"`
	More     bool              `json:"more" jsonschema:"true when there are more reports than were returned"`
}

// ListReviewsOutput is the structured result of list_customer_reviews.
type ListReviewsOutput struct {
	Reviews []ascapi.Review `json:"reviews" jsonschema:"the reviews, newest first"`
	More    bool            `json:"more" jsonschema:"true when there are more reviews than were returned"`
}

// readOnly returns fresh annotations for a tool that changes nothing.
func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true}
}

// addReadTools registers the tools that read App Store Connect data.
func addReadTools(s *mcp.Server, cfg Config) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_apps",
		Description: "List the apps in App Store Connect with their IDs and bundle IDs. Other tools take the app ID from here.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListAppsInput) (*mcp.CallToolResult, ListAppsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListAppsOutput{}, err
		}
		page, err := c.ListApps(ctx, in.Limit)
		if err != nil {
			return nil, ListAppsOutput{}, err
		}
		return nil, ListAppsOutput{Apps: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_builds",
		Description: "List an app's uploaded builds (as TestFlight shows them), newest first, with version, build number, processing state, expiry, TestFlight states and the groups they are given to.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AppListInput) (*mcp.CallToolResult, ListBuildsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListBuildsOutput{}, err
		}
		page, err := c.ListBuilds(ctx, in.AppID, in.Limit)
		if err != nil {
			return nil, ListBuildsOutput{}, err
		}
		return nil, ListBuildsOutput{Builds: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_xcode_cloud_runs",
		Description: "List Xcode Cloud build runs, newest first, with workflow, branch, commit, status, issue counts and the builds they uploaded. Give app_id for all workflows or workflow_id for one. Use get_xcode_cloud_run on a run to see why it failed.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListRunsInput) (*mcp.CallToolResult, ListBuildRunsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListBuildRunsOutput{}, err
		}
		var page ascapi.Page[ascapi.BuildRun]
		switch {
		case in.WorkflowID != "" && in.AppID != "":
			err = errors.New("give app_id or workflow_id, not both")
		case in.WorkflowID != "":
			page, err = c.ListWorkflowBuildRuns(ctx, in.WorkflowID, in.Limit)
		case in.AppID != "":
			page, err = c.ListBuildRuns(ctx, in.AppID, in.Limit)
		default:
			err = errors.New("give app_id or workflow_id")
		}
		if err != nil {
			return nil, ListBuildRunsOutput{}, err
		}
		return nil, ListBuildRunsOutput{Runs: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_xcode_cloud_run",
		Description: "Show the actions of one Xcode Cloud build run (build, test, analyze, archive) with their errors, warnings and failed tests, up to 50 of each per action. If an action failed with no issues, read its logs with get_xcode_cloud_logs.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in BuildRunInput) (*mcp.CallToolResult, BuildRunOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, BuildRunOutput{}, err
		}
		actions, err := c.BuildRunActions(ctx, in.RunID)
		if err != nil {
			return nil, BuildRunOutput{}, err
		}
		return nil, BuildRunOutput{Actions: actions}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_customer_reviews",
		Description: "List an app's App Store customer reviews, newest first, with rating, title, text, territory and the developer's reply. Can list only one star rating.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListReviewsInput) (*mcp.CallToolResult, ListReviewsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListReviewsOutput{}, err
		}
		page, err := c.ListReviews(ctx, in.AppID, in.Rating, in.Limit)
		if err != nil {
			return nil, ListReviewsOutput{}, err
		}
		return nil, ListReviewsOutput{Reviews: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_xcode_cloud_workflows",
		Description: "List an app's Xcode Cloud workflows with their IDs and whether they are enabled. Pass a workflow ID to list_xcode_cloud_runs to see only its runs.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AppListInput) (*mcp.CallToolResult, ListWorkflowsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListWorkflowsOutput{}, err
		}
		page, err := c.ListWorkflows(ctx, in.AppID, in.Limit)
		if err != nil {
			return nil, ListWorkflowsOutput{}, err
		}
		return nil, ListWorkflowsOutput{Workflows: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_app_store_versions",
		Description: "List an app's App Store versions with their review and release state, release type, attached build and phased release progress.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AppListInput) (*mcp.CallToolResult, ListVersionsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListVersionsOutput{}, err
		}
		page, err := c.ListAppStoreVersions(ctx, in.AppID, in.Limit)
		if err != nil {
			return nil, ListVersionsOutput{}, err
		}
		return nil, ListVersionsOutput{Versions: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_review_submissions",
		Description: "List an app's submissions to App Review with their state, submission date and the version submitted.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AppListInput) (*mcp.CallToolResult, ListSubmissionsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListSubmissionsOutput{}, err
		}
		page, err := c.ListReviewSubmissions(ctx, in.AppID, in.Limit)
		if err != nil {
			return nil, ListSubmissionsOutput{}, err
		}
		return nil, ListSubmissionsOutput{Submissions: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_beta_groups",
		Description: "List an app's TestFlight groups: internal or external, public link, whether feedback is on.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AppListInput) (*mcp.CallToolResult, ListBetaGroupsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListBetaGroupsOutput{}, err
		}
		page, err := c.ListBetaGroups(ctx, in.AppID, in.Limit)
		if err != nil {
			return nil, ListBetaGroupsOutput{}, err
		}
		return nil, ListBetaGroupsOutput{Groups: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_testflight_feedback",
		Description: "List feedback testers sent from TestFlight, newest first: comments with screenshots (kind screenshot) or crash reports (kind crash), with device, OS and build. Use get_testflight_crash_log on a crash report for its log.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListFeedbackInput) (*mcp.CallToolResult, ListFeedbackOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ListFeedbackOutput{}, err
		}
		page, err := c.ListFeedback(ctx, in.AppID, ascapi.FeedbackKind(in.Kind), in.Limit)
		if err != nil {
			return nil, ListFeedbackOutput{}, err
		}
		return nil, ListFeedbackOutput{Feedback: page.Items, More: page.More}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_testflight_crash_log",
		Description: "Show the crash log of a TestFlight crash report (up to 64 KiB).",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CrashLogInput) (*mcp.CallToolResult, ascapi.CrashLog, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, ascapi.CrashLog{}, err
		}
		log, err := c.GetCrashLog(ctx, in.ReportID)
		if err != nil {
			return nil, ascapi.CrashLog{}, err
		}
		return nil, log, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_xcode_cloud_logs",
		Description: "Read the logs of one Xcode Cloud build action. Without file, lists the files in its log bundle; with file, returns the last 64 KiB of that file. Use it when get_xcode_cloud_run shows a failure with no errors.",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in LogsInput) (*mcp.CallToolResult, LogsOutput, error) {
		c, err := cfg.client()
		if err != nil {
			return nil, LogsOutput{}, err
		}
		if in.File == "" {
			files, err := c.ListLogFiles(ctx, in.ActionID)
			if err != nil {
				return nil, LogsOutput{}, err
			}
			return nil, LogsOutput{Files: files}, nil
		}
		log, err := c.ReadLogFile(ctx, in.ActionID, in.File)
		if err != nil {
			return nil, LogsOutput{}, err
		}
		return nil, LogsOutput{Log: &log}, nil
	})
}
