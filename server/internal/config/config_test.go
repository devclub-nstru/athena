package config

import "testing"

func TestConfigAuthMode(t *testing.T) {
	fullKael := KaelConfig{
		Issuer:       "https://api.kael.devclubxnst.com",
		ClientID:     "kael_id",
		ClientSecret: "kaelsec_secret",
		RedirectURI:  "http://localhost:8080/api/auth/callback",
	}

	tests := []struct {
		name     string
		cfg      Config
		wantMode AuthMode
		wantKey  bool
		wantKael bool
	}{
		{
			name:     "no private key and no kael",
			cfg:      Config{},
			wantMode: AuthModeDisabled,
		},
		{
			name:     "no private key even with full kael",
			cfg:      Config{Kael: fullKael},
			wantMode: AuthModeDisabled,
		},
		{
			name:     "private key only",
			cfg:      Config{Auth: AuthConfig{PrivateKeyPath: "./keys/athena_private.pem"}},
			wantMode: AuthModeKeyOnly,
			wantKey:  true,
		},
		{
			name: "private key with partial kael falls back to key only",
			cfg: Config{
				Auth: AuthConfig{PrivateKeyPath: "./keys/athena_private.pem"},
				Kael: KaelConfig{Issuer: "https://api.kael.devclubxnst.com", ClientID: "kael_id"},
			},
			wantMode: AuthModeKeyOnly,
			wantKey:  true,
		},
		{
			name: "private key and full kael enables both",
			cfg: Config{
				Auth: AuthConfig{PrivateKeyPath: "./keys/athena_private.pem"},
				Kael: fullKael,
			},
			wantMode: AuthModeBoth,
			wantKey:  true,
			wantKael: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.AuthMode(); got != tc.wantMode {
				t.Errorf("AuthMode() = %q, want %q", got, tc.wantMode)
			}
			if got := tc.cfg.AllowsBackupKeyAuth(); got != tc.wantKey {
				t.Errorf("AllowsBackupKeyAuth() = %v, want %v", got, tc.wantKey)
			}
			if got := tc.cfg.AllowsKaelAuth(); got != tc.wantKael {
				t.Errorf("AllowsKaelAuth() = %v, want %v", got, tc.wantKael)
			}
		})
	}
}
