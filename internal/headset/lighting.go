package headset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/hwp"
)

// ErrNoBackup is returned by RestoreLights when no lighting was saved by TurnLightsOff.
var ErrNoBackup = errors.New("no saved lighting to restore")

// lightingBackup holds the files TurnLightsOff replaced, in the order they are written back.
type lightingBackup struct {
	Model string       `json:"model"`
	Files []backupFile `json:"files"`
}

type backupFile struct {
	ID   bragi.FileID `json:"id"`
	Data []byte       `json:"data"`
}

// DefaultBackupDir returns the directory for lighting backups:
// $XDG_STATE_HOME/corsair-headset, or ~/.local/state/corsair-headset.
func DefaultBackupDir() (string, error) {
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "corsair-headset"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "corsair-headset"), nil
}

func (h *Headset) backupPath(dir string) string {
	return filepath.Join(dir, fmt.Sprintf("lighting-%04x.json", h.Model.HeadsetPID))
}

// LightsOff reports whether the active hardware profile shows only a black static layer,
// which is how TurnLightsOff switches the lighting off.
func (h *Headset) LightsOff() (bool, error) {
	if !h.Model.Has(FeatureLighting) {
		return false, ErrUnsupported
	}
	connected, err := h.Connected()
	if err != nil {
		return false, err
	}
	if !connected {
		return false, ErrNotConnected
	}
	profile, err := h.activeProfile()
	if err != nil {
		return false, err
	}
	_, layers, err := h.readLightingsList(profile)
	if err != nil {
		return false, err
	}
	return h.isOff(layers)
}

// TurnLightsOff replaces the lighting of the active hardware profile with one black static
// layer covering every zone, so the lights stay off without this program running. The
// replaced files are saved in backupDir for RestoreLights.
func (h *Headset) TurnLightsOff(backupDir string) error {
	if !h.Model.Has(FeatureLighting) {
		return ErrUnsupported
	}
	return h.write(func() error {
		profile, err := h.activeProfile()
		if err != nil {
			return err
		}
		listData, layers, err := h.readLightingsList(profile)
		if err != nil {
			return err
		}
		if off, err := h.isOff(layers); err != nil || off {
			return err
		}
		if len(layers) == 0 {
			return errors.New("the hardware profile has no lighting layer to replace")
		}
		first := layers[0]
		layerData, err := h.client.ReadFile(h.target, first.File)
		if err != nil {
			return err
		}
		backup := lightingBackup{Model: h.Model.Name, Files: []backupFile{
			{first.File, layerData},
			{profile.Lightings, listData},
		}}
		if err := saveBackup(h.backupPath(backupDir), backup); err != nil {
			return err
		}
		zones := make([]uint8, h.Model.LEDs)
		for i := range zones {
			zones[i] = uint8(i)
		}
		return h.replaceFiles([]backupFile{
			{first.File, hwp.EncodeStaticColor(hwp.StaticColor{Opacity: 100, Zones: zones})},
			{profile.Lightings, hwp.EncodeLightingsList([]hwp.Layer{first})},
		}, backup.Files)
	})
}

// RestoreLights writes back the lighting saved by TurnLightsOff and removes the backup.
func (h *Headset) RestoreLights(backupDir string) error {
	if !h.Model.Has(FeatureLighting) {
		return ErrUnsupported
	}
	path := h.backupPath(backupDir)
	backup, err := loadBackup(path)
	if err != nil {
		return err
	}
	if backup.Model != h.Model.Name {
		return fmt.Errorf("%s holds lighting of a %s, not a %s", path, backup.Model, h.Model.Name)
	}
	err = h.write(func() error {
		current := make([]backupFile, len(backup.Files))
		for i, f := range backup.Files {
			data, err := h.client.ReadFile(h.target, f.ID)
			if err != nil {
				return err
			}
			current[i] = backupFile{f.ID, data}
		}
		return h.replaceFiles(backup.Files, current)
	})
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// ProfileFiles returns the file IDs of the model's hardware profile slots.
func (h *Headset) ProfileFiles() []bragi.FileID {
	ids := make([]bragi.FileID, h.Model.ProfileSlots)
	for i := range ids {
		ids[i] = bragi.FileStoredProfile1 + bragi.FileID(i)
	}
	return ids
}

// activeProfile returns the active hardware profile, or the first one if none is marked active.
func (h *Headset) activeProfile() (hwp.Profile, error) {
	var profiles []hwp.Profile
	for _, id := range h.ProfileFiles() {
		data, err := h.client.ReadFile(h.target, id)
		if err != nil {
			return hwp.Profile{}, err
		}
		profile, err := hwp.ParseProfile(data)
		if err != nil {
			return hwp.Profile{}, fmt.Errorf("profile file %s: %w", id, err)
		}
		if profile.Active {
			return profile, nil
		}
		profiles = append(profiles, profile)
	}
	if len(profiles) == 0 {
		return hwp.Profile{}, errors.New("the headset has no hardware profile")
	}
	return profiles[0], nil
}

func (h *Headset) readLightingsList(profile hwp.Profile) ([]byte, []hwp.Layer, error) {
	data, err := h.client.ReadFile(h.target, profile.Lightings)
	if err != nil {
		return nil, nil, err
	}
	layers, err := hwp.ParseLightingsList(data)
	if err != nil {
		return nil, nil, fmt.Errorf("lighting list file %s: %w", profile.Lightings, err)
	}
	return data, layers, nil
}

// isOff reports whether the layers are a single black static layer.
func (h *Headset) isOff(layers []hwp.Layer) (bool, error) {
	if len(layers) != 1 {
		return false, nil
	}
	data, err := h.client.ReadFile(h.target, layers[0].File)
	if err != nil {
		return false, err
	}
	if magic, err := hwp.Magic(data); err != nil || magic != hwp.MagicStaticColor {
		return false, nil
	}
	layer, err := hwp.ParseStaticColor(data)
	if err != nil {
		return false, err
	}
	return layer.R == 0 && layer.G == 0 && layer.B == 0, nil
}

// replaceFiles writes and verifies each file in order. If one fails, every file written so
// far, including the failed one, is rewritten from originals.
func (h *Headset) replaceFiles(files, originals []backupFile) error {
	original := make(map[bragi.FileID][]byte, len(originals))
	for _, f := range originals {
		original[f.ID] = f.Data
	}
	for i, f := range files {
		err := h.writeVerified(f.ID, f.Data)
		if err == nil {
			continue
		}
		for _, done := range files[:i+1] {
			if rollback := h.client.WriteFile(h.target, done.ID, original[done.ID]); rollback != nil {
				err = errors.Join(err, fmt.Errorf("restoring file %s: %w", done.ID, rollback))
			}
		}
		return err
	}
	return nil
}

func (h *Headset) writeVerified(id bragi.FileID, data []byte) error {
	if err := h.client.WriteFile(h.target, id, data); err != nil {
		return err
	}
	stored, err := h.client.ReadFile(h.target, id)
	if err != nil {
		return err
	}
	if !bytes.Equal(stored, data) {
		return fmt.Errorf("file %s reads back as % x after writing % x", id, stored, data)
	}
	return nil
}

func saveBackup(path string, backup lightingBackup) error {
	data, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadBackup(path string) (lightingBackup, error) {
	var backup lightingBackup
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return backup, ErrNoBackup
	}
	if err != nil {
		return backup, err
	}
	if err := json.Unmarshal(data, &backup); err != nil {
		return backup, fmt.Errorf("%s: %w", path, err)
	}
	if len(backup.Files) == 0 {
		return backup, fmt.Errorf("%s holds no files", path)
	}
	return backup, nil
}
