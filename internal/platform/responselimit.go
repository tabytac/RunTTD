package platform

import (
	"encoding/json"
	"errors"
	"io"

	"runttd/internal/messages"
)

// maxMetadataBytes bounds an index, manifest or API response, so a misbehaving mirror
// cannot stream the launcher out of memory. Real responses are far smaller.
var maxMetadataBytes int64 = 8 << 20

// readMetadataBody reads all of r, failing rather than truncating past maxMetadataBytes,
// since a cut-off index would silently drop versions.
func readMetadataBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxMetadataBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxMetadataBytes {
		return nil, errors.New(messages.Text("download.response_too_large", messages.Values{"Bytes": maxMetadataBytes}))
	}
	return body, nil
}

// decodeMetadataJSON decodes a JSON response read through readMetadataBody into v.
func decodeMetadataJSON(r io.Reader, v any) error {
	body, err := readMetadataBody(r)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}
