package utils

import (
	"encoding/json"
	"os"
)

func Jsonify(v any) []byte                     { b, _ := json.Marshal(v); return b }
func RawJsonToString(b json.RawMessage) string { var s string; _ = json.Unmarshal(b, &s); return s }
func FileExists(name string) bool              { s, e := os.Stat(name); return e == nil && !s.IsDir() }
