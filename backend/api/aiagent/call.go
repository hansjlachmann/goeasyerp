package aiagent

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/api/middleware"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	"github.com/valyala/fasthttp"
)

// apiResult is the answer of an API call the engine made for the agent
type apiResult struct {
	Status   int
	Body     []byte
	Question string   // a trigger's question (409 with X-App-Question): nothing was saved
	Notes    []string // the notes of the request (X-App-Notes)
}

// ok: the call succeeded (2xx)
func (r apiResult) ok() bool { return r.Status >= 200 && r.Status < 300 }

// envelope: the API's answer {"success", "data", "error"}
type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   string          `json:"error"`
}

// errorText: the API's error message of a refused call
func (r apiResult) errorText() string {
	var e envelope
	if json.Unmarshal(r.Body, &e) == nil && e.Error != "" {
		return e.Error
	}
	text := strings.TrimSpace(string(r.Body))
	if text == "" {
		text = "HTTP " + strconv.Itoa(r.Status)
	}
	return text
}

// data: the answer's data
func (r apiResult) data() json.RawMessage {
	var e envelope
	if json.Unmarshal(r.Body, &e) == nil {
		return e.Data
	}
	return nil
}

// call sends one request through the API router in the server itself, as the agent: the
// request carries the agent's session as a user value (middleware.AIAgentSessionKey), which only
// Go code can set. No network, no cookie, no token; every middleware (permissions, questions,
// notes, security events) works as for a request from the browser. The engine builds the path
// itself; answers are the trigger questions answered so far.
func (e *Engine) call(sess *session.Session, method, path string, query url.Values, body any, answers []bool) (apiResult, error) {
	uri := path
	if len(query) > 0 {
		uri += "?" + query.Encode()
	}
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return apiResult{}, err
		}
	}
	return e.send(sess, method, uri, data, "application/json", answers), nil
}

// callRaw sends a body of its own content type (a multipart form: an attachment)
func (e *Engine) callRaw(sess *session.Session, method, path string, body []byte, contentType string) (apiResult, error) {
	return e.send(sess, method, path, body, contentType, nil), nil
}

// send is one request through the router, with the agent's session
func (e *Engine) send(sess *session.Session, method, uri string, body []byte, contentType string, answers []bool) apiResult {
	var req fasthttp.Request
	req.SetRequestURI(uri)
	req.Header.SetMethod(method)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", sess.GetLanguage())
	if body != nil {
		req.SetBody(body)
		req.Header.SetContentType(contentType)
	}
	if len(answers) > 0 {
		texts := make([]string, len(answers))
		for i, answer := range answers {
			texts[i] = "0"
			if answer {
				texts[i] = "1"
			}
		}
		req.Header.Set(middleware.AnswersHeader, strings.Join(texts, ","))
	}
	var ctx fasthttp.RequestCtx
	ctx.Init(&req, nil, nil)
	ctx.SetUserValue(middleware.AIAgentSessionKey, sess)
	e.handlerOnce.Do(func() { e.handler = e.newHandler() })
	e.handler(&ctx)
	result := apiResult{Status: ctx.Response.StatusCode(), Body: append([]byte(nil), ctx.Response.Body()...)}
	question := string(ctx.Response.Header.Peek(middleware.QuestionHeader))
	if question != "" {
		unescaped, err := url.QueryUnescape(question)
		if err == nil {
			question = unescaped
		}
		result.Question = question
	}
	notes := string(ctx.Response.Header.Peek(middleware.NotesHeader))
	if notes != "" {
		unescaped, err := url.QueryUnescape(notes)
		if err == nil {
			_ = json.Unmarshal([]byte(unescaped), &result.Notes)
		}
	}
	return result
}
