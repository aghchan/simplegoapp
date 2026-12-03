package app

import (
	"os"
	"reflect"

	"gopkg.in/yaml.v3"
)

func loadConfig(config interface{}) map[string]interface{} {
	configFile := "config.yml"
	if os.Getenv("ENV") != "PRODUCTION" {
		configFile = "local.yml"
	}

	f, err := os.ReadFile(configFile)
	if err != nil {
		panic("loading config file: " + err.Error())
	}

	err = yaml.Unmarshal(f, config)
	if err != nil {
		panic("unmarshaling config file: " + err.Error())
	}

	return flattenConfig(config)
}

// a set, non-empty env: variable replaces the YAML value in the struct and the
// map; otherwise the YAML value is exported to that variable
func flattenConfig(config interface{}) map[string]interface{} {
	configs := make(map[string]interface{})

	cfg := reflect.ValueOf(config).Elem()
	for i := 0; i < cfg.NumField(); i++ {
		field := cfg.Field(i)
		for j := 0; j < field.Type().NumField(); j++ {
			innerField := field.Type().Field(j)
			value := field.Field(j)
			key := innerField.Tag.Get("config")
			env := innerField.Tag.Get("env")
			if env != "" {
				if value.Kind() != reflect.String {
					panic("config: " + cfg.Type().Field(i).Name + "." + innerField.Name + " has an env tag but is not a string")
				}

				if v, ok := os.LookupEnv(env); ok && v != "" {
					value.SetString(v)
				} else {
					os.Setenv(env, value.String())
				}
			}

			configs[key] = value.Interface()
		}
	}

	return configs
}
