package virtualPayment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/ArtisanCloud/PowerLibs/v3/http/dataflow"
	"github.com/ArtisanCloud/PowerLibs/v3/object"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/kernel"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment/request"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment/response"
)

// APIError is a business error returned by WeChat. The message can carry
// details beyond the code, including which request parameter failed validation.
type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("virtual payment: WeChat error %d: %s", e.Code, e.Message)
}

func statusError(status response.BaseResponse) error {
	if status.ErrCode == 0 {
		return nil
	}
	return &APIError{Code: status.ErrCode, Message: status.ErrMsg}
}

func (client *Client) postXPay(ctx context.Context, path string, env int8, signed bool, in any) ([]byte, response.BaseResponse, error) {
	if env != request.EnvProduction && env != request.EnvSandbox {
		return nil, response.BaseResponse{}, fmt.Errorf("virtual payment: invalid env %d", env)
	}
	body, err := json.Marshal(in)
	if err != nil {
		return nil, response.BaseResponse{}, err
	}
	var paySig string
	if signed {
		key, err := client.signingKey(env)
		if err != nil {
			return nil, response.BaseResponse{}, err
		}
		paySig = kernel.CalcPaySig(path, string(body), key)
	}

	raw, status, err := client.sendXPay(ctx, path, body, paySig)
	if err != nil {
		return nil, status, err
	}
	// A confirmed token rejection can be retried once. Replay the same signed body.
	if client.Token != nil && client.RetryDecider(&object.HashMap{"code": status.ErrCode}) {
		if _, err := client.Token.GetToken(ctx, true); err != nil {
			return nil, status, xpayRequestError(path, err)
		}
		return client.sendXPay(ctx, path, body, paySig)
	}
	return raw, status, nil
}

func (client *Client) sendXPay(ctx context.Context, path string, body []byte, paySig string) ([]byte, response.BaseResponse, error) {
	// Reuse the configured HTTP transport and access-token middleware. Decode here
	// so the unsigned delivery endpoint can also return an empty success body.
	baseURL := client.App.GetConfig().GetString("http.base_uri", "https://api.weixin.qq.com/")
	df := dataflow.NewDataflow(client.HttpHelper.GetClient(), client.GetMiddlewareOfAccessToken, &dataflow.Option{BaseUrl: baseURL}).
		WithContext(ctx).Uri(path).Method(http.MethodPost).
		Header("Content-Type", "application/json").Body(bytes.NewReader(body))
	if paySig != "" {
		df.Query("pay_sig", paySig)
	}
	reply, err := df.Request()
	if err != nil {
		return nil, response.BaseResponse{}, xpayRequestError(path, err)
	}
	defer reply.Body.Close()
	if reply.StatusCode < http.StatusOK || reply.StatusCode >= http.StatusMultipleChoices {
		return nil, response.BaseResponse{}, fmt.Errorf("virtual payment: %s: HTTP %d", path, reply.StatusCode)
	}
	raw, err := io.ReadAll(reply.Body)
	if err != nil {
		return nil, response.BaseResponse{}, xpayRequestError(path, err)
	}
	if path == "/xpay/notify_provide_goods" && len(bytes.TrimSpace(raw)) == 0 {
		return raw, response.BaseResponse{}, nil
	}
	var status *response.BaseResponse
	if err := json.Unmarshal(raw, &status); err != nil {
		return nil, response.BaseResponse{}, fmt.Errorf("virtual payment: decode %s response: %w", path, err)
	}
	if status == nil {
		return nil, response.BaseResponse{}, fmt.Errorf("virtual payment: %s response is not a JSON object", path)
	}
	return raw, *status, nil
}

func xpayRequestError(path string, err error) error {
	// The URL can contain access_token, pay_sig or credential query parameters.
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return fmt.Errorf("virtual payment: %s: %w", path, err)
}
