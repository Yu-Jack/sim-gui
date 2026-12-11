package admin

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	userDirectory = regexp.MustCompile(`^github-[0-9]+$`)
	githubLogin   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
)

type userProfile struct {
	ID    uint64 `json:"id"`
	Login string `json:"login"`
}

func githubID(user string) (uint64, bool) {
	if !userDirectory.MatchString(user) {
		return 0, false
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(user, "github-"), 10, 64)
	return id, err == nil && id != 0
}

func profilePath(root, user string) string {
	return filepath.Join(root, "users", user, "profile.json")
}

// RecordLogin stores the public GitHub ID and login used to label admin users.
func RecordLogin(root, user, login string) {
	id, ok := githubID(user)
	if !ok || !githubLogin.MatchString(login) || ReadLogin(root, user) == login {
		return
	}
	dir := filepath.Join(root, "users", user)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("record login: %v", err)
		return
	}
	data, err := json.Marshal(userProfile{ID: id, Login: login})
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".profile-*.tmp")
	if err != nil {
		log.Printf("record login: %v", err)
		return
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil || os.Chmod(tmp.Name(), 0o644) != nil || os.Rename(tmp.Name(), profilePath(root, user)) != nil {
		_ = os.Remove(tmp.Name())
		log.Printf("record login: unable to save profile for %s", user)
	}
}

// ReadLogin returns a profile login only when its GitHub ID matches the directory.
func ReadLogin(root, user string) string {
	data, err := os.ReadFile(profilePath(root, user))
	if err != nil {
		return ""
	}
	var profile userProfile
	if id, ok := githubID(user); json.Unmarshal(data, &profile) != nil || !ok || profile.ID != id || !githubLogin.MatchString(profile.Login) {
		return ""
	}
	return profile.Login
}
