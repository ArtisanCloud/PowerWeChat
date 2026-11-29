package virtualPayment

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/ArtisanCloud/PowerLibs/v3/object"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/kernel"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment/request"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/miniProgram/virtualPayment/response"
	device "github.com/ArtisanCloud/PowerWeChat/v3/src/officialAccount/device/response"
)

const goodsMode = "short_series_goods"

type goodsSignData struct {
	OfferID              string `json:"offerId"`
	BuyQuantity          int64  `json:"buyQuantity"`
	Env                  int8   `json:"env"`
	CurrencyType         string `json:"currencyType"`
	Platform             string `json:"platform,omitempty"`
	ProductID            string `json:"productId"`
	GoodsPrice           int64  `json:"goodsPrice"`
	ActivitySellingPrice *int64 `json:"activitySellingPrice,omitempty"`
	OutTradeNo           string `json:"outTradeNo"`
	Attach               string `json:"attach"`
}

// TransactionVirtual returns the legacy signing parameters for a production purchase.
// Use CreateGoodsPaymentParams for strongly typed parameters and sandbox support.
func (client *Client) TransactionVirtual(_ context.Context, in *request.VirtualPaymentOrderRequest) (*object.StringMap, error) {
	if in == nil {
		return nil, errors.New("virtual payment: missing purchase request")
	}
	params, err := client.signGoods(goodsSignData{
		BuyQuantity: 1, Platform: "android", ProductID: in.ProductId,
		GoodsPrice: in.Price, OutTradeNo: in.OutTradeNo, Attach: in.Attach,
	}, in.SessionKey)
	if err != nil {
		return nil, err
	}
	return &object.StringMap{
		"post_body": params.SignData,
		"pay_sign":  params.PaySig,
		"signature": params.Signature,
	}, nil
}

// CreateGoodsPaymentParams signs a direct purchase for wx.requestVirtualPayment.
// https://developers.weixin.qq.com/miniprogram/dev/api/payment/wx.requestVirtualPayment.html
func (client *Client) CreateGoodsPaymentParams(_ context.Context, in *request.GoodsPaymentRequest) (*response.PaymentParams, error) {
	if in == nil || in.ProductID == "" || in.OutTradeNo == "" || in.BuyQuantity <= 0 || in.GoodsPrice <= 0 {
		return nil, errors.New("virtual payment: product ID, order number, positive quantity and positive price are required")
	}
	if price := in.ActivitySellingPrice; price != nil && (*price <= 0 || *price > in.GoodsPrice) {
		return nil, errors.New("virtual payment: activity price must be positive and no greater than goods price")
	}
	return client.signGoods(goodsSignData{
		Env: in.Env, BuyQuantity: in.BuyQuantity, ProductID: in.ProductID,
		GoodsPrice: in.GoodsPrice, ActivitySellingPrice: in.ActivitySellingPrice,
		OutTradeNo: in.OutTradeNo, Attach: in.Attach,
	}, in.SessionKey)
}

func (client *Client) signGoods(data goodsSignData, sessionKey string) (*response.PaymentParams, error) {
	if client.offerID == "" || sessionKey == "" {
		return nil, errors.New("virtual payment: OfferID and SessionKey are required")
	}
	key, err := client.signingKey(data.Env)
	if err != nil {
		return nil, err
	}
	data.OfferID, data.CurrencyType = client.offerID, "CNY"
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	signData := string(raw)
	return &response.PaymentParams{
		SignData:  signData,
		Mode:      goodsMode,
		PaySig:    kernel.CalcPaySig("requestVirtualPayment", signData, key),
		Signature: kernel.CalcSignature(signData, sessionKey),
	}, nil
}

// QueryOrder fetches the current status of a virtual payment order.
// https://developers.weixin.qq.com/miniprogram/dev/server/API/VirtualPayment/api_query_order.html
func (client *Client) QueryOrder(ctx context.Context, in *request.QueryOrderRequest) (*response.QueryOrderResponse, error) {
	if in == nil || in.OpenID == "" || (in.OrderID == "") == (in.WxOrderID == "") {
		return nil, errors.New("virtual payment: OpenID and exactly one order number are required")
	}
	raw, status, err := client.postXPay(ctx, "/xpay/query_order", in.Env, true, in)
	if err != nil {
		return nil, err
	}
	result := &response.QueryOrderResponse{BaseResponse: status}
	if err := statusError(status); err != nil {
		return result, err
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return nil, err
	}
	if result.Order == nil {
		return nil, errors.New("virtual payment: query_order response is missing the order")
	}
	return result, nil
}

// NotifyProvideGoods tells WeChat that the caller has fulfilled the order.
// https://developers.weixin.qq.com/miniprogram/dev/server/API/VirtualPayment/api_notify_provide_goods.html
func (client *Client) NotifyProvideGoods(ctx context.Context, in *request.NotifyProvideGoodsRequest) (*response.BaseResponse, error) {
	if in == nil || (in.OrderID == "") == (in.WxOrderID == "") {
		return nil, errors.New("virtual payment: exactly one order number is required")
	}
	_, status, err := client.postXPay(ctx, "/xpay/notify_provide_goods", in.Env, false, in)
	if err != nil {
		return nil, err
	}
	return &status, statusError(status)
}

// uploadGoodItem keeps the legacy Remake Go field and uses the official wire name.
type uploadGoodItem struct {
	Id      string `json:"id"`
	Name    string `json:"name"`
	Price   int64  `json:"price"`
	Remake  string `json:"remark"`
	ItemUrl string `json:"item_url"`
}

// StartUploadGoods submits a batch of goods for upload and preserves the legacy response type.
// https://developers.weixin.qq.com/miniprogram/dev/server/API/VirtualPayment/api_start_upload_goods.html
func (client *Client) StartUploadGoods(ctx context.Context, in *request.UploadProductsRequest) (*device.BaseResp, error) {
	if in == nil {
		return nil, errors.New("virtual payment: missing upload request")
	}
	items := make([]*uploadGoodItem, len(in.UploadItem))
	for i, item := range in.UploadItem {
		items[i] = (*uploadGoodItem)(item)
	}
	body := struct {
		Env        int8              `json:"env"`
		UploadItem []*uploadGoodItem `json:"upload_item"`
	}{Env: in.Env, UploadItem: items}
	_, status, err := client.postXPay(ctx, "/xpay/start_upload_goods", in.Env, true, &body)
	if err != nil {
		return nil, err
	}
	return &device.BaseResp{ErrCode: status.ErrCode, ErrMsg: status.ErrMsg}, nil
}

// QueryUploadGoods fetches the result of the upload batch for the specified environment.
// https://developers.weixin.qq.com/miniprogram/dev/server/API/VirtualPayment/api_query_upload_goods.html
func (client *Client) QueryUploadGoods(ctx context.Context, in *request.QueryUploadGoodsRequest) (*response.UploadProductSearchResponse, error) {
	if in == nil {
		return nil, errors.New("virtual payment: missing upload query")
	}
	raw, status, err := client.postXPay(ctx, "/xpay/query_upload_goods", in.Env, true, in)
	if err != nil {
		return nil, err
	}
	result := &response.UploadProductSearchResponse{Errcode: status.ErrCode, Errmsg: status.ErrMsg}
	if err := statusError(status); err != nil {
		return result, err
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return nil, err
	}
	return result, nil
}
