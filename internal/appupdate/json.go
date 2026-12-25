package appupdate

import (
	"encoding/json"
	"errors"
	"io"
)

func jsonDecodeLimited(r io.Reader, maxBytes int64, v any) error {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > maxBytes {
		return errors.New("更新清单响应过大")
	}
	return json.Unmarshal(data, v)
}
