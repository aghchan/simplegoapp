// Package auth verifies sign-in tokens issued by an external authorization
// server and publishes the protected-resource metadata clients use to find it.
package auth

import "github.com/aghchan/simplegoapp/pkg/logger"

// ResourceMetadata is the protected-resource metadata document (RFC 9728).
type ResourceMetadata struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	BearerMethods        []string `json:"bearer_methods_supported"`
}

type Service interface {
	ResourceMetadata() ResourceMetadata
	// MetadataPaths are the public paths serving the metadata document.
	MetadataPaths() []string
}

type service struct {
	settings
	logger logger.Logger
}

// NewService reads config and panics on a misconfiguration. It fetches nothing.
func NewService(config map[string]interface{}, logger logger.Logger) Service {
	return &service{settings: readConfig(config), logger: logger}
}

func (this *service) ResourceMetadata() ResourceMetadata {
	return ResourceMetadata{
		Resource:             this.resource,
		AuthorizationServers: []string{this.issuer},
		BearerMethods:        []string{"header"},
	}
}

func (this *service) MetadataPaths() []string {
	return append([]string(nil), this.metadataPaths...)
}
