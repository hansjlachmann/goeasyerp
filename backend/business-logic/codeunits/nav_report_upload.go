package codeunits

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
)

// Files for the report proxy (routine 903): an input field of type "upload" in the job's
// Parameter takes a file the user uploads to the job; before the job starts, 903 sends it to
// the proxy (POST /api/nav/upload, multipart: JobId, CompanyName, FileName, file), which keeps
// it where the job can read it and answers its path. The job's filter then has, for a field
// named "file": file_path (the proxy's answer), file_name and file_size — not the contents.

// UploadToProxyResponse is the proxy's answer to an upload
type UploadToProxyResponse struct {
	Path    string `json:"Path"`
	Error   string `json:"error"`
	Details string `json:"details"`
}

// sendUploadsToProxy sends the files of the upload fields to the proxy and puts their path,
// name and size into the filter in place of the upload's ID
func (c *NavReportRunner) sendUploadsToProxy(baseURL, jobID string, fields []fcodeunits.InputField, filter map[string]interface{}) error {
	for _, field := range fields {
		if field.Type != "upload" {
			continue
		}
		value, _ := filter[field.Name].(string)
		delete(filter, field.Name)
		if value == "" {
			continue // not required and no file picked
		}
		upload, err := fcodeunits.UploadedFile(value)
		if err != nil {
			return err
		}
		path, err := c.uploadToProxy(baseURL, jobID, upload)
		if err != nil {
			return err
		}
		filter[field.Name+"_path"] = path
		filter[field.Name+"_name"] = upload.Name
		filter[field.Name+"_size"] = upload.Size
	}
	return nil
}

// uploadToProxy streams an uploaded file to the proxy's upload endpoint and returns the path
// the proxy kept it under
func (c *NavReportRunner) uploadToProxy(baseURL, jobID string, upload *fcodeunits.Upload) (string, error) {
	file, err := upload.Open()
	if err != nil {
		return "", err
	}
	defer file.Close()

	dialog := fcodeunits.GetCurrentDialog()
	lang := fcodeunits.CurrentLanguage()
	text := i18n.GetInstance().Message("CU_REPORT_UPLOADING", lang)
	progress := func(sent int64) {
		if dialog == nil {
			return
		}
		percent := 100
		if upload.Size > 0 {
			percent = int(sent * 100 / upload.Size)
		}
		dialog.UpdateWithMessage(1, percent, system.StrSubstNo(text, upload.Name, percent))
	}
	progress(0)

	// The multipart body is written while it is sent: the file is never read into memory
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		err := writeUploadForm(form, jobID, c.company, upload, file, progress)
		if err == nil {
			err = form.Close()
		}
		writer.CloseWithError(err)
	}()

	url := baseURL + "/api/nav/upload"
	log.Printf("[NavReportRunner] POST %s: %s, %d bytes (job %s)", url, upload.Name, upload.Size, jobID)
	request, err := http.NewRequest(http.MethodPost, url, reader)
	if err != nil {
		reader.Close()
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := c.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("file upload to the NAV service failed: %w", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	log.Printf("[NavReportRunner] Upload response (status %d): %s", response.StatusCode, string(body))

	var answer UploadToProxyResponse
	parseErr := json.Unmarshal(body, &answer)
	if response.StatusCode >= 400 {
		if parseErr == nil && answer.Details != "" {
			return "", fmt.Errorf("%s", answer.Details)
		}
		if parseErr == nil && answer.Error != "" {
			return "", fmt.Errorf("%s", answer.Error)
		}
		return "", fmt.Errorf("file upload: NAV service returned status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	if parseErr != nil || strings.TrimSpace(answer.Path) == "" {
		return "", fmt.Errorf("file upload: the NAV service did not answer the file's path: %s", strings.TrimSpace(string(body)))
	}
	progress(upload.Size)
	return answer.Path, nil
}

// writeUploadForm writes the upload's form: the job, the company, the file's name and the file
func writeUploadForm(form *multipart.Writer, jobID, company string, upload *fcodeunits.Upload, file io.Reader, progress func(sent int64)) error {
	for _, field := range [][2]string{{"JobId", jobID}, {"CompanyName", company}, {"FileName", upload.Name}} {
		err := form.WriteField(field[0], field[1])
		if err != nil {
			return err
		}
	}
	part, err := form.CreateFormFile("file", upload.Name)
	if err != nil {
		return err
	}
	buffer := make([]byte, 256<<10)
	var sent int64
	lastPercent := -1
	for {
		n, readErr := file.Read(buffer)
		if n > 0 {
			_, err = part.Write(buffer[:n])
			if err != nil {
				return err
			}
			sent += int64(n)
			percent := 0
			if upload.Size > 0 {
				percent = int(sent * 100 / upload.Size)
			}
			if percent != lastPercent {
				lastPercent = percent
				progress(sent)
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

// inputJSONForLog is the job's InputJson as the log shows it: the contents of "file" fields
// (base64) replaced by their size
func inputJSONForLog(payload map[string]interface{}, fields []fcodeunits.InputField) string {
	filter, _ := payload["filter"].(map[string]interface{})
	shown := make(map[string]interface{}, len(payload))
	for k, v := range payload {
		shown[k] = v
	}
	if filter != nil {
		shownFilter := make(map[string]interface{}, len(filter))
		for k, v := range filter {
			shownFilter[k] = v
		}
		for _, field := range fields {
			if field.Type != "file" {
				continue
			}
			value, ok := shownFilter[field.Name].(string)
			if ok {
				shownFilter[field.Name] = fmt.Sprintf("<file, %d bytes base64>", len(value))
			}
		}
		shown["filter"] = shownFilter
	}
	var data strings.Builder
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(shown)
	return strings.TrimSpace(data.String())
}
