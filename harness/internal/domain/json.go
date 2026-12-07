package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

// DecodeStrict rejects ambiguous JSON before a typed decode. The size and depth
// bounds apply even to authenticated but model-produced input.
func DecodeStrict(data []byte, dst any) error { return DecodeStrictBounded(data, dst, 1<<20) }

// DecodeStrictBounded allows a response envelope to wrap a bounded request while
// preserving the same ambiguity/depth rules. Callers cannot disable the cap.
func DecodeStrictBounded(data []byte, dst any, limit int) error {
	if limit <= 0 || limit > 4<<20 || len(data) == 0 || len(data) > limit || !utf8.Valid(data) {
		return ErrInvalidRequest
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := checkJSON(d, 0); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing JSON", ErrInvalidRequest)
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}
	return nil
}
func checkJSON(d *json.Decoder, depth int) error {
	if depth > 64 {
		return fmt.Errorf("JSON depth exceeded")
	}
	tok, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := make(map[string]bool)
		for d.More() {
			key, readErr := d.Token()
			if readErr != nil {
				return readErr
			}
			name, valid := key.(string)
			if !valid || !validMemberName(name) || seen[name] {
				return fmt.Errorf("duplicate or invalid key")
			}
			seen[name] = true
			if err := checkJSON(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := checkJSON(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	_, err = d.Token()
	return err
}

// Wire schemas use lowercase snake_case; encoding/json's case-folded aliases
// must not create a second spelling for a field (for example result/RESULT).
func validMemberName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
			continue
		default:
			return false
		}
	}
	return true
}

// EncodeStrict enforces the same serialized bounds on writes as on subsequent reads.
func EncodeStrict(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err := DecodeStrict(data, &raw); err != nil {
		return nil, err
	}
	return data, nil
}
