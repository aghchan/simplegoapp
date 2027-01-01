package main

import (
	"io/fs"
	"os"

	apiv1 "github.com/aghchan/simplegoapp/api/v1"
	"github.com/aghchan/simplegoapp/app"
	controller "github.com/aghchan/simplegoapp/app/controller/example"
	ordersctrl "github.com/aghchan/simplegoapp/app/controller/orders"
	"github.com/aghchan/simplegoapp/domain/example"
	"github.com/aghchan/simplegoapp/domain/example2"
	"github.com/aghchan/simplegoapp/domain/orders"
	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/ticketmaster"
	"github.com/aghchan/simplegoapp/pkg/twilio"
)

type config struct {
	Test struct {
		Field1 string `yaml:"field1" config:"test_field1"`
		Field2 string `yaml:"field2" config:"test_field2"`
	} `yaml:"test"`
	Twilio struct {
		PhoneNumber string `yaml:"phone_number" config:"twilio_number" env:"TWILIO_PHONE_NUMBER"`
	} `yaml:"twilio"`
	Ticketmaster struct {
		APIKey  string `yaml:"api_key" config:"ticketmaster_api_key" env:"TICKETMASTER_API_KEY"`
		BaseUrl string `yaml:"base_url" config:"ticketmaster_base_url"`
	} `yaml:"ticketmaster"`
	Mongo struct {
		Host     string `yaml:"host" config:"mongo_host"`
		Port     string `yaml:"port" config:"mongo_port"`
		Database string `yaml:"database" config:"mongo_database"`
	} `yaml:"mongo"`
	Postgres struct {
		User     string `yaml:"user" config:"postgres_user" env:"POSTGRES_USER"`
		Password string `yaml:"password" config:"postgres_password" env:"POSTGRES_PASSWORD"`
		Host     string `yaml:"host" config:"postgres_host" env:"POSTGRES_HOST"`
		Port     string `yaml:"port" config:"postgres_port" env:"POSTGRES_PORT"`
		Database string `yaml:"database" config:"postgres_database" env:"POSTGRES_DATABASE"`
		SSLMode  string `yaml:"sslmode" config:"postgres_sslmode" env:"POSTGRES_SSLMODE"`
	} `yaml:"postgres"`
	Auth struct {
		Provider      string `yaml:"provider" config:"auth_provider"`
		Issuer        string `yaml:"issuer" config:"auth_issuer" env:"AUTH_ISSUER"`
		Resource      string `yaml:"resource" config:"auth_resource" env:"AUTH_RESOURCE"`
		JWKSURL       string `yaml:"jwks_url" config:"auth_jwks_url" env:"AUTH_JWKS_URL"`
		ClientID      string `yaml:"client_id" config:"auth_client_id" env:"AUTH_CLIENT_ID"`
		WorkOSBaseURL string `yaml:"workos_base_url" config:"auth_workos_base_url"`
		APIKey        string `yaml:"api_key" config:"auth_api_key" env:"AUTH_API_KEY"`
		WebSecret     string `yaml:"web_secret" config:"auth_web_secret" env:"AUTH_WEB_SECRET"`
	} `yaml:"auth"`
}

func routes() []interface{} {
	ordersController := &ordersctrl.OrdersController{}

	return []interface{}{
		app.Spec(ordersController, func(r *app.Router) {
			apiv1.HandlerWithOptions(ordersController, apiv1.GorillaServerOptions{
				BaseURL:          "/v1",
				BaseRouter:       r,
				ErrorHandlerFunc: pkghttp.SpecErrorHandler,
			})
		}),
		"/hello", &controller.ExampleController{},
		"/v1/socket", &controller.SocketController{},
		app.WebApp(func() fs.FS { return os.DirFS("kit/fixture/dist") }),
	}
}

func services() []interface{} {
	return []interface{}{
		postgres.NewService,
		//		mongo.NewService,
		twilio.NewService,
		ticketmaster.NewService,
		example2.NewService,
		example.NewService,
		orders.NewService,
		auth.NewService,
	}
}

func models() []interface{} {
	return []interface{}{
		&SampleModel{},
		&auth.Session{},
	}
}

func main() {
	config := config{}

	host, port := app.ListenAddr("localhost", 8080)
	app := app.NewApp(
		host,
		port,
		routes(),
		services(),
		models(),
		&config,
	)

	app.Run()
}

type SampleModel struct {
	Id   string `gorm:"type:uuid;primaryKey"`
	Name string `gorm:"type:varchar(100);index"`
}
