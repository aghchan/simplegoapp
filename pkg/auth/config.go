package auth

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const metadataRoot = "/.well-known/oauth-protected-resource"

type settings struct {
	issuer        string
	resource      string
	jwksURL       string
	metadataURL   string
	metadataPaths []string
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
	if strings.HasSuffix(issuer, "/") {
		panic("auth: auth_issuer must not end in /")
	}
	if iu, err := url.Parse(issuer); err != nil || iu.Scheme == "" || iu.Host == "" {
		panic("auth: auth_issuer must be an absolute URL")
	}

	if resource == "" {
		panic("auth: auth_resource must be set")
	}
	u, err := url.Parse(resource)
	if err != nil || u.Scheme == "" || u.Host == "" {
		panic("auth: auth_resource must be an absolute URL")
	}

	if jwksURL == "" {
		jwksURL = issuer + "/oauth2/jwks"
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

	return settings{
		issuer:        issuer,
		resource:      resource,
		jwksURL:       jwksURL,
		metadataURL:   metadataURL,
		metadataPaths: paths,
	}
}
