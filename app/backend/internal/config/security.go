package config

func LoadInit() (AppEnv, string, error) {
	env, err := LoadAppEnv()
	if err != nil {
		return "", "", err
	}
	path, err := Required("JWT_KEY_PATH")
	return env, path, err
}
