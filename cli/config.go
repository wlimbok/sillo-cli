package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/wlimbok/sillo/graph"
	"github.com/wlimbok/sillo/objects"
)

var configKeys = map[string]struct{}{
	"threadId": {}, "checkpointId": {}, "input": {}, "mails": {},
	"resumeInput": {}, "resumeMails": {}, "meta": {},
	"executionPolicy": {}, "checkpointPolicy": {}, "slot": {},
}

type launchFile struct {
	ThreadID         string                               `json:"threadId,omitempty"`
	CheckpointID     string                               `json:"checkpointId,omitempty"`
	Input            map[string]*objects.Value            `json:"input,omitempty"`
	Mails            []graph.Mail                         `json:"mails,omitempty"`
	ResumeInput      map[string]map[string]*objects.Value `json:"resumeInput,omitempty"`
	ResumeMails      map[string][]graph.Mail              `json:"resumeMails,omitempty"`
	Meta             map[string]*objects.Value            `json:"meta,omitempty"`
	ExecutionPolicy  *graph.ExecutionPolicy               `json:"executionPolicy,omitempty"`
	CheckpointPolicy *graph.CheckpointPolicy              `json:"checkpointPolicy,omitempty"`
	Slot             map[string]any                       `json:"slot,omitempty"`
}

type loadedConfig struct {
	raw    map[string]any
	launch launchFile
	slot   map[string]any
}

func loadConfig(graphPath, configPath string, overrides map[string]json.RawMessage) (loadedConfig, string, error) {
	var path string
	var data []byte
	if configPath != "" {
		path = configPath
		body, err := os.ReadFile(configPath)
		if err != nil {
			return loadedConfig{}, "", err
		}
		data = body
	} else {
		path = filepath.Join(filepath.Dir(graphPath), "config.json")
		body, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				data = []byte("{}")
				path = ""
			} else {
				return loadedConfig{}, "", err
			}
		} else {
			data = body
		}
	}
	loaded, err := parseConfig(data, overrides)
	if err != nil {
		return loadedConfig{}, "", err
	}
	return loaded, path, nil
}

func parseConfig(data []byte, overrides map[string]json.RawMessage) (loadedConfig, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		data = []byte("{}")
	}
	var raw map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return loadedConfig{}, fmt.Errorf("config is invalid: %w", err)
	}
	if raw == nil {
		raw = map[string]json.RawMessage{}
	}
	for key := range raw {
		if _, ok := configKeys[key]; !ok {
			delete(raw, key)
		}
	}
	for key, value := range overrides {
		raw[key] = value
	}
	merged, err := json.Marshal(raw)
	if err != nil {
		return loadedConfig{}, err
	}
	decoder = json.NewDecoder(bytes.NewReader(merged))
	var launch launchFile
	if err := decoder.Decode(&launch); err != nil {
		return loadedConfig{}, fmt.Errorf("config is invalid: %w", err)
	}
	plain, err := decodeJSONObject(merged)
	if err != nil {
		return loadedConfig{}, err
	}
	return loadedConfig{raw: plain, launch: launch, slot: launch.Slot}, nil
}

func decodeJSONObject(body []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("config is invalid")
		}
		return nil, err
	}
	return raw, nil
}

func (cfg loadedConfig) graphConfig() graph.Config {
	file := cfg.launch
	out := graph.Config{
		ThreadId:     file.ThreadID,
		CheckpointId: file.CheckpointID,
		Input:        file.Input,
		Mails:        file.Mails,
		ResumeInput:  file.ResumeInput,
		ResumeMails:  file.ResumeMails,
		Meta:         file.Meta,
		Slot:         cfg.slot,
	}
	if file.ExecutionPolicy != nil {
		out.ExecutionPolicy = file.ExecutionPolicy
	}
	if file.CheckpointPolicy != nil {
		out.CheckpointPolicy = file.CheckpointPolicy
	}
	return out
}
