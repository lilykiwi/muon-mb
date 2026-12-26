package main

// cover art for albums downloaded from discover, out of the cover art archive

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// saveCover puts cover.jpg in the folder, unless there is one already.
func saveCover(folder, group string) error {
	path := filepath.Join(folder, "cover.jpg")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Get("https://coverartarchive.org/release-group/" + group + "/front-500")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" {
		return fmt.Errorf("no cover: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
