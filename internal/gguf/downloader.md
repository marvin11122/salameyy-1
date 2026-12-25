# GGUF Downloader

## Overview

The `gguf` package now includes a comprehensive HuggingFace model downloader with the following features:

- **Download GGUF files** from any HuggingFace model repository
- **Progress reporting** with lipgloss-styled progress bars
- **Resumable downloads** that support interrupted transfers
- **Checksum verification** using SHA256 hashes from HuggingFace
- **Auto-discovery** of GGUF files in repositories
- **Async integration** with Bubble Tea UI via `tea.Cmd`

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "github.com/salamey/salamey/internal/gguf"
)

func main() {
    downloader := gguf.NewDownloader("./models")

    // Download with progress
    result, err := downloader.Download(context.Background(), gguf.DownloadOptions{
        ModelID:    "bartowski/Llama-3.2-3B-Instruct-GGUF",
        Filename:   "Llama-3.2-3B-Instruct-Q8_0.gguf",
        VerifyChecksum: true,
    }, func(downloaded, total int64, speed float64) {
        fmt.Printf("\rProgress: %.1f%% (%.1f MB/s)",
            float64(downloaded)/float64(total)*100,
            speed/1024/1024)
    })

    if err != nil {
        panic(err)
    }

    fmt.Printf("\nDownloaded to: %s\n", result.FilePath)
}
```

## API Reference

### Core Types

- `Downloader` - Main downloader instance
- `DownloadOptions` - Configuration for download operations
- `DownloadProgress` - Real-time progress information
- `DownloadResult` - Successful download outcome
- `HFFile` - HuggingFace file metadata
- `HFModelInfo` - HuggingFace model information

### Key Methods

- `NewDownloader(dataDir string)` - Create a new downloader
- `GetModelInfo(ctx, modelID, opts...)` - Fetch model metadata
- `GetGGUFFiles(ctx, modelID, opts...)` - List GGUF files in a model
- `AutoDiscoverGGUFFiles(ctx, modelID, opts...)` - Auto-discover GGUF files
- `Download(ctx, opts, progressFunc)` - Download with progress reporting
- `DownloadWithTeaCmd(opts)` - Async download for Bubble Tea UI
- `CancelDownload(modelID, filename)` - Cancel active download
- `ModelDiscovery(ctx, repos, token)` - Discover GGUF across multiple repos

### Progress Rendering

```go
renderer := gguf.NewProgressRenderer(80) // 80 character width
progressBar := renderer.Render(progress)
```

## HuggingFace Integration

The downloader uses the HuggingFace API v2:
- Model info: `https://huggingface.co/api/models/{model_id}`
- File download: `https://huggingface.co/{model_id}/resolve/{revision}/{filename}`

### Authentication

Pass an optional token for private models:
```go
opts := gguf.DownloadOptions{
    ModelID: "private/repo",
    Token:   "hf_xxx",
}
```

## Resume Support

Downloads automatically resume when:
1. `Resume: true` is set in options
2. Partial file exists at target path
3. Server supports Range requests (HTTP 206)

## Checksum Verification

When HuggingFace provides SHA256 hashes:
```go
opts := gguf.DownloadOptions{
    ModelID:         "bartowski/Llama-3.2-3B-Instruct-GGUF",
    VerifyChecksum:  true, // Will fail if checksum doesn't match
}
```

## UI Integration

Use `DownloadWithTeaCmd` for Bubble Tea integration:
```go
cmd := downloader.DownloadWithTeaCmd(opts)
return cmd // Returns tea.Cmd that sends messages
```

Messages sent:
- `DownloadProgressMsg` - Periodic progress updates
- `DownloadCompleteMsg` - Final result or error

## Default Models

```go
models := gguf.GetDefaultGGUFFiles()
// Returns list of popular GGUF models ready for download
```