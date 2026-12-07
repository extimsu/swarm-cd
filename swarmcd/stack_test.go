package swarmcd

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/m-adawi/swarm-cd/internal/sopstest"
	"github.com/m-adawi/swarm-cd/util"
)

func boolPtr(v bool) *bool { return &v }

const (
	demoCompose = `services:
  web:
    image: nginx:{{ .Values.tag }}
    secrets:
      - db_password
    configs:
      - nginx_conf
secrets:
  db_password:
    file: secrets/db.yaml
  external_token:
    external: true
configs:
  nginx_conf:
    file: nginx.conf
`
	demoSecret = "password: hunter2\n"
	demoConfig = "server {}\n"
)

func shortMD5(content string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(content)))[:8]
}

// newDemoStack clones a repo holding a templated compose file, its values, a
// SOPS-encrypted secret and a config file. It returns the stack and the head revision.
func newDemoStack(t *testing.T) (*swarmStack, string) {
	t.Helper()
	remote := newRemote(t, map[string]string{"README.md": "demo\n"})
	head := commitFiles(t, remote, map[string]string{
		"stack/compose.yaml":    demoCompose,
		"stack/values.yaml":     "tag: \"1.27\"\n",
		"stack/secrets/db.yaml": string(sopstest.EncryptYAML(t, []byte(demoSecret))),
		"stack/nginx.conf":      demoConfig,
	})
	repo := cloneRemote(t, remote)
	return newSwarmStack("demo", repo, "main", "stack/compose.yaml", nil, "stack/values.yaml", true, nil), head
}

// localStack returns a stack over a plain directory pre-filled with files.
func localStack(t *testing.T, composePath string, files map[string]string) *swarmStack {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo := &stackRepo{name: "app", path: dir, lock: &sync.Mutex{}}
	return newSwarmStack("demo", repo, "main", composePath, nil, "", false, nil)
}

func TestUpdateStackDeploysRenderedDecryptedAndRotatedStack(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: true})
	docker := startFakeDocker(t, true)
	stack, head := newDemoStack(t)

	revision, err := stack.updateStack()
	if err != nil {
		t.Fatalf("updateStack() error = %v", err)
	}
	if revision != head {
		t.Errorf("revision = %q, want %q", revision, head)
	}

	if len(docker.services) != 1 {
		t.Fatalf("services = %+v, want one", docker.services)
	}
	if svc := docker.services[0]; svc.Name != "demo_web" || svc.TaskTemplate.ContainerSpec.Image != "nginx:1.27" {
		t.Errorf("service = %s %s, want demo_web nginx:1.27", svc.Name, svc.TaskTemplate.ContainerSpec.Image)
	}
	if len(docker.secrets) != 1 {
		t.Fatalf("secrets = %+v, want one", docker.secrets)
	}
	if got, want := docker.secrets[0].Name, "demo-db_password-"+shortMD5(demoSecret); got != want {
		t.Errorf("secret name = %q, want %q", got, want)
	}
	if got := string(docker.secrets[0].Data); got != demoSecret {
		t.Errorf("secret data = %q, want decrypted %q", got, demoSecret)
	}
	if len(docker.configs) != 1 {
		t.Fatalf("configs = %+v, want one", docker.configs)
	}
	if got, want := docker.configs[0].Name, "demo-nginx_conf-"+shortMD5(demoConfig); got != want {
		t.Errorf("config name = %q, want %q", got, want)
	}
}

func TestUpdateStackWithoutAutoRotateKeepsNames(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: false})
	docker := startFakeDocker(t, true)
	stack, _ := newDemoStack(t)

	if _, err := stack.updateStack(); err != nil {
		t.Fatalf("updateStack() error = %v", err)
	}
	if len(docker.secrets) != 1 || docker.secrets[0].Name != "demo_db_password" {
		t.Errorf("secrets = %+v, want demo_db_password", docker.secrets)
	}
}

func TestUpdateStackErrors(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(t *testing.T, s *swarmStack)
		manager bool
		wantErr string
	}{
		{"pull fails", func(_ *testing.T, s *swarmStack) { s.branch = "nope" }, true, "could not checkout branch nope"},
		{"compose file missing", func(_ *testing.T, s *swarmStack) { s.composePath = "missing.yaml" }, true, "could not read compose file"},
		{"values file missing", func(_ *testing.T, s *swarmStack) { s.valuesFile = "missing.yaml" }, true, "could not read demo stack values file"},
		{"compose is not yaml", func(t *testing.T, s *swarmStack) {
			s.valuesFile = ""
			s.composePath = "broken.yaml"
			commitToClone(t, s, "broken.yaml", "{services: 1")
		}, true, "could not parse stack yaml"},
		{"secret not encrypted", func(t *testing.T, s *swarmStack) {
			s.discoverSecrets = false
			s.sopsFiles = []string{"stack/nginx.conf"}
		}, true, "failed to decrypt one or more sops files for demo stack"},
		{"rotated file missing", func(t *testing.T, s *swarmStack) {
			s.valuesFile = ""
			s.composePath = "stack/no-config.yaml"
			commitToClone(t, s, "stack/no-config.yaml", "configs:\n  c:\n    file: nope.conf\n")
		}, true, "could not rotate one or more config files of stack demo"},
		{"deploy fails", func(*testing.T, *swarmStack) {}, false, "could not deploy stack demo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, &util.Config{AutoRotate: true})
			startFakeDocker(t, tt.manager)
			stack, _ := newDemoStack(t)
			tt.mutate(t, stack)

			_, err := stack.updateStack()
			mustContain(t, err, tt.wantErr)
		})
	}
}

// commitToClone commits a file to the remote the stack was cloned from, so the next pull picks it up.
func commitToClone(t *testing.T, s *swarmStack, name, content string) {
	t.Helper()
	commitFiles(t, s.repo.url, map[string]string{name: content})
}

func TestNewSwarmStackFromConfig(t *testing.T) {
	pull := true
	repo := &stackRepo{name: "app"}
	tests := []struct {
		global, stack, want bool
	}{
		{false, false, false},
		{true, false, true},
		{false, true, true},
		{true, true, true},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("global=%t stack=%t", tt.global, tt.stack), func(t *testing.T) {
			cfg := &util.StackConfig{
				Repo: "app", Branch: "main", ComposeFile: "compose.yaml", ValuesFile: "values.yaml",
				SopsFiles: []string{"s.yaml"}, SopsSecretsDiscovery: tt.stack, AlwaysPullContainers: &pull,
			}
			got := newSwarmStackFromConfig("web", repo, cfg, tt.global)
			want := &swarmStack{
				name: "web", repo: repo, branch: "main", composePath: "compose.yaml", sopsFiles: []string{"s.yaml"},
				valuesFile: "values.yaml", discoverSecrets: tt.want, alwaysPullContainers: &pull,
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("newSwarmStackFromConfig() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestReadStack(t *testing.T) {
	stack := localStack(t, "stack/compose.yaml", map[string]string{"stack/compose.yaml": "services: {}\n"})
	got, err := stack.readStack()
	if err != nil {
		t.Fatalf("readStack() error = %v", err)
	}
	if string(got) != "services: {}\n" {
		t.Errorf("readStack() = %q", got)
	}

	stack.composePath = "missing.yaml"
	_, err = stack.readStack()
	mustContain(t, err, "could not read compose file")
}

func TestRenderComposeTemplate(t *testing.T) {
	stack := localStack(t, "compose.yaml", map[string]string{"values.yaml": "image: nginx\nreplicas: 2\n"})
	stack.valuesFile = "values.yaml"

	got, err := stack.renderComposeTemplate([]byte("image: {{ .Values.image }}\nreplicas: {{ .Values.replicas }}\n"))
	if err != nil {
		t.Fatalf("renderComposeTemplate() error = %v", err)
	}
	if string(got) != "image: nginx\nreplicas: 2\n" {
		t.Errorf("renderComposeTemplate() = %q", got)
	}
}

func TestRenderComposeTemplateErrors(t *testing.T) {
	tests := []struct {
		name, valuesFile, template, wantErr string
	}{
		{"values file missing", "missing.yaml", "x", "could not read demo stack values file"},
		{"values file invalid", "bad.yaml", "x", "could not parse demo stack values file"},
		{"invalid template", "values.yaml", "{{ .Values.image ", "could not parse demo stack compose file as a Go template"},
		{"execution error", "values.yaml", `{{ template "missing" }}`, "error rending demo stack compose template"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stack := localStack(t, "compose.yaml", map[string]string{"values.yaml": "image: nginx\n", "bad.yaml": "{image: nginx"})
			stack.valuesFile = tt.valuesFile
			_, err := stack.renderComposeTemplate([]byte(tt.template))
			mustContain(t, err, tt.wantErr)
		})
	}
}

func TestParseStackStringInvalid(t *testing.T) {
	stack := localStack(t, "compose.yaml", nil)
	_, err := stack.parseStackString([]byte("{services: 1"))
	mustContain(t, err, "could not parse stack yaml")
}

func TestDecryptSopsFiles(t *testing.T) {
	isolate(t, &util.Config{})
	encrypted := string(sopstest.EncryptYAML(t, []byte(demoSecret)))

	t.Run("listed files", func(t *testing.T) {
		stack := localStack(t, "stack/compose.yaml", map[string]string{"stack/a.yaml": encrypted, "b.yaml": encrypted})
		stack.sopsFiles = []string{"stack/a.yaml", "b.yaml"}
		if err := stack.decryptSopsFiles(nil); err != nil {
			t.Fatalf("decryptSopsFiles() error = %v", err)
		}
		for _, f := range stack.sopsFiles {
			assertFileContent(t, filepath.Join(stack.repo.path, f), demoSecret)
		}
	})

	t.Run("discovered files ignore the list", func(t *testing.T) {
		stack := localStack(t, "stack/compose.yaml", map[string]string{"stack/secrets/a.yaml": encrypted})
		stack.discoverSecrets = true
		stack.sopsFiles = []string{"not-there.yaml"}
		composeMap := map[string]any{"secrets": map[string]any{"a": map[string]any{"file": "secrets/a.yaml"}}}
		if err := stack.decryptSopsFiles(composeMap); err != nil {
			t.Fatalf("decryptSopsFiles() error = %v", err)
		}
		assertFileContent(t, filepath.Join(stack.repo.path, "stack/secrets/a.yaml"), demoSecret)
	})

	t.Run("nothing to decrypt", func(t *testing.T) {
		stack := localStack(t, "compose.yaml", nil)
		if err := stack.decryptSopsFiles(map[string]any{}); err != nil {
			t.Errorf("decryptSopsFiles() error = %v", err)
		}
	})

	t.Run("discovery error", func(t *testing.T) {
		stack := localStack(t, "compose.yaml", nil)
		stack.discoverSecrets = true
		err := stack.decryptSopsFiles(map[string]any{"secrets": map[string]any{"a": "not-a-map"}})
		mustContain(t, err, "a object must be a map")
	})

	t.Run("decrypt error", func(t *testing.T) {
		stack := localStack(t, "compose.yaml", map[string]string{"plain.yaml": "a: b\n"})
		stack.sopsFiles = []string{"plain.yaml"}
		mustContain(t, stack.decryptSopsFiles(nil), "could not decrypt the file")
	})
}

func assertFileContent(t *testing.T, file, want string) {
	t.Helper()
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", file, got, want)
	}
}

func TestGetFileObjects(t *testing.T) {
	withFile := map[string]any{"file": "a.txt"}
	got, err := getFileObjects(map[string]any{
		"with-file": withFile,
		"external":  map[string]any{"external": true},
	})
	if err != nil {
		t.Fatalf("getFileObjects() error = %v", err)
	}
	if len(got) != 1 || got["with-file"] == nil {
		t.Fatalf("getFileObjects() = %v, want only with-file", got)
	}
	got["with-file"]["name"] = "renamed"
	if withFile["name"] != "renamed" {
		t.Error("getFileObjects() returned a copy, want a reference to the original map")
	}
}

func TestGetFileObjectsErrors(t *testing.T) {
	_, err := getFileObjects(map[string]any{"a": "not-a-map"})
	mustContain(t, err, "invalid compose file: a object must be a map")

	_, err = getFileObjects(map[string]any{"a": map[string]any{"file": 42}})
	mustContain(t, err, "invalid compose file: a file field must be a string")
}

func TestDiscoverSecrets(t *testing.T) {
	tests := []struct {
		name       string
		composeMap map[string]any
		want       []string
	}{
		{"no secrets", map[string]any{}, nil},
		{"secrets not a map", map[string]any{"secrets": []any{"a"}}, nil},
		{"several secrets", map[string]any{"secrets": map[string]any{
			"a": map[string]any{"file": "a.yaml"},
			"b": map[string]any{"file": "../shared/b.yaml"},
			"c": map[string]any{"external": true},
		}}, []string{"shared/b.yaml", "stack/a.yaml"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := discoverSecrets(tt.composeMap, "stack/compose.yaml")
			if err != nil {
				t.Fatalf("discoverSecrets() error = %v", err)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("discoverSecrets() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDiscoverSecretsInvalid(t *testing.T) {
	_, err := discoverSecrets(map[string]any{"secrets": map[string]any{"a": map[string]any{"file": true}}}, "compose.yaml")
	mustContain(t, err, "a file field must be a string")
}

func TestRotateConfigsAndSecrets(t *testing.T) {
	isolate(t, &util.Config{})
	stack := localStack(t, "stack/compose.yaml", map[string]string{
		"stack/app.conf":     "conf",
		"stack/token.txt":    "token",
		"stack/compose.yaml": "",
	})
	composeMap := map[string]any{
		"configs": map[string]any{"app_conf": map[string]any{"file": "app.conf", "name": "old"}},
		"secrets": map[string]any{
			"token":    map[string]any{"file": "token.txt"},
			"external": map[string]any{"external": true},
		},
	}

	if err := stack.rotateConfigsAndSecrets(composeMap); err != nil {
		t.Fatalf("rotateConfigsAndSecrets() error = %v", err)
	}
	configs := composeMap["configs"].(map[string]any)
	secrets := composeMap["secrets"].(map[string]any)
	if got, want := configs["app_conf"].(map[string]any)["name"], "demo-app_conf-"+shortMD5("conf"); got != want {
		t.Errorf("config name = %v, want %v", got, want)
	}
	if got, want := secrets["token"].(map[string]any)["name"], "demo-token-"+shortMD5("token"); got != want {
		t.Errorf("secret name = %v, want %v", got, want)
	}
	if _, renamed := secrets["external"].(map[string]any)["name"]; renamed {
		t.Error("external secret was renamed")
	}
}

func TestRotateConfigsAndSecretsErrors(t *testing.T) {
	isolate(t, &util.Config{})
	stack := localStack(t, "compose.yaml", nil)

	if err := stack.rotateConfigsAndSecrets(map[string]any{}); err != nil {
		t.Errorf("no configs or secrets: error = %v", err)
	}
	err := stack.rotateConfigsAndSecrets(map[string]any{"configs": map[string]any{"c": map[string]any{"file": "missing"}}})
	mustContain(t, err, "could not rotate one or more config files of stack demo")

	err = stack.rotateConfigsAndSecrets(map[string]any{"secrets": map[string]any{"s": map[string]any{"file": "missing"}}})
	mustContain(t, err, "could not rotate one or more secret files of stack demo")
}

func TestRotateObjectsErrors(t *testing.T) {
	isolate(t, &util.Config{})
	stack := localStack(t, "compose.yaml", nil)

	err := stack.rotateObjects(map[string]any{"s": map[string]any{"file": "missing"}}, "secrets")
	mustContain(t, err, "could not read file")

	err = stack.rotateObjects(map[string]any{"s": "not-a-map"}, "secrets")
	mustContain(t, err, "s object must be a map")
}

func TestWriteStack(t *testing.T) {
	stack := localStack(t, "compose.yaml", map[string]string{"compose.yaml": "old"})
	file := filepath.Join(stack.repo.path, "compose.yaml")
	if err := os.Chmod(file, 0o640); err != nil {
		t.Fatal(err)
	}
	composeMap := map[string]any{"services": map[string]any{"web": map[string]any{"image": "nginx"}}}

	if err := stack.writeStack(composeMap); err != nil {
		t.Fatalf("writeStack() error = %v", err)
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := yaml.Unmarshal(content, &got); err != nil {
		t.Fatalf("written file is not yaml: %v", err)
	}
	if !reflect.DeepEqual(got, composeMap) {
		t.Errorf("written content = %v, want %v", got, composeMap)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o640 {
		t.Errorf("file mode = %v, want 0640", info.Mode().Perm())
	}
}

func TestWriteStackErrors(t *testing.T) {
	composeMap := map[string]any{"services": map[string]any{}}

	t.Run("compose file missing", func(t *testing.T) {
		stack := localStack(t, "compose.yaml", nil)
		mustContain(t, stack.writeStack(composeMap), "could not stat compose file")
	})

	t.Run("compose file read-only", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		stack := localStack(t, "compose.yaml", map[string]string{"compose.yaml": "old"})
		if err := os.Chmod(filepath.Join(stack.repo.path, "compose.yaml"), 0o400); err != nil {
			t.Fatal(err)
		}
		mustContain(t, stack.writeStack(composeMap), "could not write compose file")
	})
}

func TestDeployStack(t *testing.T) {
	isolate(t, &util.Config{AlwaysPullContainers: true})
	docker := startFakeDocker(t, true)
	stack := localStack(t, "compose.yaml", map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx\n"})

	if err := stack.deployStack(); err != nil {
		t.Fatalf("deployStack() error = %v", err)
	}
	if got := docker.serviceNames(); !reflect.DeepEqual(got, []string{"demo_web"}) {
		t.Errorf("deployed services = %v, want [demo_web]", got)
	}
}

func TestDeployStackNotSwarmManager(t *testing.T) {
	isolate(t, &util.Config{})
	startFakeDocker(t, false)
	stack := localStack(t, "compose.yaml", map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx\n"})

	mustContain(t, stack.deployStack(), "could not deploy stack demo: this node is not a swarm manager")
}

// test all the possible combinations of config and stack AlwaysPullContainers settings.
func TestResolveImageMode(t *testing.T) {
	tests := []struct {
		name           string
		configPull     bool
		stackPull      *bool
		expectedResult string
	}{
		// Stack setting is unset: falls back to global config
		{"config=false stack=unset", false, nil, "changed"},
		{"config=true  stack=unset", true, nil, "always"},
		// Stack setting is explicit: overrides global config
		{"config=false stack=false", false, boolPtr(false), "changed"},
		{"config=false stack=true", false, boolPtr(true), "always"},
		{"config=true  stack=false", true, boolPtr(false), "changed"},
		{"config=true  stack=true", true, boolPtr(true), "always"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Point the package-level config at a fresh Config value so
			// parallel / sequential runs don't interfere with each other.
			originalConfig := config
			config = &util.Config{AlwaysPullContainers: tt.configPull}
			t.Cleanup(func() { config = originalConfig })

			repo := &stackRepo{name: "test", path: "test", url: "", auth: nil, lock: &sync.Mutex{}, gitRepoObject: nil}
			s := newSwarmStack("test", repo, "main", "docker-compose.yaml", nil, "", false, tt.stackPull)

			got := s.resolveImageMode()
			if got != tt.expectedResult {
				t.Errorf("resolveImageMode() = %q, want %q", got, tt.expectedResult)
			}
		})
	}
}

// Non-file objects are ignored by the rotation
func TestRotateObjectsWithoutFile(t *testing.T) {
	repo := &stackRepo{name: "test", path: "test", url: "", auth: nil, lock: &sync.Mutex{}, gitRepoObject: nil}
	stack := newSwarmStack("test", repo, "main", "docker-compose.yaml", nil, "", false, nil)
	objects := map[string]any{
		"my-secret": map[string]any{"external": true},
		"my-plugin-external-secret": map[string]any{
			"driver": "my-driver", "labels": map[string]string{"my_option": "value"},
		},
	}
	err := stack.rotateObjects(objects, "secrets")
	if err != nil {
		t.Errorf("unexpected error: %s", err)
	}
}

// Secrets are discovered, external secrets are ignored
func TestSecretDiscovery(t *testing.T) {
	repo := &stackRepo{name: "test", path: "test", url: "", auth: nil, lock: &sync.Mutex{}, gitRepoObject: nil}
	stack := newSwarmStack("test", repo, "main", "stacks/docker-compose.yaml", nil, "", false, nil)
	stackString := []byte(`services:
  my-service:
    image: my-image
    secrets:
      - my-secret
      - my-external-secret
secrets:
  my-secret:
    file: secrets/secret.yaml
  my-external-secret:
    external: true
  my-plugin-external-secret:
    driver: my-driver
    labels:
      my_option: value
`)
	composeMap, err := stack.parseStackString(stackString)
	if err != nil {
		t.Errorf("unexpected error: %s", err)
		return
	}
	sopsFiles, err := discoverSecrets(composeMap, stack.composePath)
	if err != nil {
		t.Errorf("unexpected error: %s", err)
		return
	}
	if len(sopsFiles) != 1 {
		t.Errorf("unexpected number of sops files: %d", len(sopsFiles))
		return
	}
	if sopsFiles[0] != "stacks/secrets/secret.yaml" {
		t.Errorf("unexpected sops file: %s", sopsFiles[0])
	}
}
