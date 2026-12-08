package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type loginResp struct {
	Success bool `json:"success"`
	Data    struct {
		AccessToken string `json:"access_token"`
	} `json:"data"`
}

func loginUser(client *http.Client, baseURL, email, password string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("login status %d for %s", resp.StatusCode, email)
	}

	var lr loginResp
	if err := json.NewDecoder(resp.Body).Decode(&lr); err != nil {
		return "", err
	}
	if lr.Data.AccessToken == "" {
		return "", fmt.Errorf("empty access token for %s", email)
	}
	return lr.Data.AccessToken, nil
}

func main() {
	baseURL := flag.String("base-url", "http://localhost:3000", "base URL API")
	n := flag.Int("n", 10, "jumlah peserta konkruen")
	categoryID := flag.Int("category", 1, "category_id target")
	mentorID := flag.Int("mentor", 1, "mentor_id target")
	password := flag.String("password", "DevSeed123!", "password peserta seed")
	flag.Parse()

	if *n <= 0 || *n > 60 {
		fmt.Fprintln(os.Stderr, "-n harus antara 1 sampai 60")
		os.Exit(1)
	}

	httpClient := &http.Client{Timeout: 10 * time.Second}
	tokens := make([]string, *n)
	for i := 0; i < *n; i++ {
		email := fmt.Sprintf("peserta%03d@mentora.test", i+1)
		tok, err := loginUser(httpClient, *baseURL, email, *password)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gagal login %s: %v\n", email, err)
			os.Exit(1)
		}
		tokens[i] = tok
	}

	var createdCount, fullCount, otherCount atomic.Int64
	var wg sync.WaitGroup
	start := time.Now()

	for i := 0; i < *n; i++ {
		wg.Add(1)
		go func(tok string) {
			defer wg.Done()
			payload, _ := json.Marshal(map[string]int{
				"category_id": *categoryID,
				"mentor_id":   *mentorID,
			})
			req, err := http.NewRequest(http.MethodPost, *baseURL+"/api/v1/enrollments", bytes.NewReader(payload))
			if err != nil {
				otherCount.Add(1)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tok)

			resp, err := httpClient.Do(req)
			if err != nil {
				otherCount.Add(1)
				return
			}
			defer resp.Body.Close()

			switch resp.StatusCode {
			case http.StatusCreated:
				createdCount.Add(1)
			case http.StatusConflict:
				fullCount.Add(1)
			default:
				otherCount.Add(1)
			}
		}(tokens[i])
	}

	wg.Wait()
	elapsed := time.Since(start)
	fmt.Printf("done in %s | 201=%d | 409=%d | other=%d\n",
		elapsed.Round(time.Millisecond), createdCount.Load(), fullCount.Load(), otherCount.Load())
}
