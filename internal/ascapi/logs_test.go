package ascapi

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func logZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// logServer serves the artifacts of act-1 and the zip behind its download URL.
func logServer(t *testing.T, downloadURL string, bundle []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Host == "asc.test" && r.URL.Path == "/v1/ciBuildActions/act-1/artifacts":
			_, _ = w.Write([]byte(`{"data":[
				{"type":"ciArtifacts","id":"a1","attributes":{"fileType":"RESULT_BUNDLE","fileName":"x.xcresult.zip","downloadUrl":"https://downloads.test/result"}},
				{"type":"ciArtifacts","id":"a2","attributes":{"fileType":"LOG_BUNDLE","fileName":"Build Logs.zip","downloadUrl":"` + downloadURL + `"}}]}`))
		case r.URL.Host == "downloads.test" && r.URL.Path == "/logs":
			if r.Header.Get("Authorization") != "" {
				t.Error("the API token was sent with the download")
			}
			_, _ = w.Write(bundle)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func TestListLogFiles(t *testing.T) {
	bundle := logZip(t, map[string]string{"small.log": "ok\n", "logs/xcodebuild.log": strings.Repeat("line\n", 100)})
	c, _ := newTestClient(t, logServer(t, "https://downloads.test/logs", bundle))

	files, err := c.ListLogFiles(context.Background(), "act-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != "logs/xcodebuild.log" || files[0].Size != 500 {
		t.Fatalf("files = %+v", files)
	}
}

func TestReadLogFileReturnsTheTail(t *testing.T) {
	long := strings.Repeat("noise noise noise\n", 10000) + "error: scheme Example not found\n"
	bundle := logZip(t, map[string]string{"xcodebuild.log": long, "short.log": "all of it\n"})
	c, _ := newTestClient(t, logServer(t, "https://downloads.test/logs", bundle))
	ctx := context.Background()

	log, err := c.ReadLogFile(ctx, "act-1", "xcodebuild.log")
	if err != nil {
		t.Fatal(err)
	}
	if !log.Truncated || log.Size != int64(len(long)) || len(log.Text) > maxLogTailBytes {
		t.Fatalf("truncated = %v, size = %d, len = %d", log.Truncated, log.Size, len(log.Text))
	}
	if !strings.HasSuffix(log.Text, "error: scheme Example not found\n") || !strings.HasPrefix(log.Text, "noise") {
		t.Fatalf("text does not start at a line or misses the end: %q...", log.Text[:40])
	}

	short, err := c.ReadLogFile(ctx, "act-1", "short.log")
	if err != nil {
		t.Fatal(err)
	}
	if short.Truncated || short.Text != "all of it\n" {
		t.Fatalf("short = %+v", short)
	}

	if _, err := c.ReadLogFile(ctx, "act-1", "missing.log"); err == nil {
		t.Fatal("a missing file was accepted")
	}
}

func TestLogDownloadMustBeHTTPS(t *testing.T) {
	c, _ := newTestClient(t, logServer(t, "http://downloads.test/logs", nil))
	if _, err := c.ListLogFiles(context.Background(), "act-1"); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("err = %v", err)
	}
}

func TestNoLogBundle(t *testing.T) {
	rt := newRoutes(t)
	rt.bodies["/v1/ciBuildActions/act-1/artifacts"] = `{"data":[]}`
	c, _ := newTestClient(t, rt.handle)
	if _, err := c.ListLogFiles(context.Background(), "act-1"); !errors.Is(err, ErrNoLogs) {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.ListLogFiles(context.Background(), "../x"); err == nil {
		t.Fatal("a bad action ID was accepted")
	}
}
