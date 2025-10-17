# Google Indexing API Submitter

A fast, concurrent Go application for submitting URLs to Google's Indexing API. Automatically handles rate limits, tracks successful submissions, and resumes from where you left off.

## Features

✅ **Smart Resume**: Skips already-submitted URLs
✅ **Rate Limit Detection**: Auto-stops when quota exceeded
✅ **Concurrent Processing**: Submits up to 10 URLs simultaneously
✅ **Progress Tracking**: Real-time progress bar
✅ **Automatic Retries**: Retries failed requests (except rate limits)
✅ **Success Tracking**: Saves successful submissions to `success.csv`

## Prerequisites

- Go 1.19 or higher
- Google Cloud Project with Indexing API enabled
- Service Account with proper permissions

## Installation

### 1. Install Go

**Windows:**

- Download from https://go.dev/dl/
- Run installer
- Verify: `go version`

**Mac:**

```bash
brew install go
```

**Linux:**

```bash
sudo apt update
sudo apt install golang-go
```

### 2. Create Project Directory

```bash
mkdir google-indexing
cd google-indexing
```

### 3. Initialize Go Module

```bash
go mod init indexing-app
```

### 4. Create `main.go`

Copy the code from the artifact into a file named `main.go`

### 5. Install Dependencies

```bash
go mod tidy
```

This will automatically download:

- `github.com/gocarina/gocsv` - CSV parsing
- `github.com/schollz/progressbar/v3` - Progress bar
- `github.com/sourcegraph/conc/pool` - Concurrency pool
- `github.com/avast/retry-go` - Retry logic
- `golang.org/x/oauth2/google` - Google auth
- `google.golang.org/api/indexing/v3` - Indexing API

## Setup

### 1. Google Cloud Setup

1. Go to [Google Cloud Console](https://console.cloud.google.com/)
2. Create a new project or select existing one
3. Enable the **Indexing API**:
   - Navigate to "APIs & Services" > "Library"
   - Search for "Indexing API"
   - Click "Enable"

### 2. Create Service Account

1. Go to "IAM & Admin" > "Service Accounts"
2. Click "Create Service Account"
3. Give it a name (e.g., "indexing-bot")
4. Click "Create and Continue"
5. Skip the permissions step (click "Continue")
6. Click "Done"

### 3. Generate JSON Key

1. Click on your newly created service account
2. Go to "Keys" tab
3. Click "Add Key" > "Create new key"
4. Select "JSON"
5. Click "Create"
6. Save the downloaded file as `keys.json` in your project folder

### 4. Add Service Account to Search Console

1. Open your `keys.json` file
2. Find the `client_email` field (looks like: `something@project-name.iam.gserviceaccount.com`)
3. Go to [Google Search Console](https://search.google.com/search-console)
4. Select your property
5. Click **Settings** > **Users and permissions**
6. Click **Add user**
7. Paste the service account email
8. Set permission to **Owner**
9. Click **Add**

### 5. Prepare Your CSV

Create `urls.csv` with this format:

```csv
url
https://example.com/page1
https://example.com/page2
https://example.com/page3
```

**Important**:

- First row must be the header `url` (lowercase)
- One URL per line
- URLs must match your Search Console property

## File Structure

```
google-indexing/
├── main.go           # The application code
├── urls.csv          # Your input URLs (you create this)
├── keys.json         # Google service account key (you create this)
├── success.csv       # Auto-generated, tracks successful submissions
├── go.mod            # Go module file (auto-generated)
└── go.sum            # Dependency checksums (auto-generated)
```

## Usage

### Run the Program

```bash
go run main.go
```

### Expected Output

```
🚀 Google Indexing API Submitter

📋 Total URLs in CSV: 500
✅ Already successful: 0
⏳ Pending submission: 500

✅ Authenticated successfully

Submitting URLs  40% |████████████████████          | (200/500, 50 it/s)
```

### When Rate Limited

```
⚠️  ═══════════════════════════════════════════════════════════
⚠️  RATE LIMIT EXCEEDED
⚠️  ═══════════════════════════════════════════════════════════
⚠️  Google Indexing API has a limit of 200 requests per day.
⚠️  You've hit your daily quota.
⚠️
⚠️  ✋ Stopping further requests to avoid wasting attempts.
⚠️  🕐 Please try again tomorrow (resets at midnight PST).
⚠️  💾 Successfully submitted URLs have been saved.
⚠️  🔄 Run this script again tomorrow to continue.
⚠️  ═══════════════════════════════════════════════════════════
```

### Next Day - Resume

Simply run again:

```bash
go run main.go
```

The program will:

- Skip already successful URLs
- Continue with failed/pending URLs
- Process another 200 URLs (if available)

## Configuration

You can modify these constants in `main.go`:

```go
const (
    maxConcurrentRequests = 10    // Concurrent API calls
    maxRetries            = 3     // Retry attempts per URL
    retryDelay            = time.Second
    inputCSV              = "urls.csv"
    outputCSV             = "success.csv"
    credentialsFile       = "keys.json"
    dailyQuotaLimit       = 200   // Google's free tier limit
)
```

## Important Notes

### Rate Limits

- **Free tier**: 200 requests per day
- **Quota resets**: Midnight Pacific Time (PST/PDT)
- The program automatically stops when rate limit is hit
- Successful submissions are saved before stopping

### Best Practices

1. **Start small**: Test with 10 URLs first
2. **Run daily**: Process 200 URLs per day if you have more
3. **Monitor progress**: Check `success.csv` to track progress
4. **Verify ownership**: Ensure your service account has owner access in Search Console

## Troubleshooting

### "Permission denied" Error

- Add service account email to Search Console as Owner
- Verify the URLs match your Search Console property

### "Cannot open file" Error

- Ensure `urls.csv` and `keys.json` are in the same folder as `main.go`
- Check file names are exactly correct (case-sensitive)

### "Invalid credentials" Error

- Re-download your JSON key from Google Cloud Console
- Ensure the key file is valid JSON format

### No URLs Loaded

- Check CSV format: first row must be `url` header
- Ensure CSV is UTF-8 encoded
- Verify URLs are in the correct column

## Building Executable

To create a standalone executable:

```bash
# Windows
go build -o indexing.exe main.go

# Mac/Linux
go build -o indexing main.go
```

Then run:

```bash
# Windows
./indexing.exe

# Mac/Linux
./indexing
```

## Support

For issues related to:

- **Google Indexing API**: Check [API Documentation](https://developers.google.com/search/apis/indexing-api/v3/quickstart)
- **Rate limits**: See [Quota Information](https://developers.google.com/search/apis/indexing-api/v3/quota-pricing)
- **Search Console**: Visit [Search Console Help](https://support.google.com/webmasters)

## License

MIT License - Feel free to use and modify as needed.
