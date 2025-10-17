package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/avast/retry-go"
	"github.com/gocarina/gocsv"
	"github.com/schollz/progressbar/v3"
	"github.com/sourcegraph/conc/pool"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/indexing/v3"
	"google.golang.org/api/option"
)

const (
	maxConcurrentRequests = 10
	maxRetries            = 3
	retryDelay            = time.Second
	inputCSV              = "urls.csv"
	outputCSV             = "success.csv"
	credentialsFile       = "keys.json"
	dailyQuotaLimit       = 200
)

var (
	ErrRateLimitExceeded = errors.New("rate limit exceeded")
)

type URLRecord struct {
	URL string `csv:"url"`
}

type SubmissionStats struct {
	successCount int32
	failedCount  int32
	rateLimited  int32
}

func main() {
	fmt.Println("🚀 Google Indexing API Submitter\n")

	// Load URLs to process
	allURLs, err := loadURLsFromCSV(inputCSV)
	if err != nil {
		fmt.Printf("❌ Error loading URLs: %v\n", err)
		return
	}

	// Filter out already successful URLs
	pendingURLs := filterPendingURLs(allURLs, outputCSV)
	printStats(len(allURLs), len(pendingURLs))

	if len(pendingURLs) == 0 {
		fmt.Println("\n🎉 All URLs already submitted successfully!")
		return
	}

	// Initialize Google Indexing API
	service, err := initializeIndexingService(credentialsFile)
	if err != nil {
		fmt.Printf("❌ Authentication failed: %v\n", err)
		return
	}
	fmt.Println("✅ Authenticated successfully\n")

	// Submit URLs
	stats := submitURLs(service, pendingURLs)

	// Print final summary
	printFinalSummary(stats, len(pendingURLs))
}

func loadURLsFromCSV(filename string) ([]URLRecord, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("cannot open file: %w", err)
	}
	defer file.Close()

	var urls []URLRecord
	if err := gocsv.UnmarshalFile(file, &urls); err != nil {
		return nil, fmt.Errorf("cannot parse CSV: %w", err)
	}

	return urls, nil
}

func loadSuccessfulURLs(filename string) map[string]bool {
	urlMap := make(map[string]bool)

	file, err := os.Open(filename)
	if err != nil {
		return urlMap // File doesn't exist yet
	}
	defer file.Close()

	var urls []URLRecord
	if err := gocsv.UnmarshalFile(file, &urls); err == nil {
		for _, u := range urls {
			urlMap[u.URL] = true
		}
	}

	return urlMap
}

func filterPendingURLs(allURLs []URLRecord, successFile string) []URLRecord {
	successfulURLs := loadSuccessfulURLs(successFile)
	pending := []URLRecord{}

	for _, urlRecord := range allURLs {
		if !successfulURLs[urlRecord.URL] {
			pending = append(pending, urlRecord)
		}
	}

	return pending
}

func initializeIndexingService(keyFile string) (*indexing.Service, error) {
	ctx := context.Background()

	credentials, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read credentials file: %w", err)
	}

	creds, err := google.CredentialsFromJSON(ctx, credentials, indexing.IndexingScope)
	if err != nil {
		return nil, fmt.Errorf("invalid credentials: %w", err)
	}

	service, err := indexing.NewService(ctx, option.WithCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("cannot create service: %w", err)
	}

	return service, nil
}

func submitURLs(service *indexing.Service, urls []URLRecord) *SubmissionStats {
	stats := &SubmissionStats{}
	progressBar := progressbar.Default(int64(len(urls)), "Submitting URLs")
	workerPool := pool.New().WithMaxGoroutines(maxConcurrentRequests)

	var (
		successList     []URLRecord
		successListLock sync.Mutex
		rateLimitHit    atomic.Bool
		rateLimitOnce   sync.Once
	)

	for _, urlRecord := range urls {
		// Check if rate limit already hit
		if rateLimitHit.Load() {
			progressBar.Add(1)
			continue
		}

		url := urlRecord.URL
		workerPool.Go(func() {
			// Skip if rate limit already hit by another goroutine
			if rateLimitHit.Load() {
				progressBar.Add(1)
				return
			}

			err := submitSingleURL(service, url)

			if err != nil {
				if isRateLimitError(err) {
					rateLimitHit.Store(true)
					atomic.AddInt32(&stats.rateLimited, 1)
					// Only print rate limit error once
					rateLimitOnce.Do(handleRateLimitError)
				} else {
					atomic.AddInt32(&stats.failedCount, 1)
					fmt.Printf("\n❌ Failed: %s - %v\n", url, err)
				}
			} else {
				atomic.AddInt32(&stats.successCount, 1)
				successListLock.Lock()
				successList = append(successList, URLRecord{URL: url})
				successListLock.Unlock()
			}

			progressBar.Add(1)
		})
	}

	workerPool.Wait()
	progressBar.Finish()

	// Save successful submissions
	if len(successList) > 0 {
		saveSuccessfulURLs(outputCSV, successList)
		fmt.Printf("\n💾 Saved %d successful URLs to %s\n", len(successList), outputCSV)
	}

	return stats
}

func submitSingleURL(service *indexing.Service, url string) error {
	return retry.Do(
		func() error {
			notification := &indexing.UrlNotification{
				Url:  url,
				Type: "URL_UPDATED",
			}
			_, err := service.UrlNotifications.Publish(notification).Do()
			return err
		},
		retry.Attempts(maxRetries),
		retry.Delay(retryDelay),
		retry.RetryIf(func(err error) bool {
			// Don't retry on rate limit errors
			return !isRateLimitError(err)
		}),
	)
}

func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}

	// Check for Google API 429 error
	if apiErr, ok := err.(*googleapi.Error); ok {
		return apiErr.Code == 429
	}

	// Check error message for rate limit keywords
	errMsg := strings.ToLower(err.Error())
	return strings.Contains(errMsg, "rate limit") ||
		strings.Contains(errMsg, "quota exceeded") ||
		strings.Contains(errMsg, "429")
}

func handleRateLimitError() {
	fmt.Println("\n\n⚠️  ═══════════════════════════════════════════════════════════")
	fmt.Println("⚠️  RATE LIMIT EXCEEDED")
	fmt.Println("⚠️  ═══════════════════════════════════════════════════════════")
	fmt.Printf("⚠️  Google Indexing API has a limit of %d requests per day.\n", dailyQuotaLimit)
	fmt.Println("⚠️  You've hit your daily quota.")
	fmt.Println("⚠️  ")
	fmt.Println("⚠️  ✋ Stopping further requests to avoid wasting attempts.")
	fmt.Println("⚠️  🕐 Please try again tomorrow (resets at midnight PST).")
	fmt.Println("⚠️  💾 Successfully submitted URLs have been saved.")
	fmt.Println("⚠️  🔄 Run this script again tomorrow to continue.")
	fmt.Println("⚠️  ═══════════════════════════════════════════════════════════\n")
}

func saveSuccessfulURLs(filename string, newSuccesses []URLRecord) {
	// Load existing successes
	existingSuccesses := []URLRecord{}
	if file, err := os.Open(filename); err == nil {
		gocsv.UnmarshalFile(file, &existingSuccesses)
		file.Close()
	}

	// Merge and deduplicate
	allSuccesses := append(existingSuccesses, newSuccesses...)

	// Write to file
	outFile, err := os.Create(filename)
	if err != nil {
		fmt.Printf("❌ Error saving success file: %v\n", err)
		return
	}
	defer outFile.Close()

	gocsv.MarshalFile(&allSuccesses, outFile)
}

func printStats(total, pending int) {
	alreadyDone := total - pending
	fmt.Printf("📋 Total URLs in CSV: %d\n", total)
	fmt.Printf("✅ Already successful: %d\n", alreadyDone)
	fmt.Printf("⏳ Pending submission: %d\n\n", pending)
}

func printFinalSummary(stats *SubmissionStats, totalProcessed int) {
	success := atomic.LoadInt32(&stats.successCount)
	failed := atomic.LoadInt32(&stats.failedCount)
	rateLimited := atomic.LoadInt32(&stats.rateLimited)

	fmt.Println("\n═══════════════════════════════════════════════════════════")
	fmt.Println("📊 SUBMISSION SUMMARY")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("✅ Successful: %d\n", success)
	fmt.Printf("❌ Failed: %d\n", failed)
	if rateLimited > 0 {
		fmt.Printf("⚠️  Rate Limited: %d\n", rateLimited)
	}
	fmt.Printf("📈 Total Attempted: %d\n", totalProcessed)
	fmt.Println("═══════════════════════════════════════════════════════════")
}
