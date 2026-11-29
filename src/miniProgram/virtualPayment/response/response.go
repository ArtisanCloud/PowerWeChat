package response

// PaymentParams can be passed to wx.requestVirtualPayment.
type PaymentParams struct {
	SignData  string `json:"signData"`
	Mode      string `json:"mode"`
	PaySig    string `json:"paySig"`
	Signature string `json:"signature"`
}

type BaseResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

type QueryOrderResponse struct {
	BaseResponse
	Order *Order `json:"order"`
}

type Order struct {
	OrderID        string `json:"order_id"`
	WxOrderID      string `json:"wx_order_id"`
	ChannelOrderID string `json:"channel_order_id"`
	WxPayOrderID   string `json:"wxpay_order_id"`
	CreateTime     int64  `json:"create_time"`
	UpdateTime     int64  `json:"update_time"`
	Status         int    `json:"status"`
	BizType        int    `json:"biz_type"`
	OrderType      int    `json:"order_type"`
	EnvType        int    `json:"env_type"`
	OrderFee       int64  `json:"order_fee"`
	CouponFee      int64  `json:"coupon_fee"`
	PaidFee        int64  `json:"paid_fee"`
	RefundFee      int64  `json:"refund_fee"`
	LeftFee        int64  `json:"left_fee"`
	PaidTime       int64  `json:"paid_time"`
	ProvideTime    int64  `json:"provide_time"`
	BizMeta        string `json:"biz_meta"`
	Token          string `json:"token"`
	SettTime       int64  `json:"sett_time"`
	SettState      int    `json:"sett_state"`
	PlatformFeeFen int64  `json:"platform_fee_fen"`
	CPSFeeFen      int64  `json:"cps_fee_fen"`
}

type UploadItem struct {
	Id           string `json:"id"`
	ItemUrl      string `json:"item_url"`
	Name         string `json:"name"`
	Price        int    `json:"price"`
	UploadStatus int    `json:"upload_status"`
	ErrMsg       string `json:"errmsg"` // 这个upload status与官方文档返回不一致 可以直接判断errmsg是否为空 代表是否有错误
}

type UploadProductSearchResponse struct {
	Cost       int           `json:"cost"`
	End        int           `json:"end"`
	Errcode    int           `json:"errcode"`
	Errmsg     string        `json:"errmsg"`
	Progress   int           `json:"progress"`
	Status     int           `json:"status"`
	Total      int           `json:"total"`
	UploadItem []*UploadItem `json:"upload_item"`
}
