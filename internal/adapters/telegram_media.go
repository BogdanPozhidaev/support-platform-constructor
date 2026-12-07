package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"

	"supportplatform/internal/application"
)

var photoPath = regexp.MustCompile("^photos/[A-Za-z0-9_-]+[.]jpg$")

func (t Telegram) FetchPhoto(ctx context.Context, token, file string) ([]byte, error) {
	x, e := t.call(ctx, token, "getFile", map[string]string{"file_id": file})
	if e != nil {
		return nil, e
	}
	var f struct {
		Path string `json:"file_path"`
		Size int    `json:"file_size"`
	}
	if json.Unmarshal(x.Result, &f) != nil || !photoPath.MatchString(f.Path) || f.Size > application.MaxFile {
		return nil, application.Bad
	}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.telegram.org/file/bot"+token+"/"+f.Path, nil)
	if e != nil {
		return nil, errors.New("invalid file request")
	}
	res, e := t.Client.Do(req)
	if e != nil {
		return nil, errors.New("file fetch unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("file fetch failed")
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, application.MaxFile+1))
	if len(b) > application.MaxFile || http.DetectContentType(b) != "image/jpeg" {
		return nil, application.Bad
	}
	return b, e
}
func (t Telegram) SendPhoto(ctx context.Context, token, chat, caption string, data []byte) (string, error) {
	if !botToken.MatchString(token) {
		return "failed", application.Bad
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if e := form.WriteField("chat_id", chat); e != nil {
		return "failed", e
	}
	if e := form.WriteField("caption", caption); e != nil {
		return "failed", e
	}
	part, e := form.CreateFormFile("photo", "image.jpg")
	if e != nil {
		return "failed", e
	}
	if _, e = part.Write(data); e != nil {
		return "failed", e
	}
	if e = form.Close(); e != nil {
		return "failed", e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+token+"/sendPhoto", &body)
	if e != nil {
		return "failed", application.Bad
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, e := t.Client.Do(req)
	if e != nil {
		return "unknown", errors.New("channel unavailable")
	}
	defer res.Body.Close()
	var v result
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&v) != nil {
		return "unknown", errors.New("invalid response")
	}
	if v.OK {
		return "delivered", nil
	}
	if v.ErrorCode == 429 && v.Parameters.RetryAfter <= 60 {
		return "retry", errors.New("rate limited")
	}
	if v.ErrorCode >= 400 && v.ErrorCode < 500 {
		return "failed", errors.New("channel refused")
	}
	return "unknown", errors.New("unconfirmed")
}
