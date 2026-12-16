package util

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// loadConfigsFrom writes files into a temp dir, points CONFIGS_PATH at it and
// runs LoadConfigs against a clean global Configs.
func loadConfigsFrom(t *testing.T, files map[string]string) error {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CONFIGS_PATH", dir)
	original := Configs
	Configs = Config{}
	t.Cleanup(func() { Configs = original })
	return LoadConfigs()
}

func boolPtr(v bool) *bool { return &v }

func TestLoadConfigsDefaults(t *testing.T) {
	err := loadConfigsFrom(t, map[string]string{
		"repos.yaml":  "",
		"stacks.yaml": "",
	})
	if err != nil {
		t.Fatalf("LoadConfigs() error = %v", err)
	}
	want := Config{
		ReposPath:            "repos",
		UpdateInterval:       120,
		Concurrency:          3,
		AutoRotate:           true,
		SopsSecretsDiscovery: false,
		Address:              "0.0.0.0:8080",
		AlwaysPullContainers: true,
		RepoConfigs:          map[string]*RepoConfig{},
		StackConfigs:         map[string]*StackConfig{},
	}
	if !reflect.DeepEqual(Configs, want) {
		t.Errorf("Configs = %+v, want %+v", Configs, want)
	}
}

func TestLoadConfigsFromSeparateFiles(t *testing.T) {
	err := loadConfigsFrom(t, map[string]string{
		"config.yaml": `
repos_path: /data/repos
update_interval: 30
concurrency: 5
auto_rotate: false
sops_secrets_discovery: true
address: 127.0.0.1:9090
always_pull_containers: false
`,
		"repos.yaml": `
public:
  url: https://example.com/public.git
private:
  url: https://example.com/private.git
  username: bot
  password: secret
  password_file: /run/secrets/token
`,
		"stacks.yaml": `
web:
  repo: public
  branch: main
  compose_file: web/compose.yaml
  values_file: web/values.yaml
  sops_files:
    - web/secret.yaml
  sops_secrets_discovery: true
  always_pull_containers: false
api:
  repo: private
  branch: dev
  compose_file: compose.yaml
`,
	})
	if err != nil {
		t.Fatalf("LoadConfigs() error = %v", err)
	}
	want := Config{
		ReposPath:            "/data/repos",
		UpdateInterval:       30,
		Concurrency:          5,
		AutoRotate:           false,
		SopsSecretsDiscovery: true,
		Address:              "127.0.0.1:9090",
		AlwaysPullContainers: false,
		RepoConfigs: map[string]*RepoConfig{
			"public":  {Url: "https://example.com/public.git"},
			"private": {Url: "https://example.com/private.git", Username: "bot", Password: "secret", PasswordFile: "/run/secrets/token"},
		},
		StackConfigs: map[string]*StackConfig{
			"web": {
				Repo: "public", Branch: "main", ComposeFile: "web/compose.yaml", ValuesFile: "web/values.yaml",
				SopsFiles: []string{"web/secret.yaml"}, SopsSecretsDiscovery: true, AlwaysPullContainers: boolPtr(false),
			},
			"api": {Repo: "private", Branch: "dev", ComposeFile: "compose.yaml"},
		},
	}
	if !reflect.DeepEqual(Configs, want) {
		t.Errorf("Configs = %+v, want %+v", Configs, want)
	}
}

// Inline repos/stacks in config.yaml make the separate files unnecessary.
func TestLoadConfigsInline(t *testing.T) {
	err := loadConfigsFrom(t, map[string]string{
		"config.yaml": `
repos:
  app:
    url: https://example.com/app.git
stacks:
  app:
    repo: app
    branch: main
    compose_file: compose.yaml
`,
	})
	if err != nil {
		t.Fatalf("LoadConfigs() error = %v", err)
	}
	if got := Configs.RepoConfigs["app"].Url; got != "https://example.com/app.git" {
		t.Errorf("repo url = %q", got)
	}
	if got := Configs.StackConfigs["app"].ComposeFile; got != "compose.yaml" {
		t.Errorf("stack compose file = %q", got)
	}
}

func TestLoadConfigsErrors(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{"malformed config.yaml", map[string]string{"config.yaml": "concurrency: [", "repos.yaml": "", "stacks.yaml": ""}, "could not read configuration file"},
		{"wrong type in config.yaml", map[string]string{"config.yaml": "concurrency: lots", "repos.yaml": "", "stacks.yaml": ""}, "could not read configuration file"},
		{"missing repos.yaml", map[string]string{"stacks.yaml": ""}, "could not read repos file"},
		{"malformed repos.yaml", map[string]string{"repos.yaml": "app: [", "stacks.yaml": ""}, "could not read repos file"},
		{"wrong type in repos.yaml", map[string]string{"repos.yaml": "app: just-a-string", "stacks.yaml": ""}, "could not read repos file"},
		{"missing stacks.yaml", map[string]string{"repos.yaml": ""}, "could not load stacks file"},
		{"malformed stacks.yaml", map[string]string{"repos.yaml": "", "stacks.yaml": "app: ["}, "could not load stacks file"},
		{"wrong type in stacks.yaml", map[string]string{"repos.yaml": "", "stacks.yaml": "app: just-a-string"}, "could not load stacks file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := loadConfigsFrom(t, tt.files)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("LoadConfigs() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfigsInvalidConcurrencyFallsBackToDefault(t *testing.T) {
	for _, value := range []string{"0", "-2"} {
		t.Run(value, func(t *testing.T) {
			err := loadConfigsFrom(t, map[string]string{
				"config.yaml": "concurrency: " + value,
				"repos.yaml":  "",
				"stacks.yaml": "",
			})
			if err != nil {
				t.Fatalf("LoadConfigs() error = %v", err)
			}
			if Configs.Concurrency != defaultWorkers {
				t.Errorf("Concurrency = %d, want %d", Configs.Concurrency, defaultWorkers)
			}
		})
	}
}

func TestGetConfigsPath(t *testing.T) {
	tests := []struct {
		name     string
		envValue string
		envSet   bool
		want     string
	}{
		{
			name:     "env var set with path",
			envValue: "/custom/config/path",
			envSet:   true,
			want:     "/custom/config/path",
		},
		{
			name:     "env var not set",
			envValue: "",
			envSet:   false,
			want:     ".",
		},
		{
			name:     "env var set to empty string",
			envValue: "",
			envSet:   true,
			want:     ".",
		},
	}
	const envVar = "CONFIGS_PATH"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envSet {
				t.Setenv(envVar, tt.envValue)
			} else {
				t.Setenv(envVar, "")
				os.Unsetenv(envVar)
			}

			if got := getConfigsPath(); got != tt.want {
				t.Errorf("getConfigsPath() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadConfigsUsers(t *testing.T) {
	const hash = "$2a$04$EHtbSBG/QfxElYyW8BYEguX4gAy1UJUPWvBXgXyWwEtrvNPomMXXO"
	err := loadConfigsFrom(t, map[string]string{
		"config.yaml": "users:\n  Ops:\n    password_hash: \"" + hash + "\"\n    role: admin\n  viewer:\n    password_hash: \"" + hash + "\"\n    role: readonly\n",
		"repos.yaml":  "",
		"stacks.yaml": "",
	})
	if err != nil {
		t.Fatalf("LoadConfigs() error = %v", err)
	}
	want := map[string]*UserConfig{
		"ops":    {PasswordHash: hash, Role: RoleAdmin}, // viper lowercases keys
		"viewer": {PasswordHash: hash, Role: RoleReadonly},
	}
	if !reflect.DeepEqual(Configs.Users, want) {
		t.Errorf("Users = %+v, want %+v", Configs.Users, want)
	}
}

func TestLoadConfigsRejectsInvalidUsers(t *testing.T) {
	tests := map[string]string{
		"role must be":         "users:\n  ops:\n    password_hash: \"$2a$04$EHtbSBG/QfxElYyW8BYEguX4gAy1UJUPWvBXgXyWwEtrvNPomMXXO\"\n    role: root\n",
		"is not a bcrypt hash": "users:\n  ops:\n    password_hash: hunter2\n    role: admin\n",
	}
	for want, config := range tests {
		err := loadConfigsFrom(t, map[string]string{"config.yaml": config, "repos.yaml": "", "stacks.yaml": ""})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("LoadConfigs() with %q: error = %v, want %q", config, err, want)
		}
	}
}
