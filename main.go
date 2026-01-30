package main

import (
	"chunks/downloader"
	"chunks/uploader"
	"chunks/utils"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
)

func main() {
	cfg := utils.ReadCfg()

	app := fiber.New()
	app.Server().StreamRequestBody = true

	app.Get("/", home)
	app.Use("/", static.New("./public/static"))

	app.Get("/download/:id1/:id2", downloader.DownloadHandler)
	app.Post("/stream-upload", uploader.StreamUploadHandler)

	//http.HandleFunc("/download/{id1}/{id2}", downloader.DownloadHandler)
	//http.HandleFunc("/video/{id1}/{id2}", downloader.RangeVideo)
	//http.HandleFunc("/file", uploader.UploadHandler)
	//http.HandleFunc("/stream-upload", uploader.StreamUploadHandler)
	//
	//fs := http.FileServer(http.Dir("./public/css"))
	//http.Handle("/css/", http.StripPrefix("/css/", fs))
	//
	//fmt.Println("Server started on port " + cfg.Port)
	//
	//http.ListenAndServe(":"+cfg.Port, nil)

	app.Listen(":"+cfg.Port, fiber.ListenConfig{
		EnablePrefork: true,
	})
}

func home(c fiber.Ctx) error {
	return c.SendFile("public/home.html")
}

func test(c fiber.Ctx) error {
	id1 := c.Params("id1")
	id2 := c.Params("id2")
	return c.SendString(id1 + " " + id2)
}
