package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	shared "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
)

func attachment(body *shared.MessageBody) string {
	switch {
	case body.GetFile() != nil:
		return body.GetFile().FileId
	case body.GetImage() != nil:
		return body.GetImage().FileId
	case body.GetVideo() != nil:
		return body.GetVideo().FileId
	case body.GetAudio() != nil:
		return body.GetAudio().FileId
	default:
		return ""
	}
}

func (b responder) measure(ctx context.Context, file string) (int64, error) {
	res, err := b.client.Services().Media.GetDownloadURL(ctx, connect.NewRequest(&api.GetDownloadURLRequest{FileId: file}))
	if err != nil {
		if denied(err) {
			return 0, errDenied
		}
		return 0, errors.New("could not obtain attachment access")
	}
	return measureURL(ctx, res.Msg.Url, os.Getenv("KERYNEX_FILE_ORIGIN"))
}

// The storage endpoint receives no RPC headers. Never log or persist signed URLs.
func measureURL(ctx context.Context, raw, origin string) (int64, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Scheme+"://"+u.Host != origin ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return 0, errors.New("untrusted attachment origin")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return 0, errors.New("invalid attachment request")
	}
	req.Header.Set("Accept-Encoding", "identity")
	transport := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := transport.Do(req)
	if err != nil {
		return 0, errors.New("attachment unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, errDenied
	}
	const maxBytes = 1 << 20
	if resp.ContentLength > maxBytes {
		return 0, errors.New("attachment exceeds 1 MiB")
	}
	size, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || size > maxBytes {
		return 0, errors.New("attachment incomplete or exceeds 1 MiB")
	}
	return size, nil
}
