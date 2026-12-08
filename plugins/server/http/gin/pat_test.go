package gin

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/skirrund/gcloud/logger"
	"github.com/skirrund/gcloud/server"
	"github.com/skirrund/gcloud/server/http"
	"github.com/skirrund/gcloud/utils/validator"
)

func TestXxx(t *testing.T) {
	urlStr := "https://127.0.0.1:8080/test/test"
	//urlStr = "http://www.baidu.com"
	resp, err := http.DefaultH2CClient.GetUrl(urlStr, nil, nil, nil)
	fmt.Println(resp.Protocol, ":", err)
}

func TestGinServer(t *testing.T) {
	options := server.Options{
		Address:    ":8080",
		ServerName: "test",
		H2C:        true,
	}
	NewServer(options, func(engine *gin.Engine) {
		group := engine.Group("/test")
		//获取企微消息推送
		// group.POST("/msg/notify/:corpId/:agentId", msgNotify)
		group.GET("/test", func(ctx *gin.Context) {
			ctx.JSON(200, "success")
		})
	}).Run()
}

type QyNotifyBody struct {
	//企业微信的CorpID，当为第三方套件回调事件时，CorpID的内容为suiteid
	ToUserName string `xml:"ToUserName"`
	//接收的应用id，可在应用的设置页面获取
	AgentID string `xml:"AgentID"`
	//消息结构体加密后的字符串
	Encrypt string `xml:"Encrypt"`
}

type QyNotifyContent struct {
	//企业微信的CorpID，当为第三方套件回调事件时，CorpID的内容为suiteid
	ToUserName string `xml:"ToUserName"`
	//此事件该值固定为sys，表示该消息由系统生成
	FromUserName string `xml:"FromUserName"`
	//消息创建时间 （整型）
	CreateTime int64 `xml:"CreateTime"`
	//消息的类型，此时固定为event
	MsgType MsgType `xml:"MsgType"`
	//事件的类型
	Event      Event      `xml:"Event"`
	ChangeType ChangeType `xml:"ChangeType"`
	//企业服务人员的UserID
	UserID string `xml:"UserID"`
	//外部联系人的userid，注意不是企业成员的账号
	ExternalUserID string `xml:"ExternalUserID"`
	//添加此用户的「联系我」方式配置的state参数，或在获客链接中指定的customer_channel参数，可用于识别添加此用户的渠道
	State string `xml:"State"`
	//欢迎语code，可用于发送欢迎语
	WelcomeCode string `xml:"WelcomeCode"`
}

// 企业微信的消息类型
type MsgType string

// 企业微信的回调事件类型
type Event string

type ChangeType string

const (
	MsgTypeText         MsgType = "text"
	MsgTypeImage        MsgType = "image"
	MsgTypeVoice        MsgType = "voice"
	MsgTypeTextCard     MsgType = "textcard"
	MsgTypeFile         MsgType = "file"
	MsgTypeTemplateCard MsgType = "template_card"
	MsgTypeNews         MsgType = "news"
	MsgTypeEvent        MsgType = "event"

	EventChangeExternalContact Event = "change_external_contact"
	//添加企业客户事件
	ChangeTypeAddExternalContact ChangeType = "add_external_contact"
	//删除企业客户事件
	ChangeTypeDelExternalContact ChangeType = "del_external_contact"
)

func msgNotify(c *gin.Context) {
	body, _ := io.ReadAll(c.Request.Body)
	bodyStr := string(body)
	logger.Info("企微 msgNotify body:", bodyStr)
	req := &QyNotifyBody{}
	err := xml.Unmarshal(body, req)
	if err != nil {
		c.JSON(200, err.Error())
		return
	}
	if err := validator.ValidateStruct(req); err != nil {
		c.JSON(200, err.Error())
		return
	}
	agentId := c.Param("agentId")
	corpId := c.Param("corpId")

	quthReq := &QyAuthReq{
		MsgSignature: c.Query("msg_signature"),
		Timestamp:    c.Query("timestamp"),
		Nonce:        c.Query("nonce"),
		Echostr:      c.Query("echostr"),
		AgentId:      agentId,
		CorpId:       corpId,
	}
	if msg, err := CheckMsgNotify(quthReq, req.Encrypt); err == nil {
		logger.Info("企微 msgNotify body解密:", msg, quthReq)
		req := QyNotifyContent{}
		if err = xml.Unmarshal([]byte(msg), req); err == nil {
			c.AbortWithStatus(200)
		} else {
			c.JSON(200, err.Error())
		}
		return
	} else {
		c.JSON(200, err.Error())
		return
	}
	c.AbortWithStatus(500)
}

type QyAuthReq struct {
	MsgSignature string `form:"msg_signature" query:"msg_signature" binding:"required,min=1" validate:"required,min=1"`
	Timestamp    string `form:"timestamp" query:"timestamp" binding:"required,min=1" validate:"required,min=1"`
	Nonce        string `form:"nonce" query:"nonce" binding:"required,min=1" validate:"required,min=1"`
	Echostr      string `form:"echostr" query:"echostr"`
	AgentId      string
	CorpId       string
}

func CheckMsgNotify(req *QyAuthReq, encryptMsg string) (decryptMsg string, err error) {

	if len(req.AgentId) == 0 {
		err = errors.New("缺少必要的参数agentId")
		return
	}
	if len(req.CorpId) == 0 {
		err = errors.New("缺少必要的参数corpId")
		return
	}
	token := "qywx.GetMsgToken(corpId, agentId)"
	if len(token) == 0 {
		err = errors.New("未配置token")
		return
	}
	// if r := qywx.CheckSignature([]string{token, req.Timestamp, req.Nonce, encryptMsg}, req.MsgSignature); !r {
	// 	err = errors.New("企微推送签名错误")
	// 	return
	// }
	// aesKey := qywx.GetMsgEncodingAESKey(corpId, agentId)
	// decryptMsg, err = wxmp.Decrypt(encryptMsg, aesKey)
	// if err != nil {
	// 	err = errors.New("企微推送解密错误:" + err.Error())
	// }
	return
}

func DemoTrace(ctx context.Context) {
	logger.InfoContext(ctx, "demo-----")
}
