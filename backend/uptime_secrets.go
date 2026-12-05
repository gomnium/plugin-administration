package administration

import (
	"encoding/json"
	"strings"
)

// This format is private to storage. Incoming HTTP payloads cannot supply
// ciphertext. Name and Kind remain available to the PostgreSQL grid projection.
type storedCheck struct {
	uptimeCheck
	Encrypted string `json:"Encrypted,omitempty"`
}

type hiddenCheck struct {
	Password, Body, URLSuffix string
}

func splitCheck(c uptimeCheck) (uptimeCheck, hiddenCheck) {
	hidden := hiddenCheck{Password: c.Password, Body: c.Body}
	c.Password, c.Body = "", ""
	if c.Kind == "http" || c.Kind == "https" {
		if i := strings.IndexAny(c.Target, "?#"); i >= 0 {
			hidden.URLSuffix, c.Target = c.Target[i:], c.Target[:i]
		}
	}
	return c, hidden
}

func (c uptimeCheck) binding() []byte {
	return binding("uptime", c.ID, c.Kind, c.Target, c.User, c.Database, c.Query, c.HostKey, c.Method, c.ContentType)
}

func (s *Secrets) encodeCheck(c uptimeCheck) ([]byte, error) {
	if !c.valid() {
		return nil, errInvalidCheck
	}
	public, hidden := splitCheck(c)
	doc := storedCheck{uptimeCheck: public}
	if hidden != (hiddenCheck{}) {
		raw, err := json.Marshal(hidden)
		if err != nil {
			return nil, err
		}
		doc.Encrypted, err = s.seal(string(raw), public.binding())
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(doc)
}

func (s *Secrets) decodeCheck(id string, data []byte) (uptimeCheck, error) {
	var doc storedCheck
	if json.Unmarshal(data, &doc) != nil || doc.ID != id {
		return uptimeCheck{}, errInvalidCheck
	}
	c, hidden := splitCheck(doc.uptimeCheck)
	if hidden != (hiddenCheck{}) {
		if doc.Encrypted != "" {
			return uptimeCheck{}, errInvalidSecret
		}
		return uptimeCheck{}, errLegacySecret
	}
	if doc.Encrypted != "" {
		raw, err := s.open(doc.Encrypted, c.binding())
		// An unrecognized envelope is never eligible for a plaintext upgrade.
		if err != nil {
			return uptimeCheck{}, errInvalidSecret
		}
		if json.Unmarshal([]byte(raw), &hidden) != nil {
			return uptimeCheck{}, errInvalidSecret
		}
		c.Password, c.Body, c.Target = hidden.Password, hidden.Body, c.Target+hidden.URLSuffix
	}
	if !c.valid() {
		return uptimeCheck{}, errInvalidCheck
	}
	return c, nil
}

// Retain write-only fields only if their destination and identity still match.
// A new HTTP URL query can change where the request goes, so do not reuse a body
// when the URL changes.
func (doc checkDocument) withPrevious(old uptimeCheck) uptimeCheck {
	c := doc.Check
	c.ID = old.ID
	public, hidden := splitCheck(old)
	if c.Kind != old.Kind || c.User != old.User || c.Database != old.Database || c.HostKey != old.HostKey || c.Method != old.Method {
		return c
	}
	if c.Target == public.Target && !doc.ClearQuery {
		c.Target += hidden.URLSuffix
	}
	if c.Target != old.Target {
		return c
	}
	if c.Password == "" && !doc.ClearPassword {
		c.Password = old.Password
	}
	if c.Body == "" && !doc.ClearBody && c.ContentType == old.ContentType {
		c.Body = old.Body
	}
	return c
}
