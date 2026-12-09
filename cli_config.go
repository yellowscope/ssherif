package main

import "ssherif/internal/config"

func loadCLIConfig(flagPath string) (string, *config.Config, error) {
	path, err := config.ResolvePath(flagPath)
	if err != nil {
		return "", nil, err
	}
	cfg, _, err := config.Load(path)
	if err != nil {
		return "", nil, err
	}
	return path, cfg, nil
}
