package auth

import (
	"crypto/hkdf"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const metadataRoot = "/.well-known/oauth-protected-resource"

const (
	defaultWorkOSBaseURL = "https://api.workos.com"
	webCallbackPath      = "/auth/web/callback"
	webKeyInfo           = "simplegoapp auth web sign-in v1"
	minWebSecret         = 32

	appCallbackPath = "/auth/app/callback"
	appKeyInfo      = "simplegoapp auth app sign-in v1"
	maxAppRedirect  = 200 // bytes
)

// appScheme matches a phone app's own scheme and its colon, as written:
// url.Parse lower-cases a scheme.
var appScheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]{0,31}:`)

type settings struct {
	issuer        string
	resource      string
	jwksURL       string
	metadataURL   string
	metadataPaths []string
	publicPaths   []string
	allowed       []string // who may sign in, lower-cased and sorted; nil: anyone

	clientID, apiKey string
	webKey           []byte // the flow cookie's AES-256 key; nil when web sign-in is off
	checkKey         []byte // keys the check bytes; nil when web sign-in is off
	workosBaseURL    string
	redirectURI      string

	appKey      []byte // the app sign-in state's AES-256 key; nil when web sign-in is off
	appRedirect string // where a phone sign-in ends, auth_app_redirect_uri; "" when not set
	appCallback string // the phone flow's WorkOS redirect target
}

func readConfig(config map[string]interface{}) settings {
	provider, _ := config["auth_provider"].(string)
	issuer, _ := config["auth_issuer"].(string)
	resource, _ := config["auth_resource"].(string)
	jwksURL, _ := config["auth_jwks_url"].(string)

	switch provider {
	case "workos":
	case "":
		panic("auth: auth_provider must be set (workos)")
	default:
		panic(fmt.Sprintf("auth: unknown auth_provider %q (want workos)", provider))
	}

	if issuer == "" {
		panic("auth: auth_issuer must be set")
	}
	if !isAbsoluteURL(issuer) {
		panic("auth: auth_issuer must be an absolute URL")
	}
	if strings.HasSuffix(issuer, "/") {
		panic("auth: auth_issuer must not end in /")
	}

	if resource == "" {
		panic("auth: auth_resource must be set")
	}
	if !isAbsoluteURL(resource) {
		panic("auth: auth_resource must be an absolute URL")
	}
	u, _ := url.Parse(resource)

	if jwksURL == "" {
		jwksURL = issuer + "/oauth2/jwks"
	} else if !isAbsoluteURL(jwksURL) {
		panic("auth: auth_jwks_url must be an absolute URL")
	}

	if os.Getenv("ENV") == "PRODUCTION" {
		for _, c := range []struct{ key, value string }{
			{"auth_issuer", issuer},
			{"auth_resource", resource},
			{"auth_jwks_url", jwksURL},
		} {
			if !strings.HasPrefix(c.value, "https://") {
				panic("auth: in production " + c.key + " must start with https://")
			}
		}
	}

	paths := []string{metadataRoot}
	metadataURL := u.Scheme + "://" + u.Host + metadataRoot
	if u.Path != "" && u.Path != "/" {
		paths = append(paths, metadataRoot+u.Path)
		metadataURL += u.EscapedPath()
	}

	s := settings{
		issuer:        issuer,
		resource:      resource,
		jwksURL:       jwksURL,
		metadataURL:   metadataURL,
		metadataPaths: paths,
		publicPaths:   append([]string{"/health"}, paths...),
		redirectURI:   u.Scheme + "://" + u.Host + webCallbackPath,
		appCallback:   u.Scheme + "://" + u.Host + appCallbackPath,
	}
	s.allowed = readAllowed(config)
	readWebConfig(config, &s)

	s.appRedirect, _ = config["auth_app_redirect_uri"].(string)
	if s.appRedirect != "" && !isAppRedirect(s.appRedirect) {
		panic("auth: auth_app_redirect_uri must be a URL of the phone app's own scheme with no ? or #, at most 200 bytes")
	}
	return s
}

// readWebConfig fills the web sign-in settings; s.allowed must be set. Its
// checks run only when auth_client_id is set, so an app without web sign-in
// starts whatever the other web keys hold.
func readWebConfig(config map[string]interface{}, s *settings) {
	s.clientID, _ = config["auth_client_id"].(string)
	s.apiKey, _ = config["auth_api_key"].(string)
	secret, _ := config["auth_web_secret"].(string)
	s.workosBaseURL, _ = config["auth_workos_base_url"].(string)
	if s.workosBaseURL == "" {
		s.workosBaseURL = defaultWorkOSBaseURL
	}
	if s.clientID == "" {
		return
	}

	if s.apiKey == "" {
		panic("auth: auth_api_key must be set with auth_client_id")
	}
	if secret == "" {
		panic("auth: auth_web_secret must be set with auth_client_id")
	}
	if len(secret) < minWebSecret {
		panic("auth: auth_web_secret must be at least 32 bytes")
	}
	if os.Getenv("ENV") == "PRODUCTION" && !strings.HasPrefix(s.workosBaseURL, "https://") {
		panic("auth: in production auth_workos_base_url must start with https://")
	}

	key, err := hkdf.Key(sha256.New, []byte(secret), nil, webKeyInfo, 32)
	if err != nil {
		panic(fmt.Sprintf("auth: deriving the web sign-in key: %v", err))
	}
	s.webKey = key

	key, err = hkdf.Key(sha256.New, []byte(secret), nil, appKeyInfo, 32)
	if err != nil {
		panic(fmt.Sprintf("auth: deriving the app sign-in key: %v", err))
	}
	s.appKey = key

	// The list is part of the key, so a change to it refuses every earlier
	// session without a read.
	info := checkKeyInfo + "\n" + strings.Join(s.allowed, "\n")
	key, err = hkdf.Key(sha256.New, []byte(secret), nil, info, 32)
	if err != nil {
		panic(fmt.Sprintf("auth: deriving the check key: %v", err))
	}
	s.checkKey = key
}

// isAppRedirect reports whether value can be the phone's return address: a URL
// only an app opens, to which a query can be added as it stands.
func isAppRedirect(value string) bool {
	if len(value) > maxAppRedirect || strings.ContainsAny(value, "?#") {
		return false
	}
	switch appScheme.FindString(value) {
	case "", "http:", "https:", "javascript:", "data:", "file:", "about:":
		return false
	}
	_, err := url.Parse(value)
	return err == nil
}

func isAbsoluteURL(value string) bool {
	if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
		return false
	}
	if strings.ContainsAny(value, "?#") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}
