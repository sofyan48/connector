package eventai

/*
	client.go

	The requests to the AI server. It can be any server with the chat completions API
	of OpenAI, such as OpenAI, OpenRouter, Ollama or vLLM. They differ in the optional
	parameters they accept, so only the common ones are used.
*/

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const (
	maxResponse     = 4 << 20 //Bytes
	maxErrorMessage = 200     //Characters of an error message of the server
)

// unusableError is an answer that is not a Result
type unusableError struct {
	reason string
	answer string //Only for the log
}

func (e *unusableError) Error() string {
	return "the model did not give a usable answer (" + e.reason + "), try again or use another model"
}

// shorten limits text of the server to one line of the given number of characters
func shorten(text string, limit int) string {
	characters := []rune(strings.Join(strings.Fields(text), " "))
	if len(characters) > limit {
		return string(characters[:limit]) + "..."
	}
	return string(characters)
}

type tokenUsage struct {
	Input  int64 `json:"prompt_tokens"`
	Output int64 `json:"completion_tokens"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	ResponseFormat any           `json:"response_format,omitempty"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Usage tokenUsage `json:"usage"`
}

// statusError is an answer of the server with an error status
type statusError struct {
	status  int
	code    string
	message string
}

func (e *statusError) Error() string {
	switch {
	case e.status == http.StatusUnauthorized:
		return "the API key is missing or not valid"
	case e.status == http.StatusPaymentRequired, e.code == "insufficient_quota":
		return "the account of the API key has no credits left"
	case e.status == http.StatusForbidden:
		return "the API key has no permission for this"
	case e.status == http.StatusTooManyRequests:
		return "the rate limit of the API key is reached, try again later"
	case e.status >= 500:
		return fmt.Sprintf("the AI server has a problem at the moment (status %d)", e.status)
	case e.status < 400:
		return "the AI server redirects to another address, enter that one as base URL"
	}
	text := fmt.Sprintf("the AI server refused the request (status %d)", e.status)
	if e.status == http.StatusNotFound {
		text = "the base URL or the model does not exist (status 404)"
	}
	if e.message != "" {
		text += ": " + e.message
	}
	return text
}

// normalizeBaseURL validates the address up to the version, such as https://api.openai.com/v1
func normalizeBaseURL(address string) (string, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	address = strings.TrimSuffix(address, "/chat/completions")
	target, err := url.Parse(address)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" {
		return "", errors.New("the base URL must be a http:// or https:// URL, such as " + DefaultBaseURL)
	}
	if target.User != nil || target.RawQuery != "" || target.Fragment != "" {
		return "", errors.New("the base URL must not contain a username, query or fragment")
	}
	return address, nil
}

// checkAccess sends a short message, as not every server has another way to check the key and the model
func (m *Manager) checkAccess(ctx context.Context, settings Settings) error {
	_, err := m.send(ctx, settings, chatRequest{
		Model:    settings.Model,
		Messages: []chatMessage{{"user", "Answer only with OK."}},
	})
	return err
}

// ask sends the described event to the model
func (m *Manager) ask(ctx context.Context, settings Settings, event string) (Result, tokenUsage, error) {
	schema, _ := json.Marshal(resultSchema)
	request := chatRequest{
		Model: settings.Model,
		Messages: []chatMessage{
			//The form is also described here, for servers that ignore response_format
			{"system", systemPrompt + "\n\nWrite summary, evidence and steps in " + settings.Language +
				".\n\nAnswer only with a JSON object that matches this JSON schema:\n" + string(schema)},
			{"user", event},
		},
		ResponseFormat: map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "analysis", "strict": true, "schema": resultSchema},
		},
	}
	response, err := m.send(ctx, settings, request)
	var refused *statusError
	if errors.As(err, &refused) && (refused.status == http.StatusBadRequest || refused.status == http.StatusUnprocessableEntity) {
		//Some servers do not know JSON schemas
		request.ResponseFormat = nil
		response, err = m.send(ctx, settings, request)
	}
	if err != nil {
		return Result{}, tokenUsage{}, err
	}

	choice := response.Choices[0]
	switch {
	case choice.Message.Refusal != "" || choice.FinishReason == "content_filter":
		return Result{}, response.Usage, errors.New("the model declined to analyze this event")
	case choice.FinishReason == "length":
		return Result{}, response.Usage, errors.New("the answer of the model was cut off, as it was too long")
	}
	result, err := parseResult(choice.Message.Content)
	result.Model = response.Model
	if result.Model == "" {
		result.Model = settings.Model
	}
	return result, response.Usage, err
}

// send returns a response with at least one choice
func (m *Manager) send(ctx context.Context, settings Settings, body chatRequest) (*chatResponse, error) {
	content, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, settings.BaseURL+"/chat/completions", bytes.NewReader(content))
	if err != nil {
		return nil, errors.New("the base URL is not valid")
	}
	request.Header.Set("Content-Type", "application/json")
	if settings.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+settings.APIKey)
	}
	response, err := m.http.Do(request)
	if err != nil {
		return nil, explainConnection(err)
	}
	defer response.Body.Close()
	content, err = io.ReadAll(io.LimitReader(response.Body, maxResponse))
	if err != nil {
		return nil, explainConnection(err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, readError(response.StatusCode, content)
	}
	result := &chatResponse{}
	if json.Unmarshal(content, result) != nil || len(result.Choices) == 0 {
		return nil, errors.New("the base URL does not lead to an API that is compatible with OpenAI")
	}
	return result, nil
}

func readError(status int, content []byte) error {
	answer := struct {
		Error struct {
			Message string `json:"message"`
			Code    any    `json:"code"` //A number on some servers
		} `json:"error"`
	}{}
	json.Unmarshal(content, &answer) //Other formats are only reported with their status
	code, _ := answer.Error.Code.(string)
	return &statusError{status, code, shorten(answer.Error.Message, maxErrorMessage)}
}

func explainConnection(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("the AI server took too long to answer")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("the analysis was cancelled")
	}
	return errors.New("the AI server cannot be reached from this server")
}

// parseResult validates the answer, as it is influenced by the text of the client
func parseResult(text string) (Result, error) {
	unusable := func(reason string) (Result, error) {
		return Result{}, &unusableError{reason, text}
	}
	if strings.TrimSpace(text) == "" {
		return unusable("it is empty")
	}
	//Some models write their thoughts before the JSON, or put it into a code block
	if index := strings.LastIndex(text, "</think>"); index >= 0 {
		text = text[index:]
	}
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return unusable("it is not JSON")
	}
	answer := struct {
		Verdict  string   `json:"verdict"`
		Outcome  string   `json:"outcome"`
		Summary  string   `json:"summary"`
		Evidence []string `json:"evidence"`
		Steps    []string `json:"steps"`
	}{}
	switch err := json.Unmarshal([]byte(text[start:end+1]), &answer); {
	case err != nil:
		return unusable("its JSON is not valid")
	case !slices.Contains(verdicts, answer.Verdict):
		return unusable("its verdict is unknown")
	case !slices.Contains(outcomes, answer.Outcome):
		return unusable("its outcome is unknown")
	case strings.TrimSpace(answer.Summary) == "":
		return unusable("it has no summary")
	}
	return Result{
		Verdict:  answer.Verdict,
		Outcome:  answer.Outcome,
		Summary:  answer.Summary,
		Evidence: answer.Evidence[:min(len(answer.Evidence), maxItems)],
		Steps:    answer.Steps[:min(len(answer.Steps), maxItems)],
	}, nil
}
