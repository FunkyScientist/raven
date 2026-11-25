package api

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/FunkyScientist/raven/internal/attachments"
	"github.com/FunkyScientist/raven/internal/pipeline"
)

// URLFetcher adapts attachments.Fetcher for the alert API. The file is read
// fully at ingest time so a broken URL fails the request early.
func URLFetcher(f *attachments.Fetcher) func(ctx context.Context, url string, limit int64) (pipeline.File, error) {
	return func(ctx context.Context, url string, limit int64) (pipeline.File, error) {
		res, err := f.Fetch(ctx, url, limit)
		if err != nil {
			return pipeline.File{}, err
		}
		defer res.Body.Close()
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil {
			return pipeline.File{}, errors.New("download interrupted")
		}
		if int64(len(data)) > limit {
			return pipeline.File{}, attachments.ErrTooLarge
		}
		return pipeline.File{Filename: res.Filename, ContentType: res.ContentType, Reader: bytes.NewReader(data)}, nil
	}
}
