package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tzhnahida/VocabLock/internal/log"
	"gopkg.in/yaml.v3"
)

// ——— App config ———

type AppConfig struct {
	ActiveLang    string `yaml:"active_lang"`
	InterfaceLang string `yaml:"interface_lang"`
	// AIExplanationLang is the language the model writes explanations in. It is
	// deliberately independent from InterfaceLang: a Japanese UI can study
	// Chinese and still want Chinese explanations, or the other way round.
	// Empty means "use the course language's prompt_context.explanation_lang".
	AIExplanationLang string `yaml:"ai_explanation_lang"`
	MockMode          bool   `yaml:"mock_mode"`
	Server            struct {
		Host string `yaml:"host"`
	} `yaml:"server"`
	DailyTarget         int     `yaml:"daily_target"`
	DailyTimeTarget     int     `yaml:"daily_time_target"` // minutes per day; unlock when time spent >= this
	MinAccuracy         float64 `yaml:"min_accuracy"`
	PassiveEnabled      bool    `yaml:"passive_enabled"`
	PassiveMinInterval  int     `yaml:"passive_min_interval"`
	PassiveMaxInterval  int     `yaml:"passive_max_interval"`
	EscapePassword      string  `yaml:"escape_password"`
	EscapePasswordLimit int     `yaml:"escape_password_limit"`
	EscapeClickLimit    int     `yaml:"escape_click_limit"`
	// LanguageLocked freezes the course language once it has been initialised.
	// Switching it is only allowed through POST /config/language/init, which
	// re-runs the setup for the new language instead of silently mixing vaults.
	LanguageLocked  bool `yaml:"language_locked"`
	AutoStart       bool `yaml:"auto_start"`
	AutoExpandWords bool `yaml:"auto_expand_words"`
	ExpandBatchSize int  `yaml:"expand_batch_size"`
	// Grammar grows with the vocabulary, not with wall-clock days: every
	// GrammarUnlockEvery studied words unlock GrammarUnlockBatch new points.
	// Zero disables milestone growth.
	GrammarUnlockEvery int    `yaml:"grammar_unlock_every"`
	GrammarUnlockBatch int    `yaml:"grammar_unlock_batch"`
	Theme              string `yaml:"theme"`
	// Assignment cadence
	Assignment AssignmentConfig `yaml:"assignment"`
	// Time budget
	SessionTimeBudget  int      `yaml:"session_time_budget"`   // minutes
	MaxSlowTypeRatio   float64  `yaml:"max_slow_type_ratio"`   // 0.0–1.0
	Sm2MaxIntervalDays int      `yaml:"sm2_max_interval_days"` // default 180
	AI                 AIConfig `yaml:"ai"`
	// ContentDir is the root of installable content packs (dictionaries, word
	// lists). Relative paths resolve against the working directory.
	ContentDir string `yaml:"content_dir"`
	// Learner profile (created by onboarding, edited by settings).
	LearnerGoal         string   `yaml:"learner_goal"`
	LearnerLevel        string   `yaml:"learner_level"`
	LearnerDailyMinutes int      `yaml:"learner_daily_minutes"`
	LearnerPreferences  []string `yaml:"learner_preferences"`
	OnboardingDone      bool     `yaml:"onboarding_done"`
}

// ——— AI config ———

type AIConfig struct {
	BaseURL string `yaml:"base_url"`
	APIKey  string `yaml:"api_key"`
	Model   string `yaml:"model"`
}

// ——— TTS config ———

type TTSConfig struct {
	TTS struct {
		CacheLimit    int                    `yaml:"cache_limit"`
		FallbackOrder []string               `yaml:"fallback_order"`
		Providers     map[string]TTSProvider `yaml:"providers"`
	} `yaml:"tts"`
}

type TTSProvider struct {
	Binary string            `yaml:"binary"`
	Args   []string          `yaml:"args"`
	Format string            `yaml:"format"`
	Voices map[string]string `yaml:"voices"`
}

// ——— Dict config ———

type DictConfig struct {
	Dict struct {
		Providers map[string]DictProvider `yaml:"providers"`
	} `yaml:"dict"`
}

type DictProvider struct {
	Lang        string   `yaml:"lang"`
	Binary      string   `yaml:"binary"`
	Args        []string `yaml:"args"`
	Format      string   `yaml:"format"`
	ExamLevels  bool     `yaml:"exam_levels"` // dict returns level field (JLPT/HSK/etc.)
	HealthCheck struct {
		Skip   bool     `yaml:"skip"`
		Custom []string `yaml:"custom"`
	} `yaml:"health_check"`
}

// ——— Pronounce config ———

type PronounceConfig struct {
	Pronounce struct {
		Providers map[string]PronounceProvider `yaml:"providers"`
	} `yaml:"pronounce"`
}

type PronounceProvider struct {
	Lang   string   `yaml:"lang"`
	Binary string   `yaml:"binary"`
	Args   []string `yaml:"args"`
}

// ——— ASR config ———

// ASRConfig selects the local speech-to-text provider. It is optional;
// spoken free-form answers are disabled when no provider is configured.
type ASRConfig struct {
	ASR struct {
		Provider  string                 `yaml:"provider"`
		Providers map[string]ASRProvider `yaml:"providers"`
	} `yaml:"asr"`
}

// ASRProvider configures one whisper.cpp-compatible binary.
type ASRProvider struct {
	Binary     string   `yaml:"binary"`
	Model      string   `yaml:"model"`
	Language   string   `yaml:"language"` // empty or auto = autodetect
	Threads    int      `yaml:"threads"`
	TimeoutSec int      `yaml:"timeout_sec"`
	Args       []string `yaml:"args"`       // optional; {audio} {model} {out} {language}
	ExtraArgs  []string `yaml:"extra_args"` // appended to the default command
}

// ——— Assignment config ———

type AssignmentConfig struct {
	CadenceDays   int  `yaml:"cadence_days"`
	CadenceCount  int  `yaml:"cadence_count"`
	MaxPerSession int  `yaml:"max_per_session"`
	AIRecommend   bool `yaml:"ai_recommend"`
}

// ——— Language config ———

type LanguageConfig struct {
	Lang struct {
		Code        string `yaml:"code"`
		DisplayName string `yaml:"display_name"`
		NativeName  string `yaml:"native_name"`
	} `yaml:"lang"`
	TTS struct {
		Provider string `yaml:"provider"`
		Voice    string `yaml:"voice"`
	} `yaml:"tts"`
	Dict struct {
		Provider string `yaml:"provider"`
	} `yaml:"dict"`
	Pronounce struct {
		Provider string `yaml:"provider"`
	} `yaml:"pronounce"`
	QuestionTypes []string `yaml:"question_types"`
	PromptContext struct {
		TeacherRole       string            `yaml:"teacher_role"`
		ExplanationLang   string            `yaml:"explanation_lang"`
		LevelDescriptions map[string]string `yaml:"level_descriptions"`
	} `yaml:"prompt_context"`
	WordFieldsBase    []WordFieldDef `yaml:"word_fields_base"`
	WordFieldsDLC     []WordFieldDLC `yaml:"word_fields_dlc"`
	GrammarFieldsBase []WordFieldDef `yaml:"grammar_fields_base"`
	GrammarFieldsDLC  []WordFieldDLC `yaml:"grammar_fields_dlc"`
}

type WordFieldDef struct {
	Key     string   `yaml:"key" json:"key"`
	Label   string   `yaml:"label" json:"label"`
	Type    string   `yaml:"type" json:"type"` // text, select, number
	Options []string `yaml:"options,omitempty" json:"options,omitempty"`
}

type WordFieldDLC struct {
	Category string         `yaml:"category" json:"category"`
	Label    string         `yaml:"label" json:"label"`
	Fields   []WordFieldDef `yaml:"fields" json:"fields"`
}

// ——— Aggregate holder ———

type Config struct {
	App       AppConfig
	TTS       TTSConfig
	Dict      DictConfig
	Pronounce PronounceConfig
	ASR       ASRConfig
	Languages map[string]*LanguageConfig // key = language code
}

// secretsConfig is stored separately from app.yaml so config dumps/backups
// do not leak provider API keys.
type secretsConfig struct {
	AI struct {
		APIKey string `yaml:"api_key"`
	} `yaml:"ai"`
}

func Load(configDir string) (*Config, error) {
	cfg := &Config{
		App: AppConfig{
			ActiveLang:          "",
			InterfaceLang:       "",
			DailyTarget:         20,
			MinAccuracy:         0.8,
			PassiveEnabled:      true,
			PassiveMinInterval:  25,
			PassiveMaxInterval:  60,
			EscapePasswordLimit: 1,
			EscapeClickLimit:    2,
			AutoExpandWords:     true,
			ExpandBatchSize:     10,
			GrammarUnlockEvery:  20,
			GrammarUnlockBatch:  2,
			Sm2MaxIntervalDays:  180,
			Theme:               "vs-dark",
			ContentDir:          "content",
			AI: AIConfig{
				BaseURL: "https://api.deepseek.com",
				Model:   "deepseek-chat",
			},
		},
		Languages: make(map[string]*LanguageConfig),
	}
	cfg.App.Server.Host = "127.0.0.1"

	// app.yaml (optional — defaults above are sufficient for auto-test mode).
	// A file that exists but does not parse is a real error: silently running
	// on defaults would hide a typo behind "why did my settings disappear".
	if err := loadYAML(filepath.Join(configDir, "app.yaml"), &cfg.App); err != nil {
		return nil, fmt.Errorf("app.yaml: %w", err)
	}

	// asr.yaml (optional — local ASR stays disabled when absent)
	if err := loadYAML(filepath.Join(configDir, "asr.yaml"), &cfg.ASR); err != nil {
		return nil, fmt.Errorf("asr.yaml: %w", err)
	}
	legacyAPIKey := cfg.App.AI.APIKey

	// secrets.yaml (optional — takes precedence over a legacy key in app.yaml)
	var sec secretsConfig
	if err := loadYAML(filepath.Join(configDir, "secrets.yaml"), &sec); err != nil && !os.IsNotExist(err) {
		log.Warn("config", "secrets.yaml: %v", err)
	}
	if sec.AI.APIKey != "" {
		cfg.App.AI.APIKey = sec.AI.APIKey
	}

	// Migrate a legacy plaintext key out of app.yaml on first load. This keeps
	// existing installs working while moving the secret to secrets.yaml.
	if legacyAPIKey != "" {
		if err := cfg.SaveAppConfig(configDir); err != nil {
			log.Warn("config", "migrate API key to secrets.yaml: %v", err)
		}
	}

	// Env var overrides (keeps secrets out of committed yaml)
	if v := os.Getenv("VOCABLOCK_AI_KEY"); v != "" {
		cfg.App.AI.APIKey = v
	}
	if v := os.Getenv("VOCABLOCK_AI_BASE_URL"); v != "" {
		cfg.App.AI.BaseURL = v
	}
	if v := os.Getenv("VOCABLOCK_AI_MODEL"); v != "" {
		cfg.App.AI.Model = v
	}

	// tts.yaml (optional — community-provided TTS binary)
	if err := loadYAML(filepath.Join(configDir, "tts.yaml"), &cfg.TTS); err != nil {
		return nil, fmt.Errorf("tts.yaml: %w", err)
	}

	// dict.yaml (optional — community-provided dictionary binary)
	if err := loadYAML(filepath.Join(configDir, "dict.yaml"), &cfg.Dict); err != nil {
		return nil, fmt.Errorf("dict.yaml: %w", err)
	}

	// pronounce.yaml (optional — nil provider means not configured)
	if err := loadYAML(filepath.Join(configDir, "pronounce.yaml"), &cfg.Pronounce); err != nil {
		return nil, fmt.Errorf("pronounce.yaml: %w", err)
	}

	// languages/*.yaml
	langDir := filepath.Join(configDir, "languages")
	entries, err := os.ReadDir(langDir)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read languages dir: %w", err)
		}
	} else {
		for _, e := range entries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
				continue
			}
			var lc LanguageConfig
			if err := loadYAML(filepath.Join(langDir, e.Name()), &lc); err != nil {
				return nil, err
			}
			cfg.Languages[lc.Lang.Code] = &lc
		}
	}

	// Recover missing active language from _languages template (skip on first run)
	if cfg.App.ActiveLang != "" && len(cfg.Languages) > 0 {
		if _, ok := cfg.Languages[cfg.App.ActiveLang]; !ok {
			if lc := InstallTemplate(configDir, cfg.App.ActiveLang); lc != nil {
				cfg.Languages[cfg.App.ActiveLang] = lc
				log.Warn("config", "recovered active language %q from template", cfg.App.ActiveLang)
			}
		}
	}

	// Validation
	if errs := cfg.Validate(); len(errs) > 0 {
		for _, e := range errs {
			log.Warn("config", "config error: %v", e)
		}
		return nil, fmt.Errorf("%d config validation error(s)", len(errs))
	}

	return cfg, nil
}

// ReadTemplate reads a _languages template without side effects.
// Returns nil if the file doesn't exist. Does NOT copy to languages/.
func ReadTemplate(configDir, code string) *LanguageConfig {
	templatePath := filepath.Join(configDir, "_languages", code+".yaml")
	data, err := os.ReadFile(templatePath)
	if err != nil {
		return nil
	}
	var lc LanguageConfig
	if err := yaml.Unmarshal(data, &lc); err != nil {
		return nil
	}
	return &lc
}

// SafeLanguageCode normalises a language code for use as a file name. It
// rejects separators, traversal and anything outside [A-Za-z0-9_-] so a config
// value cannot escape the languages directory.
func SafeLanguageCode(code string) (string, bool) {
	code = strings.TrimSpace(code)
	if code == "" || code != filepath.Base(code) || code == "." || code == ".." {
		return "", false
	}
	for _, r := range code {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !ok {
			return "", false
		}
	}
	return code, true
}

// InstallTemplate copies configs/_languages/<code>.yaml into languages/<code>.yaml
// and returns the parsed copy. The write is intentional (first use of a new
// course) but the old name hid it, so the name says so now.
func InstallTemplate(configDir, code string) *LanguageConfig {
	if safe, ok := SafeLanguageCode(code); ok {
		code = safe
	} else {
		log.Warn("config", "reject unsafe language code %q", code)
		return nil
	}
	// Try file first. filepath.Base is belt-and-braces for path scanners.
	base := filepath.Base(code)
	templatePath := filepath.Join(configDir, "_languages", base+".yaml")
	if data, err := os.ReadFile(templatePath); err == nil {
		activeDir := filepath.Join(configDir, "languages")
		os.MkdirAll(activeDir, 0755)
		if err := os.WriteFile(filepath.Join(activeDir, base+".yaml"), data, 0644); err != nil {
			log.Debug("config", "recover language %q: %v", code, err)
			return nil
		}
		var lc LanguageConfig
		if err := yaml.Unmarshal(data, &lc); err != nil {
			return nil
		}
		return &lc
	}
	// Fallback: built-in minimal config for known languages
	if lc := BuiltinLanguage(code); lc != nil {
		return lc
	}
	return nil
}

// BuiltinLanguage returns a minimal built-in language config for zero-config mode.
// Works without any YAML template files on disk. Supported: ja, zh, en, ko.
func BuiltinLanguage(code string) *LanguageConfig {
	makeLC := func(c, dn, nn, tr, el string, qts []string) *LanguageConfig {
		lc := &LanguageConfig{QuestionTypes: qts}
		lc.Lang.Code = c
		lc.Lang.DisplayName = dn
		lc.Lang.NativeName = nn
		lc.PromptContext.TeacherRole = tr
		lc.PromptContext.ExplanationLang = el
		lc.PromptContext.LevelDescriptions = map[string]string{"beginner": c, "intermediate": c, "advanced": c}
		return lc
	}
	switch code {
	case "ja":
		return makeLC("ja", "日本語", "日语", "日本語教師", "zh-CN",
			[]string{"choice", "fill", "spelling", "pronounce", "meaning", "listening", "reading_comp", "grammar", "read_word", "read_sentence", "inflection"})
	case "zh":
		return makeLC("zh", "中文", "中文", "中文教师", "zh-CN",
			[]string{"choice", "fill", "spelling", "pronounce", "meaning", "listening", "reading_comp", "grammar", "read_word", "read_sentence"})
	case "en":
		return makeLC("en", "English", "English", "English Teacher", "zh-CN",
			[]string{"choice", "fill", "spelling", "pronounce", "meaning"})
	case "ko":
		return makeLC("ko", "한국어", "韩语", "한국어 교사", "zh-CN",
			[]string{"choice", "fill", "spelling", "pronounce", "meaning", "listening", "reading_comp", "grammar", "read_word", "read_sentence"})
	}
	return nil
}

func (c *Config) SaveAppConfig(configDir string) error {
	apiKey := strings.TrimSpace(c.App.AI.APIKey)

	// app.yaml never contains the API key.
	app := c.App
	app.AI.APIKey = ""
	data, err := yaml.Marshal(&app)
	if err != nil {
		return fmt.Errorf("marshal app config: %w", err)
	}

	secretsPath := filepath.Join(configDir, "secrets.yaml")
	if apiKey != "" {
		var sec secretsConfig
		sec.AI.APIKey = apiKey
		sdata, err := yaml.Marshal(&sec)
		if err != nil {
			return fmt.Errorf("marshal secrets: %w", err)
		}
		if err := writePrivateFile(secretsPath, sdata); err != nil {
			return fmt.Errorf("write secrets.yaml: %w", err)
		}
	} else if err := os.Remove(secretsPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove secrets.yaml: %w", err)
	}

	path := filepath.Join(configDir, "app.yaml")
	if err := writePrivateFile(path, data); err != nil {
		return fmt.Errorf("write app.yaml: %w", err)
	}
	return nil
}

func writePrivateFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	return os.Chmod(path, 0600)
}

func loadYAML(path string, v interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if err := yaml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return nil
}
