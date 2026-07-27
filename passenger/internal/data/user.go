package data

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

// RealNameStatus describes the persisted passenger real-name status.
type RealNameStatus int

const (
	RealNameStatusUnverified RealNameStatus = iota + 1
	RealNameStatusPending
	RealNameStatusVerified
	RealNameStatusRejected
)

// PassengerRealName is the data-layer model for passenger real-name records.
type PassengerRealName struct {
	PassengerID  string
	RealName     string
	IDCardNo     string
	Status       RealNameStatus
	RejectReason string
	VerifiedAt   *time.Time
	UpdatedAt    time.Time
}

// UserRepo stores passenger identity data.
type UserRepo interface {
	FindRealName(ctx context.Context, passengerID string) (*PassengerRealName, error)
	SaveRealName(ctx context.Context, record *PassengerRealName) (*PassengerRealName, error)
}

type storedRealName struct {
	passengerID       string
	realName          string
	idCardNoEncrypted string
	status            RealNameStatus
	rejectReason      string
	verifiedAt        *time.Time
	updatedAt         time.Time
}

type userRepo struct {
	mu            sync.RWMutex
	records       map[string]*storedRealName
	encryptionKey []byte
	log           *log.Helper
}

// NewUserRepo creates a passenger real-name repository.
func NewUserRepo(data *Data, logger log.Logger) UserRepo {
	return &userRepo{
		records:       make(map[string]*storedRealName),
		encryptionKey: buildEncryptionKey(data.realNameVerifier.GetEncryptionKey(), data.realNameVerifier.GetAppKey()),
		log:           log.NewHelper(logger),
	}
}

func (r *userRepo) FindRealName(ctx context.Context, passengerID string) (*PassengerRealName, error) {
	r.mu.RLock()
	item, ok := r.records[passengerID]
	r.mu.RUnlock()
	if !ok {
		return nil, nil
	}
	idCardNo, err := r.decrypt(item.idCardNoEncrypted)
	if err != nil {
		return nil, err
	}
	return &PassengerRealName{
		PassengerID:  item.passengerID,
		RealName:     item.realName,
		IDCardNo:     idCardNo,
		Status:       item.status,
		RejectReason: item.rejectReason,
		VerifiedAt:   cloneTime(item.verifiedAt),
		UpdatedAt:    item.updatedAt,
	}, nil
}

func (r *userRepo) SaveRealName(ctx context.Context, record *PassengerRealName) (*PassengerRealName, error) {
	idCardNoEncrypted, err := r.encrypt(record.IDCardNo)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	stored := &storedRealName{
		passengerID:       record.PassengerID,
		realName:          record.RealName,
		idCardNoEncrypted: idCardNoEncrypted,
		status:            record.Status,
		rejectReason:      record.RejectReason,
		verifiedAt:        cloneTime(record.VerifiedAt),
		updatedAt:         now,
	}

	r.mu.Lock()
	r.records[record.PassengerID] = stored
	r.mu.Unlock()

	saved := *record
	saved.UpdatedAt = now
	saved.VerifiedAt = cloneTime(record.VerifiedAt)
	return &saved, nil
}

func (r *userRepo) encrypt(plainText string) (string, error) {
	block, err := aes.NewCipher(r.encryptionKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	cipherText := gcm.Seal(nonce, nonce, []byte(plainText), nil)
	return base64.StdEncoding.EncodeToString(cipherText), nil
}

func (r *userRepo) decrypt(cipherText string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(r.encryptionKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid encrypted id card data")
	}
	nonce, payload := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plainText, err := gcm.Open(nil, nonce, payload, nil)
	if err != nil {
		return "", err
	}
	return string(plainText), nil
}

func buildEncryptionKey(values ...string) []byte {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			sum := sha256.Sum256([]byte(value))
			return sum[:]
		}
	}
	sum := sha256.Sum256([]byte("passenger-real-name-default-key"))
	return sum[:]
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
