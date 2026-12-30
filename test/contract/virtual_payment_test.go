package contract_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ArtisanCloud/PowerLibs/v3/logger/drivers"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment/request"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	virtualLiveKey = "local-production-key"
	virtualTestKey = "local-sandbox-key"
)

func virtualApp(t *testing.T, baseURL, sandboxKey string) *virtualPayment.Client {
	t.Helper()
	app, err := miniProgram.NewMiniProgram(&miniProgram.UserConfig{
		AppID: "local-app", Secret: "local-secret", OfferID: "test-offer",
		AppKey: virtualLiveKey, SandBoxKey: sandboxKey,
		Http: miniProgram.Http{BaseURI: baseURL + "/", Timeout: 2},
		Log:  miniProgram.Log{Driver: &drivers.SimpleLogger{}},
	})
	require.NoError(t, err)
	return app.VirtualPayment
}

func virtualSign(key, message string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVirtualPaymentSignsGoodsParams(t *testing.T) {
	client := virtualApp(t, "https://unused.example", virtualTestKey)
	ctx := context.Background()
	discount := int64(399)
	in := &request.GoodsPaymentRequest{
		SessionKey: "local-session", Env: request.EnvSandbox, BuyQuantity: 2,
		ProductID: "credits", GoodsPrice: 499, ActivitySellingPrice: &discount,
		OutTradeNo: "order-001", Attach: "备注 \"双引号\" \\换行\n",
	}
	params, err := client.CreateGoodsPaymentParams(ctx, in)
	require.NoError(t, err)
	wire, err := json.Marshal(params)
	require.NoError(t, err)
	var payload map[string]string
	require.NoError(t, json.Unmarshal(wire, &payload))
	require.Len(t, payload, 4)
	require.Equal(t, "short_series_goods", payload["mode"])
	require.JSONEq(t, `{"offerId":"test-offer","buyQuantity":2,"env":1,"currencyType":"CNY","productId":"credits","goodsPrice":499,"activitySellingPrice":399,"outTradeNo":"order-001","attach":"备注 \"双引号\" \\换行\n"}`, payload["signData"])
	require.Equal(t, virtualSign(virtualTestKey, "requestVirtualPayment&"+params.SignData), payload["paySig"])
	require.Equal(t, virtualSign(in.SessionKey, params.SignData), payload["signature"])
	require.NotContains(t, string(wire), in.SessionKey)

	production := *in
	production.Env, production.ActivitySellingPrice = request.EnvProduction, nil
	productionParams, err := client.CreateGoodsPaymentParams(ctx, &production)
	require.NoError(t, err)
	require.NotContains(t, productionParams.SignData, "activitySellingPrice")
	require.Equal(t, virtualSign(virtualLiveKey, "requestVirtualPayment&"+productionParams.SignData), productionParams.PaySig)

	legacy, err := client.TransactionVirtual(ctx, &request.VirtualPaymentOrderRequest{
		SessionKey: in.SessionKey, ProductId: in.ProductID, Price: in.GoodsPrice,
		OutTradeNo: in.OutTradeNo, Attach: in.Attach,
	})
	require.NoError(t, err)
	require.Len(t, *legacy, 3)
	require.JSONEq(t, `{"offerId":"test-offer","buyQuantity":1,"env":0,"currencyType":"CNY","platform":"android","productId":"credits","goodsPrice":499,"outTradeNo":"order-001","attach":"备注 \"双引号\" \\换行\n"}`, (*legacy)["post_body"])
	require.Equal(t, virtualSign(virtualLiveKey, "requestVirtualPayment&"+(*legacy)["post_body"]), (*legacy)["pay_sign"])
	require.Equal(t, virtualSign(in.SessionKey, (*legacy)["post_body"]), (*legacy)["signature"])

	withoutSandbox := virtualApp(t, "https://unused.example", "")
	_, err = withoutSandbox.CreateGoodsPaymentParams(ctx, in)
	require.ErrorContains(t, err, "SandBoxKey")
	invalid := *in
	invalid.Env = 2
	_, err = client.CreateGoodsPaymentParams(ctx, &invalid)
	require.ErrorContains(t, err, "invalid env")
}

func TestVirtualPaymentWireAndFulfillment(t *testing.T) {
	var notified atomic.Bool
	var queries atomic.Int32
	var tokenCalls atomic.Int32
	var xpayCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/cgi-bin/token" {
			token := "old-token"
			if tokenCalls.Add(1) > 1 {
				token = "new-token"
			}
			_, _ = io.WriteString(w, `{"access_token":"`+token+`","expires_in":7200}`)
			return
		}
		xpayCalls.Add(1)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		raw, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		token := r.URL.Query().Get("access_token")
		sign := r.URL.Query().Get("pay_sig")
		switch r.URL.Path {
		case "/xpay/query_order":
			assert.JSONEq(t, `{"openid":"customer","env":1,"order_id":"order-001"}`, string(raw))
			assert.Equal(t, virtualSign(virtualTestKey, r.URL.Path+"&"+string(raw)), sign)
			if queries.Add(1) == 1 {
				assert.Equal(t, "old-token", token)
				_, _ = io.WriteString(w, `{"errcode":40014,"errmsg":"invalid access_token"}`)
				return
			}
			assert.Equal(t, "new-token", token)
			if notified.Load() {
				_, _ = io.WriteString(w, `{"errcode":0,"order":{"status":4,"order_id":"order-001","paid_fee":399,"env_type":2}}`)
				return
			}
			_, _ = io.WriteString(w, `{"errcode":0,"order":{"status":2,"order_id":"order-001","paid_fee":399,"env_type":2}}`)
		case "/xpay/notify_provide_goods":
			assert.JSONEq(t, `{"env":1,"order_id":"order-001"}`, string(raw))
			assert.Equal(t, "new-token", token)
			assert.Equal(t, virtualSign(virtualTestKey, r.URL.Path+"&"+string(raw)), sign)
			notified.Store(true)
			w.WriteHeader(http.StatusNoContent)
		case "/xpay/start_upload_goods":
			assert.JSONEq(t, `{"env":1,"upload_item":[{"id":"credits","name":"积分","price":499,"remark":"test","item_url":""}]}`, string(raw))
			assert.Equal(t, virtualSign(virtualTestKey, r.URL.Path+"&"+string(raw)), sign)
			assert.Equal(t, "new-token", token)
			_, _ = io.WriteString(w, `{"errcode":268490012,"errmsg":"task running"}`)
		case "/xpay/query_upload_goods":
			assert.JSONEq(t, `{"env":0}`, string(raw))
			assert.Equal(t, virtualSign(virtualLiveKey, r.URL.Path+"&"+string(raw)), sign)
			assert.Equal(t, "new-token", token)
			_, _ = io.WriteString(w, `{"errcode":0,"status":2,"progress":100,"total":1,"upload_item":[{"id":"credits"}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := virtualApp(t, server.URL, virtualTestKey)
	ctx := context.Background()
	order := &request.QueryOrderRequest{OpenID: "customer", Env: request.EnvSandbox, OrderID: "order-001"}
	before, err := client.QueryOrder(ctx, order)
	require.NoError(t, err)
	require.Equal(t, 2, before.Order.Status)
	require.EqualValues(t, 399, before.Order.PaidFee)
	require.Equal(t, 2, before.Order.EnvType)
	_, err = client.NotifyProvideGoods(ctx, &request.NotifyProvideGoodsRequest{Env: request.EnvSandbox, OrderID: order.OrderID})
	require.NoError(t, err)
	after, err := client.QueryOrder(ctx, order)
	require.NoError(t, err)
	require.Equal(t, 4, after.Order.Status)

	upload, err := client.StartUploadGoods(ctx, &request.UploadProductsRequest{
		Env: request.EnvSandbox, UploadItem: []*request.GoodItem{{Id: "credits", Name: "积分", Price: 499, Remake: "test"}},
	})
	require.NoError(t, err)
	require.Equal(t, 268490012, upload.ErrCode)
	result, err := client.QueryUploadGoods(ctx, &request.QueryUploadGoodsRequest{Env: request.EnvProduction})
	require.NoError(t, err)
	require.Equal(t, 100, result.Progress)
	require.Len(t, result.UploadItem, 1)
	require.Equal(t, "credits", result.UploadItem[0].Id)

	invalid := *order
	invalid.WxOrderID = "also-specified"
	_, err = client.QueryOrder(ctx, &invalid)
	require.ErrorContains(t, err, "exactly one order number")
	require.EqualValues(t, 6, xpayCalls.Load())
	require.EqualValues(t, 2, tokenCalls.Load())

	server.Close()
	_, err = client.QueryOrder(ctx, order)
	require.Error(t, err)
	var apiErr *virtualPayment.APIError
	require.False(t, errors.As(err, &apiErr))
	require.NotContains(t, err.Error(), "new-token")
}

func TestVirtualPaymentDistinguishesErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"WeChat parameter error", http.StatusOK, `{"errcode":268490002,"errmsg":"bad order_id"}`},
		{"HTTP failure", http.StatusServiceUnavailable, `{"errcode":268490002}`},
		{"missing order", http.StatusOK, `{"errcode":0}`},
		{"invalid JSON", http.StatusOK, `{`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/cgi-bin/token" {
					_, _ = io.WriteString(w, `{"access_token":"local-access","expires_in":7200}`)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			client := virtualApp(t, server.URL, virtualTestKey)
			result, err := client.QueryOrder(context.Background(), &request.QueryOrderRequest{OpenID: "customer", WxOrderID: "wx-order-001"})
			require.Error(t, err)
			var apiErr *virtualPayment.APIError
			if tc.name == "WeChat parameter error" {
				require.ErrorAs(t, err, &apiErr)
				require.Equal(t, 268490002, apiErr.Code)
				require.Equal(t, "bad order_id", apiErr.Message)
				require.Equal(t, apiErr.Code, result.ErrCode)
				require.Nil(t, result.Order)
			} else {
				require.False(t, errors.As(err, &apiErr))
				require.Nil(t, result)
			}
		})
	}
}
