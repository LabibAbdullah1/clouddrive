package mount

import (
	"errors"
	"os"
	"strings"
)

var ErrNoFreeDriveLetter = errors.New("no free Windows drive letter available between E: and Z:")

// NormalizeDriveLetter ensures a drive letter is formatted as uppercase "X:".
func NormalizeDriveLetter(s string) string {
	s = strings.TrimSpace(strings.ToUpper(s))
	s = strings.TrimRight(s, `\/:`)
	if len(s) == 1 && s[0] >= 'A' && s[0] <= 'Z' {
		return s + ":"
	}
	return "E:"
}

// PickDriveLetter returns preferred if it is not currently in use, otherwise
// the first free letter in E:..Z:.
func PickDriveLetter(preferred string, isUsed func(string) bool) (string, error) {
	pref := NormalizeDriveLetter(preferred)
	if !isUsed(pref) {
		return pref, nil
	}
	for ch := 'E'; ch <= 'Z'; ch++ {
		cand := string(ch) + ":"
		if cand == pref {
			continue
		}
		if !isUsed(cand) {
			return cand, nil
		}
	}
	return "", ErrNoFreeDriveLetter
}

// IsDriveUsed reports whether the drive root (e.g. "E:\") currently exists.
func IsDriveUsed(letter string) bool {
	norm := NormalizeDriveLetter(letter)
	_, err := os.Stat(norm + `\`)
	return err == nil
}
