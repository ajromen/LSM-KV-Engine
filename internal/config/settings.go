package config

var settingsInstance *Config

func createSettings(config *Config) {
	settingsInstance = config
}

func GetSettings() *Config {
	if settingsInstance == nil {
		// GetSettings has no error return; callers that need guaranteed settings
		// go through LoadConfig or NewEngine, which surface configuration errors.
		cfg, _ := NewDefaultConfig()
		createSettings(cfg)
	}
	return settingsInstance
}

// should only be used for test to change global settings
func TESTSetSettings(config *Config) {
	settingsInstance = config
}
