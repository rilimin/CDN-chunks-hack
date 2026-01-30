package uploader

import (
	"bytes"
	"chunks/utils"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/client"
)

// func UploadHandler(w http.ResponseWriter, r *http.Request) {
// cfg := utils.ReadCfg()
// file, header, err := r.FormFile("file")
// if err != nil {
// http.Error(w, "Error retrieving file", http.StatusBadRequest)
// return
// }
// defer file.Close()
//
// var chunksNum int
// if header.Size%int64(cfg.ChunkSize) != 0 {
// chunksNum = int(math.Floor(float64(header.Size/int64(cfg.ChunkSize)))) + 1
// } else {
// chunksNum = int(math.Floor(float64(header.Size / int64(cfg.ChunkSize))))
// }
//
// links := make([]string, chunksNum+2)
//
// links[0] = header.Filename
// links[1] = fmt.Sprintf("%d", header.Size)
//
// s := utils.NewSemaphore(uint(cfg.MaxRoutine))
// for i := range chunksNum {
// buffer := make([]byte, cfg.ChunkSize)
// n, err := file.Read(buffer)
// if err != nil && err != io.EOF {
// http.Error(w, "Error reading file", http.StatusInternalServerError)
// return
// }
//
// fmt.Println("Byte read: ", n)
//
// if n == 0 {
// fmt.Println("read all file done")
// break
// }
//
// s.Add()
// go func(index int) {
// defer func() {
// s.Done()
// fmt.Printf("finished %d\n", index)
// }()
//
// link, err := uploadChunkToDiscord(utils.XOR1(buffer[:n], cfg.Key), header.Filename, cfg)
// if err != nil {
// http.Error(w, "Error uploading chunk to Discord: "+err.Error(), http.StatusInternalServerError)
// return
// }
//
// links[index+2] = strings.ReplaceAll(link, "https://cdn.discordapp.com/attachments/", "")
// }(i)
// }
//
// s.Wait()
//
// fileInfoLink := strings.ReplaceAll(
// strings.ReplaceAll(writeOutputLinks(links, cfg), "https://cdn.discordapp.com/attachments/", ""),
// "/LOD.LOD",
// "",
// )
//
// fmt.Fprintf(w, "/download/%s", fileInfoLink)
// }

var rateLimited error = errors.New("rate limited")

// StreamUploadHandler handles file uploads by streaming and processing chunks
// as they arrive, without waiting for the entire file to be uploaded first
func StreamUploadHandler(c fiber.Ctx) error {
	cfg := utils.ReadCfg()

	uploadedFile, err := c.FormFile("file")
	if err != nil {
		return err
	}

	file, err := uploadedFile.Open()
	if err != nil {
		return err
	}

	var (
		fileName     string
		fileSize     int64
		chunkLinks   []string
		chunkIndex   int
		mu           sync.Mutex
		wg           sync.WaitGroup
		uploadErrors []error
	)

	s := utils.NewSemaphore(uint(cfg.MaxRoutine))

	fileName = uploadedFile.Filename

	// Try to get file size from Content-Length header if available
	if sizeStr := uploadedFile.Header.Get("Content-Length"); sizeStr != "" {
		fileSize, _ = strconv.ParseInt(sizeStr, 10, 64)
	}

	fmt.Printf("Streaming upload started for: %s\n", fileName)

	// Stream and process chunks on-the-fly
	buffer := make([]byte, cfg.ChunkSize)
	for {
		n, err := file.Read(buffer)
		if err != nil && err != io.EOF {
			return err
		}

		if n == 0 {
			break
		}

		fileSize += int64(n)
		currentIndex := chunkIndex
		chunkIndex++

		fmt.Printf("Streaming chunk %d (%d bytes)\n", currentIndex, n)

		// Upload chunk immediately without waiting
		s.Add()
		wg.Add(1)
		go func(index int, data []byte) {
			defer func() {
				s.Done()
				wg.Done()
				fmt.Printf("Finished uploading chunk %d\n", index)
			}()

			var link string
			for {
				link, err = uploadChunkToDiscord(utils.XOR1(data, cfg.Key), fileName, cfg)
				if err != nil {
					if err == rateLimited {
						log.Println("Rate limited, waiting for 5 seconds...")
						time.Sleep(5 * time.Second)
						continue
					}
					mu.Lock()
					uploadErrors = append(uploadErrors, fmt.Errorf("chunk %d: %w", index, err))
					mu.Unlock()
				}
				break
			}

			// Store the chunk link
			mu.Lock()
			// Ensure slice is large enough
			for len(chunkLinks) <= index {
				chunkLinks = append(chunkLinks, "")
			}
			chunkLinks[index] = strings.ReplaceAll(link, "https://cdn.discordapp.com/attachments/", "")
			mu.Unlock()
		}(currentIndex, append([]byte(nil), buffer[:n]...)) // Copy buffer to avoid race

		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
	}

	// Wait for all uploads to complete
	fmt.Println("Waiting for all chunks to finish uploading...")
	wg.Wait()

	// Check for upload errors
	if len(uploadErrors) > 0 {
		errorMsg := "Upload errors occurred:\n"
		for _, err := range uploadErrors {
			errorMsg += err.Error() + "\n"
		}
		return c.Status(fiber.StatusInternalServerError).SendString(errorMsg)
	}

	// Build final links array with metadata
	finalLinks := make([]string, len(chunkLinks)+2)
	finalLinks[0] = fileName
	finalLinks[1] = fmt.Sprintf("%d", fileSize)
	copy(finalLinks[2:], chunkLinks)

	// Upload metadata file
	fileInfoLink := strings.ReplaceAll(
		strings.ReplaceAll(writeOutputLinks(finalLinks, cfg), "https://cdn.discordapp.com/attachments/", ""),
		"/LOD.LOD",
		"",
	)

	fmt.Printf("Stream upload completed for %s (%d bytes, %d chunks)\n", fileName, fileSize, len(chunkLinks))
	return c.SendString("/download/" + fileInfoLink)
}

func uploadChunkToDiscord(data []byte, originalFileName string, cfg utils.Config) (string, error) {
	webhooks := cfg.GetWebhooks()
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)

	cc := client.New()

	fileWriter, err := writer.CreateFormFile("file", originalFileName)
	if err != nil {
		return "", err
	}

	reader := bytes.NewReader(data)
	_, err = io.Copy(fileWriter, reader)
	if err != nil {
		return "", err
	}
	writer.Close()

	r := cc.R()
	var responseBody []byte

	r.SetHeader("Content-Type", writer.FormDataContentType())
	r.SetRawBody(requestBody.Bytes())

	resp, err := r.Post(utils.GetRandomWebhook(webhooks))
	if err != nil {
		return "", err
	}

	responseBody = resp.Body()
	fmt.Printf("Response: %s\n", string(responseBody))
	fmt.Printf("Response status: %s\n", resp.Status())

	if resp.StatusCode() != fiber.StatusOK {
		return "", errors.New(resp.Status())
	}

	var a utils.DiscordWebhook
	if err := json.Unmarshal(responseBody, &a); err != nil {
		return "", err
	}

	if strings.Contains(string(responseBody), "rate limited") {
		return "", rateLimited
	}

	attachmentUrl, err := url.Parse(a.Attachments[0].URL)
	if err != nil {
		return "", err
	}

	//fmt.Println(a.Attachments[0].URL)
	return fmt.Sprintf("https://%s%s", attachmentUrl.Host, attachmentUrl.Path), nil
}

func writeOutputLinks(links []string, cfg utils.Config) string {
	var output bytes.Buffer
	for _, link := range links {
		output.WriteString(link + "\n")
	}

	link, _ := uploadChunkToDiscord(output.Bytes(), "LOD.LOD", cfg)
	return link
}
