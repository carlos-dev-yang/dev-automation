package domain

import (
	"strings"
	"unicode/utf8"
)

type RemoteCheckLookupRequest struct {
	Repository PRRepository `json:"repository"`
	HeadOID    string       `json:"head_oid"`
	AppID      int64        `json:"app_id"`
	Name       string       `json:"name"`
	ExternalID string       `json:"external_id"`
}

func (r RemoteCheckLookupRequest) Valid() bool {
	return r.Repository.Valid() && validPROID(r.HeadOID) && r.AppID > 0 && validCheckContext(r.Name) && strings.TrimSpace(r.ExternalID) != "" && len(r.ExternalID) <= 4096 && utf8.ValidString(r.ExternalID) && !strings.ContainsAny(r.ExternalID, "\x00\r\n")
}
