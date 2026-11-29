package virtualPayment

import (
	"fmt"

	"github.com/ArtisanCloud/PowerWeChat/v3/src/kernel"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment/request"
)

type Client struct {
	App kernel.ApplicationInterface
	*kernel.BaseClient

	appKey     string
	sandboxKey string
	offerID    string
}

func NewClient(app kernel.ApplicationInterface) (*Client, error) {
	config := app.GetConfig()

	baseClient, err := kernel.NewBaseClient(app, nil)

	if err != nil {
		return nil, err
	}

	return &Client{
		BaseClient: baseClient,
		App:        app,
		appKey:     config.GetString("app_key", ""),
		sandboxKey: config.GetString("sandbox_key", ""),
		offerID:    config.GetString("offer_id", ""),
	}, nil
}

func (client *Client) signingKey(env int8) (string, error) {
	var name, key string
	switch env {
	case request.EnvProduction:
		name, key = "AppKey", client.appKey
	case request.EnvSandbox:
		name, key = "SandBoxKey", client.sandboxKey
	default:
		return "", fmt.Errorf("virtual payment: invalid env %d", env)
	}
	if key == "" {
		return "", fmt.Errorf("virtual payment: %s is required for env %d", name, env)
	}
	return key, nil
}
