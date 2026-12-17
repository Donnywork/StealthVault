package gui

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type BackupStatus struct {
	Folder    string `json:"folder"`
	File      string `json:"file"`
	Saved     string `json:"saved"`
	Automatic bool   `json:"automatic"`
	Outdated  bool   `json:"outdated"`
	Error     string `json:"error,omitempty"`
}
type backupPreferences struct {
	Folder     string
	Saved      string
	Automatic  bool
	Digest     string
	Source     string
	Generation string
}

func (a *API) backupTag() string { return a.session.Vault.BrowserWalletTag("backup") }

func (a *API) backupPreferencesPath() string {
	return a.backupPreferencesFor(a.session.Vault.Path())
}

func (a *API) backupPreferencesFor(path string) string {
	return filepath.Join(filepath.Dir(a.appearanceFile), "backups", a.session.Vault.BrowserWalletTag("backup-place/"+path)+".json")
}

func (a *API) backupFile(b backupPreferences) string {
	name := "StealthVault-" + a.backupTag()[:12]
	if b.Generation != "" {
		name += "-" + b.Generation
	}
	return filepath.Join(b.Folder, name+".lvault")
}

func (a *API) backupStatus() *BackupStatus {
	b := a.backup
	s := &BackupStatus{Folder: b.Folder, Saved: b.Saved, Automatic: b.Automatic, Error: a.backupError}
	if b.Folder == "" {
		return s
	}
	s.File = a.backupFile(b)
	s.Outdated = b.Digest != a.session.Vault.SnapshotID()
	if b.Saved != "" && s.Error == "" {
		digest, err := a.backupDigest.Read(s.File)
		if err != nil {
			s.Error = "Could not verify the backup file. Check the folder or reconnect the drive."
		} else if digest != b.Digest {
			s.Error = "The backup file was changed elsewhere. Choose another folder to keep both copies."
		}
	}
	return s
}

func (a *API) loadBackup() {
	a.backup, a.backupError = backupPreferences{}, ""
	if a.appearanceFile == "" {
		return
	}
	data, err := os.ReadFile(a.backupPreferencesPath())
	migrated := false
	if errors.Is(err, os.ErrNotExist) {
		// Both preference filenames are keyed by this vault’s master key.
		if old := a.session.Vault.PreviousDefault(); old != "" {
			data, err = os.ReadFile(a.backupPreferencesFor(old))
			migrated = err == nil
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		err = json.Unmarshal(data, &a.backup)
	}
	if err == nil && a.backup.Generation != "" {
		raw, e := hex.DecodeString(a.backup.Generation)
		if e != nil || len(raw) != 8 {
			err = errors.New("invalid backup filename")
		}
	}
	if err != nil || !filepath.IsAbs(a.backup.Folder) {
		a.backup = backupPreferences{}
		a.backupError = "Could not read your backup settings. Choose a backup folder again."
		return
	}
	// An external save or a restored older source has no provable lineage.
	// Start a separate copy so reopening it cannot roll back a newer backup.
	id := a.session.Vault.SnapshotID()
	b := a.backup
	if b.Source != id && b.Digest != id {
		b.Generation, b.Source, b.Saved, b.Digest = id[:16], id, "", ""
	}
	if migrated || b != a.backup {
		if err := a.rememberBackup(b); err != nil {
			a.backup = backupPreferences{}
			a.backupError = "Could not save your backup settings. Choose a folder again."
			return
		}
	}
	if a.backup.Automatic {
		a.backUpNow()
	}
}

func (a *API) rememberBackup(b backupPreferences) error {
	if a.appearanceFile == "" {
		return errors.New("could not locate settings on this computer")
	}
	if err := savePreferences(a.backupPreferencesPath(), b); err != nil {
		return err
	}
	a.backup = b
	return nil
}

func (a *API) afterVaultChange() {
	if a.backup.Automatic && a.backUpNow() == nil {
		return
	}
	b := a.backup
	b.Source = a.session.Vault.SnapshotID()
	if err := a.rememberBackup(b); err != nil {
		a.backupError = "Could not save backup settings. Check your backup before closing."
	}
}

func (a *API) backUpNow() error {
	err := a.writeBackup(a.backup)
	a.backupError = ""
	if err != nil {
		a.backupError = err.Error()
	}
	return err
}

func (a *API) writeBackup(b backupPreferences) error {
	if b.Folder == "" {
		return errors.New("choose a backup folder first")
	}
	file := a.backupFile(b)
	_, statErr := os.Lstat(file)
	if err := a.session.Vault.BackUp(file, b.Digest); err != nil {
		return errors.New("Backup could not finish. Check the folder or reconnect the drive, then choose Back up now. " + err.Error())
	}
	id := a.session.Vault.SnapshotID()
	if b.Digest == id && b.Saved != "" && statErr == nil {
		return nil
	}
	b.Digest, b.Source = id, id
	b.Saved = time.Now().UTC().Format(time.RFC3339)
	return a.rememberBackup(b)
}

func (a *API) selectBackupFolder(r *http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	if err := decode(r, &struct{}{}); err != nil {
		return nil, err
	}
	if a.chooseBackupFolder == nil {
		return nil, errors.New("folder chooser unavailable")
	}
	// A native dialog may remain open while the vault locks or the window closes.
	a.mu.Unlock()
	a.httpMu.Unlock()
	folder, err := a.chooseBackupFolder()
	a.httpMu.Lock()
	a.mu.Lock()
	if a.session.Vault != v {
		return nil, errLocked
	}
	if err != nil || folder == "" {
		return a.backupStatus(), err
	}
	folder, err = filepath.EvalSymlinks(folder)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(folder) {
		return nil, errors.New("choose an absolute folder")
	}
	if folder == a.backup.Folder {
		err = a.backUpNow()
		return a.backupStatus(), err
	}
	b := backupPreferences{Folder: folder, Automatic: a.backup.Automatic || a.backup.Folder == ""}
	// A folder selected again can already contain a valid independent copy.
	// Choose a separate name until this session has established its digest.
	if _, err := os.Lstat(a.backupFile(b)); err == nil {
		b.Generation = v.SnapshotID()[:16]
	}
	if err := a.writeBackup(b); err != nil {
		return nil, err
	}
	a.backupError = ""
	return a.backupStatus(), nil
}

func (a *API) saveBackup(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	if err := decode(r, &struct{}{}); err != nil {
		return nil, err
	}
	err := a.backUpNow()
	return a.backupStatus(), err
}

func (a *API) setAutomaticBackup(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Enabled == nil || a.backup.Folder == "" {
		return nil, errBadInput
	}
	b := a.backup
	b.Automatic = *in.Enabled
	if err := a.rememberBackup(b); err != nil {
		return nil, err
	}
	if b.Automatic {
		if err := a.backUpNow(); err != nil {
			return nil, err
		}
	}
	return a.backupStatus(), nil
}
