// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAdditionalEnvFile_UnmarshalJSON(t *testing.T) {
	var cfg StackConfig
	body := `{"additional_env_files":[
		{"path":"compose.env","track":true},
		{"path":"secrets.env","track":false},
		{"path":"no-track-field.env"},
		"legacy.env"
	]}`
	if err := json.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []AdditionalEnvFile{
		{Path: "compose.env", Track: true},
		{Path: "secrets.env", Track: false},
		{Path: "no-track-field.env", Track: true},
		{Path: "legacy.env", Track: true},
	}
	if !reflect.DeepEqual(cfg.AdditionalEnvFiles, want) {
		t.Fatalf("got %+v, want %+v", cfg.AdditionalEnvFiles, want)
	}
	if got := AdditionalEnvFilePaths(cfg.AdditionalEnvFiles); !reflect.DeepEqual(got, []string{"compose.env", "secrets.env", "no-track-field.env", "legacy.env"}) {
		t.Fatalf("AdditionalEnvFilePaths = %v", got)
	}
}

func TestAdditionalEnvFile_UnmarshalJSON_invalid(t *testing.T) {
	var f AdditionalEnvFile
	if err := json.Unmarshal([]byte(`42`), &f); err == nil {
		t.Fatal("expected error for a number")
	}
}

func TestAdditionalEnvFilePaths_nil(t *testing.T) {
	if got := AdditionalEnvFilePaths(nil); got == nil || len(got) != 0 {
		t.Fatalf("expected empty non-nil slice, got %#v", got)
	}
}

func TestStackConfig_MarshalAdditionalEnvFiles(t *testing.T) {
	b, err := json.Marshal(StackConfig{AdditionalEnvFiles: []AdditionalEnvFile{{Path: "compose.env", Track: true}}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	if string(m["additional_env_files"]) != `[{"path":"compose.env","track":true}]` {
		t.Fatalf("additional_env_files = %s", m["additional_env_files"])
	}
}
