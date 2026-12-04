package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"nuitdelinfo/backend/internal/model"
)

type State struct {
	Explorers map[string]*model.Explorer        `json:"explorers"`
	Templates map[string]*model.MissionTemplate `json:"templates"`
	Missions  map[string]*model.Mission         `json:"missions"`
	Alerts    []*model.Alert                    `json:"alerts"`
	Hazards   map[string]*model.Hazard          `json:"hazards"`
}

func NewState() *State {
	return &State{
		Explorers: map[string]*model.Explorer{},
		Templates: map[string]*model.MissionTemplate{},
		Missions:  map[string]*model.Mission{},
		Alerts:    []*model.Alert{},
		Hazards:   map[string]*model.Hazard{},
	}
}

func Load(path string) (st *State, found bool, err error) {
	st = NewState()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, false, err
	}

	empty := NewState()
	if st.Explorers == nil {
		st.Explorers = empty.Explorers
	}
	if st.Templates == nil {
		st.Templates = empty.Templates
	}
	if st.Missions == nil {
		st.Missions = empty.Missions
	}
	if st.Hazards == nil {
		st.Hazards = empty.Hazards
	}
	return st, true, nil
}

func Save(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
