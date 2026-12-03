// Package store persiste l'état de l'application dans un simple fichier JSON.
//
// Pas de base de données : tout tient en mémoire (quelques centaines de Ko)
// et est écrit sur disque de façon atomique. Ça garde l'image Docker minuscule
// et la consommation mémoire très basse.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"nuitdelinfo/backend/internal/model"
)

// State est l'ensemble des données persistées.
type State struct {
	Explorers map[string]*model.Explorer        `json:"explorers"`
	Templates map[string]*model.MissionTemplate `json:"templates"`
	Missions  map[string]*model.Mission         `json:"missions"`
	Alerts    []*model.Alert                    `json:"alerts"`
	Hazards   map[string]*model.Hazard          `json:"hazards"`
}

// NewState renvoie un état vide.
func NewState() *State {
	return &State{
		Explorers: map[string]*model.Explorer{},
		Templates: map[string]*model.MissionTemplate{},
		Missions:  map[string]*model.Mission{},
		Alerts:    []*model.Alert{},
		Hazards:   map[string]*model.Hazard{},
	}
}

// Load lit l'état depuis path. Si le fichier n'existe pas, renvoie un état vide
// et found=false.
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
	// Les maps peuvent être nulles si le fichier a été édité à la main.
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

// Save écrit data (déjà sérialisé) dans path de façon atomique.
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
