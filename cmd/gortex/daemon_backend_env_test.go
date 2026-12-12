package main

import (
	"strings"
	"testing"

	"github.com/zzet/gortex/internal/config"
)

// TestDaemonBackendFlagDefaultEmpty (issue #36,
// R3-default-flag-empty-readers): the --backend flag registers with an
// empty default; the empty string means "not set" and is only meaningful
// through resolveDaemonBackend, which maps it to sqlite. This pins both
// halves of the contract: the registered flag default, and the resolver's
// empty handling on its sole consumer path.
func TestDaemonBackendFlagDefaultEmpty(t *testing.T) {
	f := daemonStartCmd.Flags().Lookup("backend")
	if f == nil {
		t.Fatalf("--backend flag not registered on daemon start")
	}
	if f.DefValue != "" {
		t.Fatalf("--backend default = %q, want empty (empty means sqlite via resolveDaemonBackend)", f.DefValue)
	}
	if got := resolveDaemonBackend(f.DefValue, "", nil); got != "sqlite" {
		t.Fatalf("resolveDaemonBackend(%q) = %q, want sqlite", f.DefValue, got)
	}
}

func TestResolveDaemonBackendPrecedence(t *testing.T) {
	tests := []struct {
		name string
		flag string
		env  string
		gc   *config.GlobalConfig
		want string
	}{
		{
			name: "flag wins over env and config",
			flag: "sqlite",
			env:  "memory",
			gc:   &config.GlobalConfig{Daemon: config.DaemonConfig{Backend: "mem"}},
			want: "sqlite",
		},
		{
			name: "env wins over config",
			flag: "",
			env:  "memory",
			gc:   &config.GlobalConfig{Daemon: config.DaemonConfig{Backend: "mem"}},
			want: "memory",
		},
		{
			name: "config applies when flag and env are empty",
			flag: "",
			env:  "",
			gc:   &config.GlobalConfig{Daemon: config.DaemonConfig{Backend: "memory"}},
			want: "memory",
		},
		{
			name: "nil config falls through to the sqlite default",
			flag: "",
			env:  "",
			gc:   nil,
			want: "sqlite",
		},
		{
			name: "empty config backend falls through to the sqlite default",
			flag: "",
			env:  "",
			gc:   &config.GlobalConfig{},
			want: "sqlite",
		},
		{
			name: "empty env value is ignored, config applies",
			flag: "",
			env:  "   ",
			gc:   &config.GlobalConfig{Daemon: config.DaemonConfig{Backend: "memory"}},
			want: "memory",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveDaemonBackend(tt.flag, tt.env, tt.gc)
			if got != tt.want {
				t.Fatalf("resolveDaemonBackend(%q, %q, %+v) = %q, want %q",
					tt.flag, tt.env, tt.gc, got, tt.want)
			}
		})
	}
}

// TestValidateDaemonBackendRefusesMemoryWithContractAnalysis pins the
// preflight that keeps a memory-backed daemon from indexing every tracked
// repo and only then failing on contract analysis's sqlite requirement. The
// memory backend is supported only alongside the existing
// GORTEX_ASYNC_CONTRACTS=0 opt-out, and the refusal has to name the backend,
// the sqlite alternative and that opt-out.
func TestValidateDaemonBackendRefusesMemoryWithContractAnalysis(t *testing.T) {
	tests := []struct {
		name    string
		flag    string
		store   string
		async   string
		gc      *config.GlobalConfig
		wantErr bool
	}{
		{name: "default sqlite", wantErr: false},
		{name: "explicit sqlite flag", flag: "sqlite", wantErr: false},
		{name: "sqlite via env", store: "sqlite", wantErr: false},
		{name: "memory via flag without opt-out", flag: "memory", wantErr: true},
		{name: "memory via env without opt-out", store: "memory", wantErr: true},
		{name: "memory alias via config", gc: &config.GlobalConfig{Daemon: config.DaemonConfig{Backend: "in-memory"}}, wantErr: true},
		{name: "memory via flag with opt-out", flag: "memory", async: "0", wantErr: false},
		{name: "memory via env with opt-out", store: "memory", async: "0", wantErr: false},
		{name: "opt-out only accepts 0", flag: "memory", async: "false", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GORTEX_STORE", tc.store)
			t.Setenv("GORTEX_ASYNC_CONTRACTS", tc.async)
			defer func(prev string) { daemonBackend = prev }(daemonBackend)
			daemonBackend = tc.flag
			err := validateDaemonBackend(tc.gc)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("validateDaemonBackend = nil, want a refusal")
				}
				for _, want := range []string{"memory", "sqlite", "GORTEX_ASYNC_CONTRACTS=0"} {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("refusal %q does not name %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("validateDaemonBackend = %v, want nil", err)
			}
		})
	}
}
