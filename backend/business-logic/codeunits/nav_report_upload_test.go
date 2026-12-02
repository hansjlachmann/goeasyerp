package codeunits

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
)

// uploadedForTest uploads content to the dialog for the field "file" of a pending input
// request and returns the upload's ID
func uploadedForTest(t *testing.T, d *fcodeunits.Dialog, content string) string {
	t.Helper()
	go d.RequestInput("Import", []fcodeunits.InputField{{Name: "file", Type: "upload", MaxSize: 1 << 20}})
	<-d.Events()
	upload, err := d.StartUpload("file", `C:\temp\Prisfil Å.csv`, int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.AppendUpload(upload.ID, 0, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	return upload.ID
}

// 903 sends a file uploaded in an "upload" field to the proxy (multipart: JobId, CompanyName,
// FileName, file) and gives the job its path, name and size instead of the contents
func TestNavReportRunnerSendsUploadsToProxy(t *testing.T) {
	var got struct{ jobID, company, fileName, partName, content string }
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/nav/upload" {
			http.NotFound(w, r)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		content, _ := io.ReadAll(file)
		got.jobID, got.company, got.fileName = r.FormValue("JobId"), r.FormValue("CompanyName"), r.FormValue("FileName")
		got.partName, got.content = header.Filename, string(content)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Path":"D:\\Import\\JOB1.csv"}`))
	}))
	defer proxy.Close()

	d := fcodeunits.OpenDialogWithID("", "nav-upload-test")
	defer d.Cancel()
	id := uploadedForTest(t, d, "item;price\n1000;12,50\n")

	runner := NewNavReportRunner(nil, "GAMMA Å", "").(*NavReportRunner)
	filter := map[string]interface{}{"file": id, "date": "2026-12-02"}
	fields := []fcodeunits.InputField{{Name: "file", Type: "upload"}, {Name: "date", Type: "date"}}
	fcodeunits.SetCurrentDialog(d)
	defer fcodeunits.ClearCurrentDialog()
	err := runner.sendUploadsToProxy(proxy.URL, "JOB1", fields, filter)
	if err != nil {
		t.Fatal(err)
	}
	if got.jobID != "JOB1" || got.company != "GAMMA Å" || got.fileName != "Prisfil Å.csv" || got.partName != "Prisfil Å.csv" || got.content != "item;price\n1000;12,50\n" {
		t.Errorf("the proxy got %+v", got)
	}
	if _, ok := filter["file"]; ok {
		t.Error("the upload's ID is still in the filter")
	}
	if filter["file_path"] != `D:\Import\JOB1.csv` || filter["file_name"] != "Prisfil Å.csv" || filter["file_size"] != int64(22) || filter["date"] != "2026-12-02" {
		t.Errorf("the filter: %v", filter)
	}
}

// A proxy that refuses the file: its details are the error
func TestNavReportRunnerUploadRefused(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(413)
		_, _ = w.Write([]byte(`{"error":"too large","details":"The file is too large for the import folder"}`))
	}))
	defer proxy.Close()

	d := fcodeunits.OpenDialogWithID("", "nav-upload-refused-test")
	defer d.Cancel()
	id := uploadedForTest(t, d, "x")
	runner := NewNavReportRunner(nil, "TEST", "").(*NavReportRunner)
	fcodeunits.SetCurrentDialog(d)
	defer fcodeunits.ClearCurrentDialog()
	err := runner.sendUploadsToProxy(proxy.URL, "JOB2", []fcodeunits.InputField{{Name: "file", Type: "upload"}}, map[string]interface{}{"file": id})
	if err == nil || err.Error() != "The file is too large for the import folder" {
		t.Errorf("error: %v", err)
	}
}

// The log shows the size of a "file" field's contents, not the contents
func TestInputJSONForLogLeavesOutFiles(t *testing.T) {
	content := strings.Repeat("QUJD", 1000)
	payload := map[string]interface{}{"reportId": 50123, "format": "NONE", "filter": map[string]interface{}{"file": content, "date": "2026-12-02"}}
	shown := inputJSONForLog(payload, []fcodeunits.InputField{{Name: "file", Type: "file"}, {Name: "date", Type: "date"}})
	if strings.Contains(shown, "QUJD") || !strings.Contains(shown, "<file, 4000 bytes base64>") || !strings.Contains(shown, "2026-12-02") {
		t.Errorf("the log line: %s", shown)
	}
	// the payload sent is unchanged
	data, _ := json.Marshal(payload)
	if !strings.Contains(string(data), content) {
		t.Error("the payload lost the file")
	}
}
