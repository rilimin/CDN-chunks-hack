package downloader

import (
	"bytes"
	"fmt"
	"io"
	"net/http"

	"chunks/utils"

	"github.com/gofiber/fiber/v3"
)

type chunk struct {
	index uint
	data  bytes.Buffer
}

func download(link string) bytes.Buffer {
	var ret bytes.Buffer
	resp, err := http.Get(link)
	utils.Check(err)
	defer resp.Body.Close()

	// Check server response
	if resp.StatusCode != http.StatusOK {
		fmt.Println(resp.StatusCode)
	}

	_, err = io.Copy(&ret, resp.Body)
	utils.Check(err)
	return ret
}

func DownloadHandler(c fiber.Ctx) error {
	cfg := utils.ReadCfg()
	getFileInfo := func() utils.FileInfo {
		//var fileInfo FileInfo
		var info bytes.Buffer

		resp, err := http.Get(
			utils.RenewLinks([]string{
				fmt.Sprintf("https://cdn.discordapp.com/attachments/%s/%s/LOD.LOD",
					c.Params("id1"),
					c.Params("id2"),
				)})[0])

		utils.Check(err)
		defer resp.Body.Close()

		// Check server response
		if resp.StatusCode != http.StatusOK {
			fmt.Println(resp.StatusCode)
		}

		_, err = io.Copy(&info, resp.Body)
		utils.Check(err)
		return utils.CreateFileInfo(info.String())
	}

	fileInfo := getFileInfo()
	newLinks := utils.RenewLinks(fileInfo.Links)

	totalChunks := len(newLinks)
	currentChunk := 0

	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf("attachment; filename=%s", fileInfo.FileName))
	c.Set(fiber.HeaderContentLength, fileInfo.Size)
	c.Set(fiber.HeaderContentType, fiber.MIMEOctetStream)
	c.Set(fiber.HeaderCacheControl, "no-cache, no-store, must-revalidate")
	c.Set(fiber.HeaderExpires, "0")

	s := utils.NewSemaphore(cfg.MaxRoutine)

	fmt.Println("Total chunk: ", totalChunks)
	for {
		if currentChunk < totalChunks {
			chunkChan := make(chan chunk, cfg.MaxRoutine)

			for i := range cfg.MaxRoutine {
				if currentChunk >= totalChunks {
					break
				}

				s.Add()
				go func(index int) {
					defer func() {
						s.Done()
						fmt.Printf("Done %d/%d\n", index, totalChunks)
					}()

					data := download(newLinks[index])
					chunkChan <- chunk{index: i, data: data}
				}(currentChunk)
				currentChunk++
			}

			go func() {
				s.Wait()
				close(chunkChan)
			}()

			chunks := make([]bytes.Buffer, cfg.MaxRoutine)
			var written uint = 0

			for chunk := range chunkChan {
				chunks[chunk.index] = chunk.data

				for written < cfg.MaxRoutine && chunks[written].Bytes() != nil {
					if _, err := io.Copy(c.Response().BodyWriter(), utils.XOR2(&chunks[written], byte(0x69))); err != nil {
						return err
					}
					if f, ok := c.Response().BodyWriter().(http.Flusher); ok {
						f.Flush()
					}
					written++
				}
			}

			fmt.Println("written ", written)
		} else {
			break
		}
	}
	return nil
}
