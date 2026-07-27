package data

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

type PaymentRequest struct {
	OrderID   string
	Amount    float64
	Channel   string
	ExpiredAt time.Time
}

type PaymentCredential struct {
	Token     string
	Signature string
}

type PaymentSigner interface {
	SignPayment(request PaymentRequest) (*PaymentCredential, error)
}

type rsaPaymentSigner struct {
	privateKey string
	publicKey  string
	log        *log.Helper
}

func NewPaymentSigner(data *Data, logger log.Logger) PaymentSigner {
	cfg := data.carpool
	return &rsaPaymentSigner{
		privateKey: firstNonEmpty(os.Getenv("CARPOOL_PAYMENT_PRIVATE_KEY"), cfg.GetPaymentPrivateKey()),
		publicKey:  firstNonEmpty(os.Getenv("CARPOOL_PAYMENT_PUBLIC_KEY"), cfg.GetPaymentPublicKey()),
		log:        log.NewHelper(logger),
	}
}

func (s *rsaPaymentSigner) SignPayment(request PaymentRequest) (*PaymentCredential, error) {
	token := fmt.Sprintf("%s|%.2f|%s|%d", request.OrderID, request.Amount, request.Channel, request.ExpiredAt.Unix())
	if strings.TrimSpace(s.privateKey) == "" {
		sum := sha256.Sum256([]byte(token))
		return &PaymentCredential{
			Token:     token,
			Signature: base64.StdEncoding.EncodeToString(sum[:]),
		}, nil
	}
	privateKey, err := parseRSAPrivateKey(s.privateKey)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(token))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}
	return &PaymentCredential{
		Token:     token,
		Signature: base64.StdEncoding.EncodeToString(signature),
	}, nil
}

func parseRSAPrivateKey(value string) (*rsa.PrivateKey, error) {
	normalized := strings.TrimSpace(value)
	normalized = strings.TrimPrefix(normalized, "-----BEGIN RSA PRIVATE KEY-----")
	normalized = strings.TrimSuffix(normalized, "-----END RSA PRIVATE KEY-----")
	normalized = strings.ReplaceAll(normalized, "\r", "")
	normalized = strings.ReplaceAll(normalized, "\n", "")
	raw, err := base64.StdEncoding.DecodeString(normalized)
	if err != nil {
		return nil, err
	}
	if key, err := x509.ParsePKCS1PrivateKey(raw); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(raw)
	if err != nil {
		return nil, err
	}
	privateKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("payment private key is not rsa")
	}
	return privateKey, nil
}
