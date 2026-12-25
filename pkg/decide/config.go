package decide

const defaultBaseURL = "https://openrouter.ai/api/alpha/decisions"

type settings struct {
	apiKey, model, baseURL string
}

// readConfig reads the decide_ keys from the app's flat config map. An empty
// decide_base_url means the default.
func readConfig(config map[string]interface{}) settings {
	apiKey, _ := config["decide_api_key"].(string)
	model, _ := config["decide_model"].(string)
	baseURL, _ := config["decide_base_url"].(string)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	return settings{apiKey: apiKey, model: model, baseURL: baseURL}
}
