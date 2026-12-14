package ascapi

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"time"
)

const (
	// maxLogBundleBytes caps the log bundle download held in memory.
	maxLogBundleBytes = 100 << 20
	// maxLogTailBytes is how much of the end of a log file ReadLogFile
	// returns.
	maxLogTailBytes = 64 << 10
	// downloadTimeout bounds one log bundle download.
	downloadTimeout = 5 * time.Minute
)

// ErrNoLogs means the action has no log bundle (yet).
var ErrNoLogs = errors.New("this action has no log bundle: it may still be running, or it never started")

// LogFile is a file in an action's log bundle.
type LogFile struct {
	Name string `json:"name"`
	Size uint64 `json:"size"`
}

// LogText is the end of one log file.
type LogText struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Text string `json:"text"`
	// Truncated is true when only the last 64 KiB are returned.
	Truncated bool `json:"truncated,omitempty"`
}

// ListLogFiles returns the files in the log bundle of an Xcode Cloud build
// action, largest first.
func (c *Client) ListLogFiles(ctx context.Context, actionID string) ([]LogFile, error) {
	zr, err := c.logBundle(ctx, actionID)
	if err != nil {
		return nil, err
	}
	files := make([]LogFile, 0, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		files = append(files, LogFile{Name: f.Name, Size: f.UncompressedSize64})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Size > files[j].Size })
	return files, nil
}

// ReadLogFile returns the last 64 KiB of one file in the log bundle of an
// Xcode Cloud build action. Errors are usually at the end.
func (c *Client) ReadLogFile(ctx context.Context, actionID, name string) (LogText, error) {
	zr, err := c.logBundle(ctx, actionID)
	if err != nil {
		return LogText{}, err
	}
	for _, f := range zr.File {
		if f.Name != name || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return LogText{}, err
		}
		defer func() { _ = rc.Close() }()
		tail, n, err := readTail(rc, maxLogTailBytes)
		if err != nil {
			return LogText{}, fmt.Errorf("reading %s: %w", name, err)
		}
		out := LogText{Name: name, Size: n, Text: string(tail)}
		if n > int64(len(tail)) {
			out.Truncated = true
			// Start at a line boundary rather than mid-line or mid-rune.
			if i := bytes.IndexByte(tail, '\n'); i >= 0 {
				out.Text = string(tail[i+1:])
			}
		}
		return out, nil
	}
	return LogText{}, fmt.Errorf("no file %q in the log bundle; get_xcode_cloud_logs without file lists them", name)
}

// readTail reads r to the end and returns its last max bytes and its total
// length.
func readTail(r io.Reader, max int) ([]byte, int64, error) {
	buf := make([]byte, 0, 2*max)
	chunk := make([]byte, 32<<10)
	var total int64
	for {
		n, err := r.Read(chunk)
		total += int64(n)
		buf = append(buf, chunk[:n]...)
		if len(buf) > 2*max {
			buf = append(buf[:0], buf[len(buf)-max:]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
	}
	if len(buf) > max {
		buf = buf[len(buf)-max:]
	}
	return buf, total, nil
}

// logBundle downloads and opens the log bundle of a build action.
func (c *Client) logBundle(ctx context.Context, actionID string) (*zip.Reader, error) {
	if err := checkID("build action ID", actionID); err != nil {
		return nil, err
	}
	query := url.Values{
		"limit":               {fmt.Sprint(MaxLimit)},
		"fields[ciArtifacts]": {"fileType,fileName,downloadUrl"},
	}
	doc, err := getList[struct {
		FileType    string `json:"fileType"`
		FileName    string `json:"fileName"`
		DownloadURL string `json:"downloadUrl"`
	}](ctx, c, "/v1/ciBuildActions/"+actionID+"/artifacts", query)
	if err != nil {
		return nil, err
	}
	for _, r := range doc.Data {
		if r.Attributes.FileType != "LOG_BUNDLE" || r.Attributes.DownloadURL == "" {
			continue
		}
		data, err := c.download(ctx, r.Attributes.DownloadURL)
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %w", r.Attributes.FileName, err)
		}
		return zip.NewReader(bytes.NewReader(data), int64(len(data)))
	}
	return nil, ErrNoLogs
}

// download fetches a pre-signed artifact URL. The URL carries its own
// authorization, so the API token is not sent.
func (c *Client) download(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("refusing a download URL that is not https: %q", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	// The API client's 30s timeout is too short for a bundle of up to
	// 100 MiB, so downloads get their own.
	dl := *c.HTTP
	dl.Timeout = downloadTimeout
	resp, err := dl.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("download failed: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLogBundleBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxLogBundleBytes {
		return nil, fmt.Errorf("log bundle is larger than %d MiB", maxLogBundleBytes>>20)
	}
	return data, nil
}
