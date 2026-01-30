# Streaming Upload Feature

## Overview

The streaming upload handler (`StreamUploadHandler`) processes file uploads in real-time without waiting for the entire file to be uploaded to the server. This provides several benefits:

- **Lower memory usage**: Chunks are processed and uploaded to Discord immediately
- **Faster response**: Upload to Discord starts before client finishes sending the file
- **Better UX for large files**: Users see progress immediately
- **Concurrent processing**: Multiple chunks are uploaded in parallel as they arrive

## Key Differences from Regular Upload

### Regular Upload (`/file`)
1. Waits for entire file upload to complete
2. File loaded into memory via `r.FormFile()`
3. Then chunks and uploads to Discord

### Streaming Upload (`/stream-upload`)
1. Starts processing chunks as they arrive
2. Uses `r.MultipartReader()` for streaming
3. Uploads chunks to Discord immediately
4. No need to wait for complete file upload

## Usage

### Endpoint
```
POST /stream-upload
```

### Example with curl
```bash
curl -X POST http://localhost:8080/stream-upload \
  -F "file=@large_file.zip" \
  -v
```

### Example with Go Client
See `examples/stream_upload_client.go`

```bash
go run examples/stream_upload_client.go /path/to/large/file.zip
```

### Example with JavaScript/Fetch
```javascript
const file = document.getElementById('fileInput').files[0];
const formData = new FormData();
formData.append('file', file);

fetch('http://localhost:8080/stream-upload', {
  method: 'POST',
  body: formData
})
.then(response => response.text())
.then(data => console.log('Upload successful:', data))
.catch(error => console.error('Upload failed:', error));
```

## Technical Details

### How It Works

1. **Client starts upload**: Sends multipart/form-data with file
2. **Server receives stream**: Uses `MultipartReader()` to access streaming data
3. **Chunk processing**: Reads `cfg.ChunkSize` bytes at a time
4. **Immediate upload**: Each chunk is XOR-encrypted and uploaded to Discord immediately
5. **Concurrent uploads**: Multiple goroutines handle chunk uploads (limited by `cfg.MaxRoutine`)
6. **Final metadata**: After all chunks complete, creates metadata file with chunk links

### Memory Efficiency

- Only one chunk (configured in config) is in memory at a time
- No need to store entire file before processing
- Suitable for very large files (GB+)

### Error Handling

- Individual chunk upload errors are collected
- If any chunk fails, the entire upload is marked as failed
- Detailed error messages show which chunks failed

## Configuration

Uses the same config settings as regular upload:
- `ChunkSize`: Size of each chunk in bytes
- `MaxRoutine`: Maximum concurrent chunk uploads
- `Key`: XOR encryption key

## Response

Returns the same format as regular upload:
```
/download/{id1}/{id2}
```

This can be used to download the file later.

## When to Use

- **Use streaming upload** for:
  - Large files (>100MB)
  - Slow client connections
  - Memory-constrained servers
  
- **Use regular upload** for:
  - Small files (<10MB)
  - When you need form validation before processing
  - Simpler use cases
