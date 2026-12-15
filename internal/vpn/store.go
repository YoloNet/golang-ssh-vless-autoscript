package vpn

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	stateFileName = "state.json"
	configName    = "xray.json"
)

var userNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)

func Init(dir string, settings Settings) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(dir, stateFileName)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("state already exists at %s", path)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check state file: %w", err)
	}
	state := State{Version: 1, Settings: settings, Services: DefaultServices(), Users: []User{}}
	if err := validateState(&state); err != nil {
		return err
	}
	if err := saveState(dir, state); err != nil {
		return err
	}
	return WriteXrayConfig(dir, state)
}

func Load(dir string) (State, error) {
	data, err := os.ReadFile(filepath.Join(dir, stateFileName))
	if err != nil {
		return State{}, fmt.Errorf("read state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("decode state: %w", err)
	}
	if state.Version != 1 {
		return State{}, fmt.Errorf("unsupported state version %d", state.Version)
	}
	if err := validateState(&state); err != nil {
		return State{}, err
	}
	return state, nil
}

func AddUser(dir, name, expires string) (User, error) {
	if err := validateUserName(name); err != nil {
		return User{}, err
	}
	state, err := Load(dir)
	if err != nil {
		return User{}, err
	}
	if findUser(state.Users, name) >= 0 {
		return User{}, fmt.Errorf("user %q already exists", name)
	}
	id, err := newUUID()
	if err != nil {
		return User{}, err
	}
	password, err := randomSecret(32)
	if err != nil {
		return User{}, err
	}
	user := User{Name: name, UUID: id, Password: password}
	if expires != "" && expires != "never" {
		date, err := parseExpiry(expires)
		if err != nil {
			return User{}, err
		}
		user.Expires = &date
	}
	state.Users = append(state.Users, user)
	return user, persist(dir, state)
}

func EditUser(dir, name, newName string, resetCredentials bool) (User, error) {
	state, err := Load(dir)
	if err != nil {
		return User{}, err
	}
	i := findUser(state.Users, name)
	if i < 0 {
		return User{}, fmt.Errorf("user %q not found", name)
	}
	if newName != "" {
		if err := validateUserName(newName); err != nil {
			return User{}, err
		}
		if newName != name && findUser(state.Users, newName) >= 0 {
			return User{}, fmt.Errorf("user %q already exists", newName)
		}
		state.Users[i].Name = newName
	}
	if resetCredentials {
		id, err := newUUID()
		if err != nil {
			return User{}, err
		}
		password, err := randomSecret(32)
		if err != nil {
			return User{}, err
		}
		state.Users[i].UUID, state.Users[i].Password = id, password
	}
	user := state.Users[i]
	if err := persist(dir, state); err != nil {
		return User{}, err
	}
	return user, nil
}

func DeleteUser(dir, name string) error {
	state, err := Load(dir)
	if err != nil {
		return err
	}
	i := findUser(state.Users, name)
	if i < 0 {
		return fmt.Errorf("user %q not found", name)
	}
	state.Users = append(state.Users[:i], state.Users[i+1:]...)
	return persist(dir, state)
}

func SetExpiry(dir, name, expiry string) error {
	state, err := Load(dir)
	if err != nil {
		return err
	}
	i := findUser(state.Users, name)
	if i < 0 {
		return fmt.Errorf("user %q not found", name)
	}
	if expiry == "never" {
		state.Users[i].Expires = nil
	} else {
		date, err := parseExpiry(expiry)
		if err != nil {
			return err
		}
		state.Users[i].Expires = &date
	}
	return persist(dir, state)
}

func AddService(dir string, service Service) error {
	state, err := Load(dir)
	if err != nil {
		return err
	}
	for _, current := range state.Services {
		if current.Name == service.Name {
			return fmt.Errorf("service %q already exists", service.Name)
		}
		if current.Port == service.Port {
			return fmt.Errorf("port %d is already used by service %q", service.Port, current.Name)
		}
	}
	state.Services = append(state.Services, service)
	return persist(dir, state)
}

func RemoveService(dir, name string) error {
	state, err := Load(dir)
	if err != nil {
		return err
	}
	for i := range state.Services {
		if state.Services[i].Name == name {
			state.Services = append(state.Services[:i], state.Services[i+1:]...)
			return persist(dir, state)
		}
	}
	return fmt.Errorf("service %q not found", name)
}

func ExpireUsers(dir string, now time.Time) (bool, error) {
	state, err := Load(dir)
	if err != nil {
		return false, err
	}
	configPath := filepath.Join(dir, configName)
	before, err := os.ReadFile(configPath)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read current Xray config: %w", err)
	}
	if err := WriteXrayConfigAt(dir, state, now); err != nil {
		return false, err
	}
	after, err := os.ReadFile(configPath)
	if err != nil {
		return false, fmt.Errorf("read generated Xray config: %w", err)
	}
	return string(before) != string(after), nil
}

func persist(dir string, state State) error {
	if err := validateState(&state); err != nil {
		return err
	}
	if err := saveState(dir, state); err != nil {
		return err
	}
	return WriteXrayConfig(dir, state)
}

func saveState(dir string, state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	return atomicWrite(filepath.Join(dir, stateFileName), append(data, '\n'), 0600)
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create parent directory: %w", err)
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".vpnctl-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return fmt.Errorf("set file permissions: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync temporary file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

func validateState(state *State) error {
	if state.Version != 1 {
		return fmt.Errorf("unsupported state version %d", state.Version)
	}
	names, ports, users := map[string]bool{}, map[int]bool{}, map[string]bool{}
	for _, service := range state.Services {
		if err := service.Validate(state.Settings); err != nil {
			return err
		}
		if names[service.Name] {
			return fmt.Errorf("duplicate service name %q", service.Name)
		}
		if ports[service.Port] {
			return fmt.Errorf("duplicate service port %d", service.Port)
		}
		names[service.Name], ports[service.Port] = true, true
	}
	for _, user := range state.Users {
		if err := validateUserName(user.Name); err != nil {
			return err
		}
		if users[user.Name] {
			return fmt.Errorf("duplicate user name %q", user.Name)
		}
		users[user.Name] = true
	}
	return nil
}

func validateUserName(name string) error {
	if !userNamePattern.MatchString(name) {
		return fmt.Errorf("user name must be 1-64 letters, digits, dots, underscores, or hyphens and start with a letter or digit")
	}
	return nil
}

func findUser(users []User, name string) int {
	for i := range users {
		if users[i].Name == name {
			return i
		}
	}
	return -1
}

func parseExpiry(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("expiry must use YYYY-MM-DD or never: %w", err)
	}
	return date.UTC(), nil
}

func expired(user User, now time.Time) bool {
	if user.Expires == nil {
		return false
	}
	y, m, d := now.UTC().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return user.Expires.Before(today)
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate UUID: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func randomSecret(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate credential: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func NormalizeRealityNames(names string) []string {
	var result []string
	for _, name := range strings.Split(names, ",") {
		name = strings.TrimSpace(name)
		if name != "" {
			result = append(result, name)
		}
	}
	return result
}
