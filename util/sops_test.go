package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/m-adawi/swarm-cd/internal/sopstest"
)

func TestDecryptFile(t *testing.T) {
	plain := "password: hunter2\n"
	file := filepath.Join(t.TempDir(), "secret.yaml")
	if err := os.WriteFile(file, sopstest.EncryptYAML(t, []byte(plain)), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := DecryptFile(file); err != nil {
		t.Fatalf("DecryptFile() error = %v", err)
	}

	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != plain {
		t.Errorf("decrypted content = %q, want %q", got, plain)
	}
}

func TestDecryptFileNotEncrypted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plain.yaml")
	if err := os.WriteFile(file, []byte("password: hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := DecryptFile(file)
	if err == nil || !strings.Contains(err.Error(), "could not decrypt the file") {
		t.Errorf("DecryptFile() error = %v, want decrypt error", err)
	}
}

func TestDecryptFileMissing(t *testing.T) {
	err := DecryptFile(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil || !strings.Contains(err.Error(), "could not decrypt the file") {
		t.Errorf("DecryptFile() error = %v, want decrypt error", err)
	}
}

func TestDecryptFileReadOnly(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	file := filepath.Join(t.TempDir(), "secret.yaml")
	if err := os.WriteFile(file, sopstest.EncryptYAML(t, []byte("a: b\n")), 0o400); err != nil {
		t.Fatal(err)
	}
	err := DecryptFile(file)
	if err == nil || !strings.Contains(err.Error(), "could not write the file") {
		t.Errorf("DecryptFile() error = %v, want open error", err)
	}
}

func TestGetFileFormat(t *testing.T) {
	type args struct {
		filename string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "yaml",
			args: args{
				filename: "/path/to/test.yaml",
			},
			want: "yaml",
		},
		{
			name: "json",
			args: args{
				filename: "/path/to/test.json",
			},
			want: "json",
		},
		{
			name: "ini",
			args: args{
				filename: "/path/to/test.ini",
			},
			want: "ini",
		},
		{
			name: "dotenv extension",
			args: args{
				filename: "/path/to/test.env",
			},
			want: "dotenv",
		},
		{
			name: "dotenv alone",
			args: args{
				filename: "/path/to/.env",
			},
			want: "dotenv",
		},
		{
			name: "binary",
			args: args{
				filename: "/path/to/test.whatever",
			},
			want: "binary",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := getFileFormat(tt.args.filename); got != tt.want {
				t.Errorf("getFileFormat() = %v, want %v", got, tt.want)
			}
		})
	}
}
