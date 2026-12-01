package keystore

import "github.com/Donnywork/localvault/internal/filecheck"

// OutputPath validates a user file and returns its physical absolute path.
// Reserve the same names on case-sensitive and case-insensitive volumes.
func (s *Store) OutputPath(path string) (string, error) {
	if err := filecheck.NewFile(path); err != nil {
		return "", err
	}
	return filecheck.VaultPath(path, s.Dir)
}

// WriteOutput rechecks the destination at publication and never replaces an existing file.
func (s *Store) WriteOutput(path string, data []byte) (string, error) {
	dest, err := s.OutputPath(path)
	if err != nil {
		return "", err
	}
	if err := WriteNewFile(dest, data); err != nil {
		return "", err
	}
	return dest, nil
}
