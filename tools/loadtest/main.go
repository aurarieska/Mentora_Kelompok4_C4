package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxResponseBody = 1 << 20

type resultKind int

const (
	resultCreated resultKind = iota
	resultCategoryFull
	resultAlreadyEnrolled
	resultOther
)

type requestResult struct {
	kind   resultKind
	detail string
}

type summary struct {
	TotalRequests        int            `json:"total_requests"`
	Created201           int            `json:"created_201"`
	CategoryFull         int            `json:"category_full"`
	AlreadyEnrolled      int            `json:"already_enrolled"`
	OtherErrors          int            `json:"other_errors"`
	QuotaCapacity        *int           `json:"quota_capacity,omitempty"`
	QuotaExpectationPass *bool          `json:"quota_expectation_pass,omitempty"`
	OtherDetails         map[string]int `json:"other_details"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	endpoint := flag.String("url", "http://localhost:8080/api/v1/enrollments", "enrollment endpoint URL")
	requestCount := flag.Int("n", 10, "total concurrent requests")
	categoryID := flag.Int("category", 0, "required category_id")
	mentorID := flag.Int("mentor", 0, "required mentor_id")
	quota := flag.Int("quota", -1, "preconfigured mentor capacity; reports/checks results only")
	tokensFile := flag.String("tokens-file", "", "file with one distinct access JWT per line")
	flag.Parse()

	if flag.NArg() != 0 {
		flag.Usage()
		return errors.New("unexpected positional arguments")
	}
	if *requestCount < 1 {
		flag.Usage()
		return errors.New("-n must be greater than zero")
	}
	if *categoryID < 1 {
		flag.Usage()
		return errors.New("-category must be provided and greater than zero")
	}
	if *mentorID < 1 {
		flag.Usage()
		return errors.New("-mentor must be provided and greater than zero")
	}
	if *quota != -1 && *quota < 1 {
		flag.Usage()
		return errors.New("-quota must be greater than zero when provided")
	}
	if *tokensFile == "" {
		flag.Usage()
		return errors.New("-tokens-file is required")
	}

	parsedEndpoint, err := url.ParseRequestURI(*endpoint)
	if err != nil || (parsedEndpoint.Scheme != "http" && parsedEndpoint.Scheme != "https") || parsedEndpoint.Host == "" {
		return errors.New("-url must be an absolute HTTP or HTTPS URL")
	}

	tokens, err := readTokens(*tokensFile, *requestCount)
	if err != nil {
		return err
	}

	payload, err := json.Marshal(struct {
		CategoryID int `json:"category_id"`
		MentorID   int `json:"mentor_id"`
	}{
		CategoryID: *categoryID,
		MentorID:   *mentorID,
	})
	if err != nil {
		return fmt.Errorf("encode enrollment payload: %w", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	start := make(chan struct{})
	results := make(chan requestResult, *requestCount)
	var wg sync.WaitGroup

	for _, token := range tokens {
		wg.Add(1)
		go func(accessToken string) {
			defer wg.Done()
			<-start
			results <- sendEnrollment(client, *endpoint, payload, accessToken)
		}(token)
	}
	close(start)

	go func() {
		wg.Wait()
		close(results)
	}()

	out := summary{
		TotalRequests: *requestCount,
		OtherDetails:  make(map[string]int),
	}
	for result := range results {
		switch result.kind {
		case resultCreated:
			out.Created201++
		case resultCategoryFull:
			out.CategoryFull++
		case resultAlreadyEnrolled:
			out.AlreadyEnrolled++
		case resultOther:
			out.OtherErrors++
			out.OtherDetails[result.detail]++
		}
	}

	if *quota > 0 {
		capacity := *quota
		out.QuotaCapacity = &capacity

		expectedCreated := capacity
		if expectedCreated > *requestCount {
			expectedCreated = *requestCount
		}
		expectedFull := *requestCount - expectedCreated
		match := out.Created201 == expectedCreated &&
			out.CategoryFull == expectedFull &&
			out.AlreadyEnrolled == 0 &&
			out.OtherErrors == 0
		out.QuotaExpectationPass = &match
	}

	classified := out.Created201 + out.CategoryFull + out.AlreadyEnrolled + out.OtherErrors
	if classified != out.TotalRequests {
		return fmt.Errorf("internal result accounting mismatch: classified=%d total=%d", classified, out.TotalRequests)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		return fmt.Errorf("write load test summary: %w", err)
	}
	if out.AlreadyEnrolled > 0 || out.OtherErrors > 0 || (out.QuotaExpectationPass != nil && !*out.QuotaExpectationPass) {
		return errors.New("load test results did not match the configured expectations")
	}
	return nil
}

func readTokens(path string, expected int) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open token file: %w", err)
	}

	scanner := bufio.NewScanner(file)
	tokens := make([]string, 0, expected)
	seenParticipants := make(map[int]struct{}, expected)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		token := strings.TrimSpace(scanner.Text())
		if token == "" {
			continue
		}
		userID, err := tokenUserID(token)
		if err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("token file contains an invalid access JWT at line %d", lineNumber)
		}
		if _, exists := seenParticipants[userID]; exists {
			_ = file.Close()
			return nil, fmt.Errorf("token file contains multiple tokens for one participant at line %d", lineNumber)
		}
		seenParticipants[userID] = struct{}{}
		tokens = append(tokens, token)
	}
	scanErr := scanner.Err()
	closeErr := file.Close()
	if scanErr != nil {
		return nil, fmt.Errorf("read token file: %w", scanErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close token file: %w", closeErr)
	}
	if len(tokens) != expected {
		return nil, fmt.Errorf("token file has %d non-empty tokens; -n requires exactly %d", len(tokens), expected)
	}
	return tokens, nil
}

func tokenUserID(token string) (int, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, errors.New("invalid JWT format")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, err
	}

	var claims struct {
		UserID int `json:"uid"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0, err
	}
	if claims.UserID < 1 {
		return 0, errors.New("invalid JWT user ID")
	}
	return claims.UserID, nil
}

func sendEnrollment(client *http.Client, endpoint string, payload []byte, token string) requestResult {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return requestResult{kind: resultOther, detail: "request_error=invalid_request"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return requestResult{kind: resultOther, detail: "request_error=transport"}
	}
	if resp.StatusCode == http.StatusCreated {
		_ = resp.Body.Close()
		return requestResult{kind: resultCreated}
	}

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return requestResult{kind: resultOther, detail: fmt.Sprintf("status=%d response_read_error", resp.StatusCode)}
	}
	if closeErr != nil {
		return requestResult{kind: resultOther, detail: fmt.Sprintf("status=%d response_close_error", resp.StatusCode)}
	}
	if len(body) > maxResponseBody {
		return requestResult{kind: resultOther, detail: fmt.Sprintf("status=%d response_too_large", resp.StatusCode)}
	}

	var response struct {
		Code string `json:"code"`
	}
	if len(body) > 0 {
		_ = json.Unmarshal(body, &response)
	}

	if resp.StatusCode == http.StatusConflict {
		switch response.Code {
		case "CATEGORY_FULL":
			return requestResult{kind: resultCategoryFull}
		case "ALREADY_ENROLLED_IN_CATEGORY":
			return requestResult{kind: resultAlreadyEnrolled}
		}
	}

	detail := "status=" + strconv.Itoa(resp.StatusCode)
	if response.Code != "" {
		detail += " code=" + response.Code
	} else {
		detail += " code=missing_or_invalid"
	}
	return requestResult{kind: resultOther, detail: detail}
}
