package handlers

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
)

// uploadRequest sends a request to the job endpoints and returns the status and the answer's data
func uploadRequest(t *testing.T, app *fiber.App, method, path, contentType, body string) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var answer struct {
		Data map[string]interface{} `json:"data"`
	}
	_ = json.Unmarshal(raw, &answer)
	return resp.StatusCode, answer.Data
}

// A file for an input field of type "upload" arrives in pieces, in order, within the field's
// size; the routine reads it by the upload's ID (the field's value), and it is deleted when the
// job ends
func TestUploadToJob(t *testing.T) {
	d := fcodeunits.OpenDialogWithID("", "upload-job-test")
	d.SetOwner("HANS", "TEST")
	t.Cleanup(func() { d.Cancel() })
	app := jobOwnerApp("HANS", "TEST")

	// no input request asks for a file yet
	if status, _ := uploadRequest(t, app, "POST", "/api/jobs/upload-job-test/uploads", "application/json", `{"field":"file","name":"p.csv","size":10}`); status != 400 {
		t.Fatalf("an upload nobody asked for: %d", status)
	}

	answer := make(chan map[string]string, 1)
	go func() {
		answer <- d.RequestInput("Import", []fcodeunits.InputField{
			{Name: "file", Type: "upload", Accept: ".csv", MaxSize: 10},
			{Name: "note", Type: "text"},
		})
	}()
	ev := <-d.Events()
	fields := ev.Data["fields"].([]fcodeunits.InputField)
	if fields[0].UploadJob != "upload-job-test" || fields[0].MaxSize != 10 || fields[1].UploadJob != "" {
		t.Fatalf("the fields sent: %+v", fields)
	}

	for _, c := range []struct{ name, body string }{
		{"too large", `{"field":"file","name":"p.csv","size":11}`},
		{"a field that is no upload", `{"field":"note","name":"p.csv","size":5}`},
	} {
		if status, _ := uploadRequest(t, app, "POST", "/api/jobs/upload-job-test/uploads", "application/json", c.body); status < 400 {
			t.Errorf("%s: accepted (%d)", c.name, status)
		}
	}

	status, data := uploadRequest(t, app, "POST", "/api/jobs/upload-job-test/uploads", "application/json", `{"field":"file","name":"C:\\Users\\x\\pri\u0001ces.csv","size":10}`)
	if status != 200 {
		t.Fatalf("start: %d", status)
	}
	id := data["upload_id"].(string)
	put := func(offset, body string) (int, map[string]interface{}) {
		return uploadRequest(t, app, "PUT", "/api/jobs/upload-job-test/uploads/"+id+"?offset="+offset, "application/octet-stream", body)
	}
	if status, data := put("0", "abcd"); status != 200 || data["received"].(float64) != 4 {
		t.Fatalf("first piece: %d %v", status, data)
	}
	if status, _ := put("0", "abcd"); status != 409 {
		t.Errorf("a piece sent again: %d", status)
	}
	if status, _ := put("4", "efghijk"); status != 413 {
		t.Errorf("past the announced size: %d", status)
	}
	if _, err := d.UploadedFile(id); err == nil {
		t.Error("an incomplete upload can be read")
	}
	if status, _ := put("4", "efghij"); status != 200 {
		t.Fatalf("last piece: %d", status)
	}
	if status, _ := uploadRequest(t, jobOwnerApp("KARI", "TEST"), "PUT", "/api/jobs/upload-job-test/uploads/"+id+"?offset=10", "application/octet-stream", "x"); status != 404 {
		t.Errorf("another user: %d", status)
	}

	d.RespondToInput(ev.ConfirmID, map[string]string{"file": id})
	values := <-answer
	upload, err := d.UploadedFile(values["file"])
	if err != nil {
		t.Fatal(err)
	}
	if upload.Name != "prices.csv" || upload.Size != 10 {
		t.Errorf("the upload: %q %d", upload.Name, upload.Size)
	}
	f, err := upload.Open()
	if err != nil {
		t.Fatal(err)
	}
	content, _ := io.ReadAll(f)
	f.Close()
	if string(content) != "abcdefghij" {
		t.Errorf("the file: %q", content)
	}
	path := f.(*os.File).Name()

	// the job ends: the file goes with it
	d.Cancel()
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, err := os.Stat(path)
		if os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the uploaded file was kept after the job ended")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
