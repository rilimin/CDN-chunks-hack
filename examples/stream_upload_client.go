package main

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
)

// Example client demonstrating how to use the streaming upload endpoint
// This client sends the file in a streaming manner
func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run stream_upload_client.go <file_path>")
		return
	}

	filePath := os.Args[1]
	serverURL := "http://localhost:8080/stream-upload" // Adjust port as needed

	err := streamUploadFile(serverURL, filePath)
	if err != nil {
		fmt.Printf("Upload failed: %v\n", err)
		return
	}

	fmt.Println("Upload completed successfully!")
}

func streamUploadFile(url, filePath string) error {
	// Open the file
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("error opening file: %w", err)
	}
	defer file.Close()

	// Get file info
	fileInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("error getting file info: %w", err)
	}

	// Create a pipe for streaming
	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)

	// Start goroutine to write file data
	go func() {
		defer pw.Close()
		defer writer.Close()

		// Create form file
		part, err := writer.CreateFormFile("file", filepath.Base(filePath))
		if err != nil {
			pw.CloseWithError(err)
			return
		}

		// Stream the file content
		_, err = io.Copy(part, file)
		if err != nil {
			pw.CloseWithError(err)
			return
		}
	}()

	// Create HTTP request
	req, err := http.NewRequest("POST", url, pr)
	if err != nil {
		return fmt.Errorf("error creating request: %w", err)
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.ContentLength = -1 // Unknown length for streaming

	// Send request
	fmt.Printf("Starting streaming upload of %s (%d bytes)...\n", filepath.Base(filePath), fileInfo.Size())
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("error sending request: %w", err)
	}
	defer resp.Body.Close()

	// Read response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("error reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	fmt.Printf("Response: %s\n", string(body))
	return nil
}
