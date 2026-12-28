package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// toolSetting 是合并后的工具行为。limit、keep、drop 为 nil 表示这一项没写。noPersist 和 eventsNoPersist 没写就是 false。
// toolSetting is the merged tool behavior. A nil limit, keep, or drop means that field was not set. Omitted noPersist and eventsNoPersist are false.
type toolSetting struct {
	limit           *int
	keep            *[]string
	drop            *[]string
	noPersist       bool
	eventsNoPersist bool
}

// visible 先按 keep 留下，再按 drop 去掉。两个都没写则全部留下。
// visible keeps names listed in keep, then removes names listed in drop. With neither set, every name is kept.
func (setting toolSetting) visible(name string) bool {
	if setting.keep != nil {
		matched := false
		for _, item := range *setting.keep {
			if item == name {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if setting.drop != nil {
		for _, item := range *setting.drop {
			if item == name {
				return false
			}
		}
	}
	return true
}

type settingLayer struct {
	limit           *int
	keep            *[]string
	drop            *[]string
	noPersist       *bool
	eventsNoPersist *bool
}

func loadSettings(graphDir string) (toolSetting, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return toolSetting{}, err
	}
	global, err := readSetting(filepath.Join(home, ".sillo", "setting.json"))
	if err != nil {
		return toolSetting{}, err
	}
	local, err := readSetting(filepath.Join(graphDir, ".sillo", "setting.json"))
	if err != nil {
		return toolSetting{}, err
	}
	merged := toolSetting{limit: global.limit, keep: global.keep, drop: global.drop}
	if global.noPersist != nil {
		merged.noPersist = *global.noPersist
	}
	if global.eventsNoPersist != nil {
		merged.eventsNoPersist = *global.eventsNoPersist
	}
	if local.limit != nil {
		merged.limit = local.limit
	}
	if local.keep != nil {
		merged.keep = local.keep
	}
	if local.drop != nil {
		merged.drop = local.drop
	}
	if local.noPersist != nil {
		merged.noPersist = *local.noPersist
	}
	if local.eventsNoPersist != nil {
		merged.eventsNoPersist = *local.eventsNoPersist
	}
	return merged, nil
}

func readSetting(path string) (settingLayer, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return settingLayer{}, nil
		}
		return settingLayer{}, err
	}
	return parseSetting(body)
}

func parseSetting(data []byte) (settingLayer, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return settingLayer{}, fmt.Errorf("setting is invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	var raw struct {
		NoPersist  json.RawMessage `json:"noPersist"`
		Checkpoint json.RawMessage `json:"checkpoint"`
		Events     json.RawMessage `json:"events"`
	}
	if err := decoder.Decode(&raw); err != nil {
		return settingLayer{}, fmt.Errorf("setting is invalid: %w", err)
	}
	if decoder.More() {
		return settingLayer{}, fmt.Errorf("setting is invalid")
	}
	var layer settingLayer
	noPersist, err := parseBoolField(raw.NoPersist)
	if err != nil {
		return settingLayer{}, err
	}
	layer.noPersist = noPersist
	if len(raw.Checkpoint) > 0 {
		limit, err := parseCheckpointLimit(raw.Checkpoint)
		if err != nil {
			return settingLayer{}, err
		}
		layer.limit = limit
	}
	if len(raw.Events) > 0 {
		keep, drop, eventsNoPersist, err := parseEventFilter(raw.Events)
		if err != nil {
			return settingLayer{}, err
		}
		layer.keep = keep
		layer.drop = drop
		layer.eventsNoPersist = eventsNoPersist
	}
	return layer, nil
}

func parseCheckpointLimit(raw json.RawMessage) (*int, error) {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) || len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, fmt.Errorf("setting is invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var body struct {
		Limit json.RawMessage `json:"limit"`
	}
	if err := decoder.Decode(&body); err != nil {
		return nil, fmt.Errorf("setting is invalid: %w", err)
	}
	if len(body.Limit) == 0 {
		return nil, nil
	}
	if bytes.Equal(bytes.TrimSpace(body.Limit), []byte("null")) {
		return nil, fmt.Errorf("setting is invalid")
	}
	var limit int
	if err := json.Unmarshal(body.Limit, &limit); err != nil || limit < 1 {
		return nil, fmt.Errorf("setting is invalid")
	}
	return &limit, nil
}

func parseEventFilter(raw json.RawMessage) (*[]string, *[]string, *bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) || len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, nil, nil, fmt.Errorf("setting is invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var body struct {
		Keep      json.RawMessage `json:"keep"`
		Drop      json.RawMessage `json:"drop"`
		NoPersist json.RawMessage `json:"noPersist"`
	}
	if err := decoder.Decode(&body); err != nil {
		return nil, nil, nil, fmt.Errorf("setting is invalid: %w", err)
	}
	keep, err := parseEventNames(body.Keep)
	if err != nil {
		return nil, nil, nil, err
	}
	drop, err := parseEventNames(body.Drop)
	if err != nil {
		return nil, nil, nil, err
	}
	noPersist, err := parseBoolField(body.NoPersist)
	if err != nil {
		return nil, nil, nil, err
	}
	return keep, drop, noPersist, nil
}

func parseBoolField(raw json.RawMessage) (*bool, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, fmt.Errorf("setting is invalid")
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("setting is invalid")
	}
	return &value, nil
}

func parseEventNames(raw json.RawMessage) (*[]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) || len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, fmt.Errorf("setting is invalid")
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return nil, fmt.Errorf("setting is invalid: %w", err)
	}
	return &names, nil
}
